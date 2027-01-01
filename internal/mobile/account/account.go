package account

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/windgatesh/windgate/internal/common/icons"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/core/accountsync"
	"github.com/windgatesh/windgate/internal/core/cloudsync"
	"github.com/windgatesh/windgate/internal/core/secure"
	"github.com/windgatesh/windgate/internal/core/sharing"
	"github.com/windgatesh/windgate/internal/core/signin"
	"github.com/windgatesh/windgate/internal/core/sso"
	"github.com/windgatesh/windgate/internal/core/vault"
	"github.com/windgatesh/windgate/internal/mobile/ui"
)

type (
	Context    = layout.Context
	Dimensions = layout.Dimensions
)

const (
	signInTimeout  = 5 * time.Minute
	networkTimeout = 60 * time.Second
	messageLines   = 4
)

type Host interface {
	ui.Host
	CloudSync() *accountsync.Syncer
	Browser() signin.Browser
}

type probe int

const (
	probeNeeded probe = iota
	probeEmpty
	probeFound
	probeFailed
)

type Screen struct {
	app       Host
	list      widget.List
	address   widget.Editor
	secret    widget.Editor
	repeat    widget.Editor
	find      widget.Clickable
	cancel    widget.Clickable
	idle      widget.Clickable
	turnOn    widget.Clickable
	retry     widget.Clickable
	again     widget.Clickable
	syncNow   widget.Clickable
	review    widget.Clickable
	signOut   widget.Clickable
	enter     []widget.Clickable
	providers []sso.Provider
	server    string
	probe     probe
	remote    []byte
	problem   string
	bad       *widget.Editor
	busy      string
	waiting   bool
	stop      context.CancelFunc
	done      chan func()
}

func New(app Host) *Screen {
	screen := &Screen{app: app}
	ui.SetupField(&screen.address, key.HintURL, false)
	ui.SetupField(&screen.secret, key.HintPassword, true)
	ui.SetupField(&screen.repeat, key.HintPassword, true)
	screen.address.Submit, screen.secret.Submit, screen.repeat.Submit = true, true, true
	return screen
}

func Summary(app Host) string {
	state := app.Vault().Sync()
	status := app.CloudSync().Status()

	switch {
	case !state.Ready():
		return "Off"
	case status.Err != nil || len(status.Conflicts) > 0:
		return "Needs attention"
	}

	return "On"
}

func (screen *Screen) Title() string { return "Sync" }

func (screen *Screen) Layout(gtx Context) Dimensions {
	screen.poll()
	state := screen.app.Vault().Sync()

	if screen.cancel.Clicked(gtx) && screen.stop != nil {
		screen.stop()
	}

	switch {
	case !state.SignedIn():
		return screen.signedOut(gtx)
	case !state.Ready():
		return screen.chooseKey(gtx, state)
	}

	return screen.synced(gtx, state)
}

func (screen *Screen) poll() {
	select {
	case finish := <-screen.done:
		screen.done, screen.stop, screen.busy, screen.waiting = nil, nil, "", false
		finish()
	default:
	}
}

func (screen *Screen) start(label string, timeout time.Duration, job func(ctx context.Context) func()) {
	ctx, stop := context.WithTimeout(context.Background(), timeout)
	done := make(chan func(), 1)
	screen.done, screen.stop, screen.busy = done, stop, label
	screen.fail(nil, nil)

	go func() {
		defer screen.app.Invalidate()
		defer stop()
		done <- job(ctx)
	}()
}

func (screen *Screen) fail(err error, field *widget.Editor) {
	screen.problem, screen.bad = accountsync.Explain(err), nil

	if screen.problem != "" {
		screen.bad = field
	}
}

func submitted(gtx Context, editor *widget.Editor) (submit, changed bool) {
	for {
		event, ok := editor.Update(gtx)

		if !ok {
			return submit, changed
		}

		switch event.(type) {
		case widget.SubmitEvent:
			submit = true
		case widget.ChangeEvent:
			changed = true
		}
	}
}

func (screen *Screen) signedOut(gtx Context) Dimensions {
	toolkit := screen.app.Kit()
	submit, changed := submitted(gtx, &screen.address)

	if changed {
		screen.providers, screen.enter = nil, nil
		screen.fail(nil, nil)
	}

	if (screen.find.Clicked(gtx) || submit) && screen.done == nil {
		screen.findServer()
	}

	for index := range screen.enter {
		if screen.enter[index].Clicked(gtx) && screen.done == nil {
			server, provider := screen.server, screen.providers[index]
			screen.signIn(func(ctx context.Context, browser signin.Browser) error {
				return screen.app.CloudSync().SignInServer(ctx, server, provider, browser)
			})
		}
	}

	actions := []ui.Widget{screen.button(&screen.find, "Continue", ui.Primary)}

	if len(screen.providers) > 0 {
		actions = nil
	}

	for index, provider := range screen.providers {
		actions = append(actions, screen.button(&screen.enter[index], "Sign in with "+provider.Name, ui.Primary))
	}

	caption := "Keep your hosts, keys and snippets on every device. End-to-end encrypted: only you can read them."

	if len(screen.providers) > 0 {
		caption = sso.Place(screen.server, screen.providers[0].Mode, screen.providers[0].Company)
	}

	return ui.Page(gtx, &screen.list,
		func(gtx Context) Dimensions { return ui.Caption(gtx, toolkit, caption) },
		screen.form("Your server", func(gtx Context) Dimensions {
			return ui.Entry(gtx, toolkit, &screen.address, ui.FormOpts{Hint: "sync.example.com", Invalid: screen.bad == &screen.address})
		}),
		screen.buttons(actions...),
	)
}

func (screen *Screen) findServer() {
	server, err := sso.CleanAddress(screen.address.Text())

	if err != nil {
		screen.fail(err, &screen.address)
		return
	}

	screen.start("Looking…", networkTimeout, func(ctx context.Context) func() {
		providers, err := sso.Providers(ctx, server)

		return func() {
			screen.fail(err, &screen.address)
			screen.server, screen.providers = server, providers
			screen.enter = make([]widget.Clickable, len(providers))
		}
	})
}

func (screen *Screen) signIn(enter func(ctx context.Context, browser signin.Browser) error) {
	browser := screen.app.Browser()
	screen.start("Waiting for your browser…", signInTimeout, func(ctx context.Context) func() {
		err := enter(ctx, browser)

		return func() {
			screen.fail(err, nil)

			if err == nil {
				screen.probe, screen.remote = probeNeeded, nil
			}
		}
	})
	screen.waiting = true
}

func (screen *Screen) chooseKey(gtx Context, state vault.SyncState) Dimensions {
	toolkit := screen.app.Kit()
	found := screen.probe == probeFound
	submit, _ := submitted(gtx, &screen.secret)
	repeated, _ := submitted(gtx, &screen.repeat)
	screen.leaveIfAsked(gtx)

	if screen.retry.Clicked(gtx) {
		screen.probe = probeNeeded
	}

	if screen.probe == probeNeeded && screen.done == nil {
		screen.check()
	}

	if (screen.turnOn.Clicked(gtx) || repeated || submit && found) && screen.done == nil {
		screen.unlock(found)
	}

	children := []ui.Widget{screen.identity(state)}

	switch screen.probe {
	case probeFailed:
		children = append(children, screen.buttons(screen.button(&screen.retry, "Try again", ui.Primary)))
	case probeFound:
		children = append(children,
			screen.form("Encryption key", screen.keyField(&screen.secret, "From your other device")),
			screen.buttons(screen.button(&screen.turnOn, "Unlock and sync", ui.Primary)),
		)
	case probeEmpty:
		children = append(children,
			func(gtx Context) Dimensions {
				return ui.Caption(gtx, toolkit, "Pick a key only you know. You enter it once on each device, and Windgate can't recover it.")
			},
			screen.form("Encryption key",
				screen.keyField(&screen.secret, fmt.Sprintf("At least %d characters", accountsync.MinKey)),
				screen.keyField(&screen.repeat, "Repeat it"),
			),
			screen.buttons(screen.button(&screen.turnOn, "Turn on sync", ui.Primary)),
		)
	case probeNeeded:
		children = append(children, screen.buttons())
	}

	return ui.Page(gtx, &screen.list, append(children, screen.leaveSection())...)
}

func (screen *Screen) check() {
	screen.start("Checking your account…", networkTimeout, func(ctx context.Context) func() {
		raw, err := screen.app.CloudSync().Remote(ctx)

		return func() {
			switch {
			case errors.Is(err, cloudsync.ErrNoFile):
				screen.probe, screen.remote = probeEmpty, nil
			case err != nil:
				screen.probe = probeFailed
				screen.fail(err, nil)
			default:
				screen.probe, screen.remote = probeFound, raw
			}
		}
	})
}

func (screen *Screen) unlock(found bool) {
	secret, remote := screen.secret.Text(), screen.remote

	if !found && secret != screen.repeat.Text() {
		screen.fail(accountsync.ErrKeys, &screen.repeat)
		return
	}

	screen.start("Encrypting…", networkTimeout, func(ctx context.Context) func() {
		_, err := screen.app.CloudSync().TurnOn(ctx, remote, secret)

		return func() {
			screen.fail(err, &screen.secret)

			if err == nil || errors.Is(err, secure.ErrDecrypt) {
				screen.secret.SetText("")
				screen.repeat.SetText("")
			}
		}
	})
}

func (screen *Screen) synced(gtx Context, state vault.SyncState) Dimensions {
	toolkit := screen.app.Kit()
	status := screen.app.CloudSync().Status()
	ended := errors.Is(status.Err, cloudsync.ErrSignedOut)
	screen.leaveIfAsked(gtx)

	if screen.syncNow.Clicked(gtx) && screen.done == nil {
		screen.start("Syncing…", networkTimeout, func(ctx context.Context) func() {
			screen.app.CloudSync().Now(ctx)
			return func() {}
		})
	}

	if screen.again.Clicked(gtx) && screen.done == nil {
		screen.signIn(screen.app.CloudSync().SignInAgain)
	}

	if screen.review.Clicked(gtx) && len(status.Conflicts) > 0 {
		screen.app.Push(NewConflicts(screen.app, status.Conflicts))
	}

	last := "Not yet"

	if !state.LastSync.IsZero() {
		last = ui.Ago(state.LastSync, time.Now())
	}

	if status.Running {
		last = "Syncing…"
	}

	if status.Err != nil && screen.done == nil {
		screen.fail(status.Err, nil)
	}

	if status.Err == nil && screen.done == nil && !screen.waiting {
		screen.fail(nil, nil)
	}

	children := []ui.Widget{screen.identity(state)}

	if len(status.Conflicts) > 0 {
		children = append(children, func(gtx Context) Dimensions {
			return ui.Section(gtx, toolkit, "", func(gtx Context) Dimensions {
				return ui.Row(gtx, toolkit, &screen.review, ui.RowOpts{
					Title:    "Needs your review",
					Subtitle: changedItems(len(status.Conflicts)) + " · " + status.Conflicts[0].Device,
					Chevron:  true,
				})
			})
		})
	}

	main := screen.action(&screen.syncNow, icons.Refresh, "Sync now", ui.Primary)

	if ended {
		main = screen.action(&screen.again, icons.LucideUser, "Sign in again", ui.Primary)
	}

	rows := []ui.Widget{func(gtx Context) Dimensions {
		return ui.Row(gtx, toolkit, nil, ui.RowOpts{Title: "Last sync", Value: last})
	}, main}

	return ui.Page(gtx, &screen.list, append(children, screen.actions(rows...), screen.teams(), screen.leaveSection())...)
}

func (screen *Screen) teams() ui.Widget {
	toolkit, data := screen.app.Kit(), screen.app.Data()
	rows := make([]ui.Widget, len(data.Teams))

	for index, team := range data.Teams {
		rows[index] = func(gtx Context) Dimensions {
			return ui.Row(gtx, toolkit, nil, ui.RowOpts{Title: team.Name, Subtitle: sharing.About(data, team), Value: sharing.Access(team)})
		}
	}

	return func(gtx Context) Dimensions {
		if len(rows) == 0 {
			return Dimensions{}
		}

		return ui.Section(gtx, toolkit, "Teams", rows...)
	}
}

func changedItems(count int) string {
	if count == 1 {
		return "1 item changed"
	}

	return fmt.Sprintf("%d items changed", count)
}

func (screen *Screen) leaveIfAsked(gtx Context) {
	if !screen.signOut.Clicked(gtx) || screen.done != nil {
		return
	}

	message := "Your hosts stay on this device and stop syncing."

	if len(screen.app.Data().Teams) > 0 {
		message = "Your own hosts stay on this device. Your teams' don't."
	}

	screen.app.Ask(&ui.Dialog{
		Title:   "Sign out?",
		Message: message,
		Confirm: "Sign out",
		Cancel:  "Cancel",
		Danger:  true,
		Reply: func(ok bool, _ string) {
			if ok {
				screen.leave()
			}
		},
	})
}

func (screen *Screen) leave() {
	server := ""

	if account := screen.app.Vault().Sync().Account; account != nil {
		server = account.Server
	}

	screen.address.SetText(server)
	screen.start("Signing out…", networkTimeout, func(ctx context.Context) func() {
		screen.app.CloudSync().SignOut(ctx)
		return func() { screen.probe, screen.remote, screen.providers, screen.enter = probeNeeded, nil, nil, nil }
	})
}

func (screen *Screen) identity(state vault.SyncState) ui.Widget {
	toolkit := screen.app.Kit()

	return func(gtx Context) Dimensions {
		return ui.Section(gtx, toolkit, "", func(gtx Context) Dimensions {
			return ui.Row(gtx, toolkit, nil, ui.RowOpts{
				Lead:     ui.TileFor(toolkit, icons.LucideUser, toolkit.Th.TextMuted),
				Title:    state.Account.Name,
				Subtitle: accountsync.StoreName(*state.Account),
			})
		})
	}
}

func (screen *Screen) leaveSection() ui.Widget {
	toolkit := screen.app.Kit()

	return func(gtx Context) Dimensions {
		return ui.Section(gtx, toolkit, "", func(gtx Context) Dimensions {
			return ui.ActionRow(gtx, toolkit, &screen.signOut, nil, "Sign out", ui.Destructive)
		})
	}
}

func (screen *Screen) keyField(editor *widget.Editor, hint string) ui.Widget {
	toolkit := screen.app.Kit()

	return func(gtx Context) Dimensions {
		return ui.Entry(gtx, toolkit, editor, ui.FormOpts{Hint: hint, Invalid: screen.bad == editor})
	}
}

func (screen *Screen) action(click *widget.Clickable, icon *icons.Icon, label string, kind ui.Kind) ui.Widget {
	toolkit := screen.app.Kit()
	return func(gtx Context) Dimensions { return ui.ActionRow(gtx, toolkit, click, icon, label, kind) }
}

func (screen *Screen) form(caption string, rows ...ui.Widget) ui.Widget {
	toolkit := screen.app.Kit()
	return func(gtx Context) Dimensions { return ui.Group(gtx, toolkit, caption, rows...) }
}

func (screen *Screen) actions(rows ...ui.Widget) ui.Widget {
	toolkit := screen.app.Kit()

	if screen.busy != "" {
		rows = []ui.Widget{func(gtx Context) Dimensions {
			return ui.Row(gtx, toolkit, nil, ui.RowOpts{Title: screen.busy})
		}}
	}

	if screen.waiting {
		rows = append(rows, screen.action(&screen.cancel, nil, "Cancel", ui.Secondary))
	}

	return screen.explained(len(rows) > 0, func(gtx Context) Dimensions { return ui.Section(gtx, toolkit, "", rows...) })
}

func (screen *Screen) button(click *widget.Clickable, label string, kind ui.Kind) ui.Widget {
	toolkit := screen.app.Kit()
	return func(gtx Context) Dimensions { return ui.Button(gtx, toolkit, click, kind, nil, label, true) }
}

func (screen *Screen) buttons(buttons ...ui.Widget) ui.Widget {
	toolkit := screen.app.Kit()

	if screen.busy != "" {
		buttons = []ui.Widget{func(gtx Context) Dimensions {
			return ui.Button(gtx, toolkit, &screen.idle, ui.Primary, nil, screen.busy, false)
		}}
	}

	if screen.waiting {
		buttons = append(buttons, screen.button(&screen.cancel, "Cancel", ui.Secondary))
	}

	return screen.explained(len(buttons) > 0, func(gtx Context) Dimensions { return ui.Group(gtx, toolkit, "", buttons...) })
}

func (screen *Screen) explained(filled bool, content ui.Widget) ui.Widget {
	toolkit := screen.app.Kit()

	return func(gtx Context) Dimensions {
		children := []layout.FlexChild{}

		if filled {
			children = append(children, layout.Rigid(content))
		}

		if screen.problem != "" {
			children = append(children, layout.Rigid(func(gtx Context) Dimensions { return problem(gtx, toolkit, screen.problem) }))
		}

		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
}

func problem(gtx Context, toolkit *kit.Kit, text string) Dimensions {
	return layout.Inset{Left: 4, Top: 8}.Layout(gtx, func(gtx Context) Dimensions {
		return toolkit.Label(gtx, kit.TextStyle{Size: ui.TextCaption, Color: toolkit.Th.Danger, MaxLines: messageLines}, text)
	})
}
