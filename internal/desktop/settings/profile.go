package settings

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/windgatesh/windgate/internal/common/avatar"
	"github.com/windgatesh/windgate/internal/common/icons"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/core/accountsync"
	"github.com/windgatesh/windgate/internal/core/cloudsync"
	"github.com/windgatesh/windgate/internal/core/config"
	"github.com/windgatesh/windgate/internal/core/google"
	"github.com/windgatesh/windgate/internal/core/sharing"
	"github.com/windgatesh/windgate/internal/core/signin"
	"github.com/windgatesh/windgate/internal/core/sso"
	"github.com/windgatesh/windgate/internal/core/vault"
	"github.com/windgatesh/windgate/internal/desktop/base"
	syncconflicts "github.com/windgatesh/windgate/internal/desktop/conflicts"
)

const (
	profileAvatarSize = unit.Dp(64)
	serverField       = unit.Dp(240)
	lastSyncLayout    = "Jan 2 at 15:04"
	signInTimeout     = 5 * time.Minute
	networkTimeout    = 60 * time.Second
)

type remoteProbe int

const (
	remoteUnknown remoteProbe = iota
	remoteChecking
	remoteMissing
	remoteFound
	remoteFailed
)

type accountOutcome struct {
	entered   bool
	server    string
	problem   string
	providers []sso.Provider
	remote    []byte
	probed    bool
	result    *cloudsync.Result
	err       error
}

type accountPanel struct {
	photo                    avatar.Photo
	signIn, cancel, signOut  widget.Clickable
	turnOn, syncNow, newSeed widget.Clickable
	review                   widget.Clickable
	syncKey, confirm         widget.Editor
	again, find, retry       widget.Clickable
	address                  widget.Editor
	problem, server          string
	providers                []sso.Provider
	enter                    []widget.Clickable
	waiting                  bool
	done                     chan accountOutcome
	stop                     context.CancelFunc
	probe                    remoteProbe
	remote                   []byte
	message                  string
	shared                   vault.Data
	teamsRev                 uint64
	failed                   bool
}

func (accountPanel *accountPanel) init() {
	accountPanel.syncKey.SingleLine, accountPanel.syncKey.Mask = true, '•'
	accountPanel.confirm.SingleLine, accountPanel.confirm.Mask = true, '•'
	accountPanel.address.SingleLine, accountPanel.address.Submit = true, true
}

func (accountPanel *accountPanel) busy() bool {
	return accountPanel.done != nil
}

func (accountPanel *accountPanel) report(err error, ok string) {
	accountPanel.message = ok

	if err != nil {
		accountPanel.message = accountsync.Explain(err)
	}

	accountPanel.failed = err != nil && accountPanel.message != ""
}

func (accountPanel *accountPanel) start(app base.Host, timeout time.Duration, job func(ctx context.Context) accountOutcome) {
	ctx, stop := context.WithTimeout(context.Background(), timeout)
	done := make(chan accountOutcome, 1)
	accountPanel.done, accountPanel.stop = done, stop

	go func() {
		defer app.Invalidate()
		defer stop()
		done <- job(ctx)
	}()
}

func (dialog *Dialog) updateAccount(app base.Host, gtx Context) {
	accountPanel := &dialog.account
	store := app.Vault()
	state := store.Sync()

	select {
	case outcome := <-accountPanel.done:
		accountPanel.done, accountPanel.stop, accountPanel.waiting = nil, nil, false
		dialog.finishAccount(app, outcome)
	default:
	}

	if state.SignedIn() && !state.Ready() && accountPanel.probe == remoteUnknown && !accountPanel.busy() {
		dialog.probeRemote(app)
	}

	if accountPanel.newSeed.Clicked(gtx) {
		dialog.avatarSeed = config.NewAvatarSeed()
	}

	if accountPanel.cancel.Clicked(gtx) && accountPanel.stop != nil {
		accountPanel.stop()
	}

	dialog.updateServer(app, gtx)

	if accountPanel.busy() {
		return
	}

	cloud := app.CloudSync()

	if accountPanel.signIn.Clicked(gtx) {
		dialog.enterAccount(app, cloud.SignInGoogle)
	}

	if accountPanel.again.Clicked(gtx) {
		dialog.enterAccount(app, cloud.SignInAgain)
	}

	if accountPanel.signOut.Clicked(gtx) {
		dialog.leaveAccount(app, state)
	}

	if accountPanel.turnOn.Clicked(gtx) {
		dialog.turnOnSync(app)
	}

	if accountPanel.syncNow.Clicked(gtx) && state.Ready() {
		accountPanel.report(nil, "")
		dialog.runSync(app)
	}
}

func (dialog *Dialog) updateServer(app base.Host, gtx Context) {
	panel := &dialog.account
	asked := panel.find.Clicked(gtx)

	for {
		event, ok := panel.address.Update(gtx)

		if !ok {
			break
		}

		switch event.(type) {
		case widget.SubmitEvent:
			asked = true
		case widget.ChangeEvent:
			panel.providers, panel.enter, panel.problem = nil, nil, ""
		}
	}

	if asked && !panel.busy() {
		dialog.findServer(app)
	}

	for index := range panel.enter {
		if !panel.enter[index].Clicked(gtx) || panel.busy() {
			continue
		}

		server, provider := panel.server, panel.providers[index]
		dialog.enterAccount(app, func(ctx context.Context, browser signin.Browser) error {
			return app.CloudSync().SignInServer(ctx, server, provider, browser)
		})
	}
}

func (dialog *Dialog) findServer(app base.Host) {
	panel := &dialog.account
	server, err := sso.CleanAddress(panel.address.Text())
	panel.report(nil, "")
	panel.problem = accountsync.Explain(err)

	if err != nil {
		return
	}

	panel.start(app, networkTimeout, func(ctx context.Context) accountOutcome {
		providers, err := sso.Providers(ctx, server)
		return accountOutcome{server: server, providers: providers, problem: accountsync.Explain(err)}
	})
}

func (dialog *Dialog) enterAccount(app base.Host, enter func(ctx context.Context, browser signin.Browser) error) {
	panel := &dialog.account
	panel.report(nil, "")
	panel.waiting = true
	browser := signin.Browser{Open: app.OpenURL, Listen: signin.Loopback}

	panel.start(app, signInTimeout, func(ctx context.Context) accountOutcome {
		err := enter(ctx, browser)
		return accountOutcome{entered: err == nil, err: err}
	})
}

func (dialog *Dialog) leaveAccount(app base.Host, state vault.SyncState) {
	panel := &dialog.account
	panel.probe, panel.remote = remoteUnknown, nil
	panel.address.SetText(state.Account.Server)
	panel.report(nil, signedOutText(app.Vault().Snapshot()))

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), networkTimeout)
		defer cancel()
		defer app.Invalidate()
		app.CloudSync().SignOut(ctx)
	}()
}

func (dialog *Dialog) finishAccount(app base.Host, outcome accountOutcome) {
	accountPanel := &dialog.account
	accountPanel.report(outcome.err, "")
	accountPanel.problem = outcome.problem

	if outcome.probed && outcome.err == nil {
		accountPanel.remote = outcome.remote
		accountPanel.probe = remoteMissing

		if outcome.remote != nil {
			accountPanel.probe = remoteFound
		}
	}

	if outcome.probed && outcome.err != nil {
		accountPanel.probe = remoteFailed
	}

	if outcome.entered {
		accountPanel.probe = remoteUnknown
	}

	if outcome.providers != nil {
		accountPanel.server, accountPanel.providers = outcome.server, outcome.providers
		accountPanel.enter = make([]widget.Clickable, len(outcome.providers))
	}

	if outcome.result == nil || outcome.err != nil {
		return
	}

	accountPanel.syncKey.SetText("")
	accountPanel.confirm.SetText("")

}

func (dialog *Dialog) probeRemote(app base.Host) {
	accountPanel := &dialog.account
	accountPanel.probe = remoteChecking
	accountPanel.start(app, networkTimeout, func(ctx context.Context) accountOutcome {
		raw, err := app.CloudSync().Remote(ctx)

		if errors.Is(err, cloudsync.ErrNoFile) {
			return accountOutcome{probed: true}
		}

		return accountOutcome{probed: true, remote: raw, err: err}
	})
}

func (dialog *Dialog) turnOnSync(app base.Host) {
	accountPanel := &dialog.account
	secret, remote := accountPanel.syncKey.Text(), accountPanel.remote

	if accountPanel.probe != remoteFound && secret != accountPanel.confirm.Text() {
		accountPanel.report(accountsync.ErrKeys, "")
		return
	}

	accountPanel.report(nil, "")
	accountPanel.start(app, networkTimeout, func(ctx context.Context) accountOutcome {
		result, err := app.CloudSync().TurnOn(ctx, remote, secret)
		return accountOutcome{result: &result, err: err}
	})
}

func (dialog *Dialog) runSync(app base.Host) {
	dialog.account.start(app, networkTimeout, func(ctx context.Context) accountOutcome {
		result, err := app.CloudSync().Now(ctx)
		return accountOutcome{result: &result, err: err}
	})
}

func (dialog *Dialog) profilePage(app base.Host, page page) []layout.FlexChild {
	state := app.Vault().Sync()
	children := []layout.FlexChild{
		page.header(settingsPages[pageProfile].title),
		layout.Rigid(func(gtx Context) Dimensions { return dialog.accountCard(app, state, gtx) }),
	}

	switch {
	case !state.SignedIn():
		children = append(children, page.group("Your server", dialog.serverRows(page)...))
	case state.Ready():
		children = append(children, page.group("Sync", dialog.syncRows(app, state, page)...))

		if teams := dialog.teamRows(app, page); len(teams) > 0 {
			children = append(children, page.group("Teams", teams...))
		}
	case state.SignedIn():
		children = append(children, page.group("Encryption key", dialog.keyRows(page)...))
	}

	return children
}

func (dialog *Dialog) accountCard(app base.Host, state vault.SyncState, gtx Context) Dimensions {
	ui := app.Kit()
	panel := &dialog.account
	card := hero{
		title:    "Sign in to sync",
		subtitle: "Keep your hosts, keys and snippets on every device. End-to-end encrypted: only you can read them.",
	}
	var picture []byte

	if state.SignedIn() {
		card.title, card.subtitle, picture = state.Account.Name, state.Account.Email, state.Account.Picture

		if card.subtitle == "" {
			card.subtitle = accountsync.StoreName(*state.Account)
		}
	}

	if panel.waiting {
		card.pill = "Waiting for your browser…"
	}

	card.art = func(gtx Context) Dimensions { return dialog.accountAvatar(gtx, picture, state.SignedIn()) }
	card.action = dialog.accountAction(ui, state)

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx Context) Dimensions { return heroCard(ui, gtx, card) }),
		layout.Rigid(func(gtx Context) Dimensions { return dialog.accountMessage(ui, gtx, panel) }),
	)
}

func (dialog *Dialog) accountAvatar(gtx Context, picture []byte, signedIn bool) Dimensions {
	panel := &dialog.account
	size := gtx.Dp(profileAvatarSize)

	if signedIn {
		return panel.photo.Layout(gtx, picture, dialog.avatarSeed, size)
	}

	return panel.newSeed.Layout(gtx, func(gtx Context) Dimensions { return avatar.Layout(gtx, dialog.avatarSeed, size) })
}

func (dialog *Dialog) accountAction(ui *kit.Kit, state vault.SyncState) layout.Widget {
	panel := &dialog.account

	switch {
	case panel.waiting:
		return func(gtx Context) Dimensions { return ui.Button(gtx, &panel.cancel, kit.Secondary, nil, "Cancel") }
	case state.SignedIn():
		return func(gtx Context) Dimensions { return ui.Button(gtx, &panel.signOut, kit.Secondary, nil, "Sign out") }
	case !google.Configured():
		return nil
	}

	return func(gtx Context) Dimensions {
		return ui.Button(gtx, &panel.signIn, kit.Primary, icons.Google, "Continue with Google")
	}
}

func (dialog *Dialog) accountMessage(ui *kit.Kit, gtx Context, panel *accountPanel) Dimensions {
	if panel.message == "" {
		return Dimensions{}
	}

	color := ui.Th.TextMuted

	if panel.failed {
		color = ui.Th.Danger
	}

	return layout.Inset{Bottom: groupGap}.Layout(gtx, func(gtx Context) Dimensions {
		return ui.Label(gtx, kit.TextStyle{Color: color, MaxLines: 3}, panel.message)
	})
}

func (dialog *Dialog) serverRows(page page) []layout.Widget {
	ui := page.ui
	panel := &dialog.account
	label := "Continue"

	if panel.busy() && !panel.waiting {
		label = "Looking…"
	}

	rows := []layout.Widget{page.item("Address", "", func(gtx Context) Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(page.width(serverField, func(gtx Context) Dimensions {
				return ui.Field(gtx, &panel.address, kit.FieldOpts{Hint: "sync.example.com", Invalid: panel.problem != "", Problem: panel.problem})
			})),
			layout.Rigid(kit.Gap(8)),
			layout.Rigid(func(gtx Context) Dimensions { return ui.Button(gtx, &panel.find, kit.Secondary, nil, label) }),
		)
	})}

	for index, provider := range panel.providers {
		rows = append(rows, page.item(provider.Name, sso.Place(panel.server, provider.Mode, provider.Company), func(gtx Context) Dimensions {
			return ui.Button(gtx, &panel.enter[index], kit.Primary, nil, "Sign in")
		}))
	}

	return rows
}

func (dialog *Dialog) keyRows(page page) []layout.Widget {
	ui := page.ui
	panel := &dialog.account

	field := func(editor *widget.Editor, hint string) layout.Widget {
		return page.width(wideField, func(gtx Context) Dimensions {
			return ui.Field(gtx, editor, kit.FieldOpts{Icon: icons.Lock, Hint: hint})
		})
	}

	switch panel.probe {
	case remoteUnknown, remoteChecking:
		return []layout.Widget{page.note("Checking your account…", ui.Th.TextMuted)}
	case remoteFailed:
		return []layout.Widget{page.item("Your account couldn't be checked", "", func(gtx Context) Dimensions {
			if panel.retry.Clicked(gtx) {
				panel.probe = remoteUnknown
			}

			return ui.Button(gtx, &panel.retry, kit.Secondary, icons.Refresh, "Try again")
		})}
	case remoteFound:
		return []layout.Widget{
			page.item("Encryption key", "Enter the key you chose on your other device.", field(&panel.syncKey, "Encryption key")),
			dialog.keyButton(page, "Unlock and sync"),
		}
	}

	return []layout.Widget{
		page.note("Everything is encrypted on this computer before it's uploaded, so your account only ever stores sealed data. Pick a key only you know: Windgate can't recover it.", ui.Th.TextMuted),
		page.item("Encryption key", fmt.Sprintf("At least %d characters. You'll enter it once on each device.", accountsync.MinKey), field(&panel.syncKey, "Encryption key")),
		page.item("Repeat it", "", field(&panel.confirm, "Encryption key again")),
		dialog.keyButton(page, "Turn on sync"),
	}
}

func (dialog *Dialog) keyButton(page page, label string) layout.Widget {
	panel := &dialog.account

	if panel.busy() {
		label = "Encrypting…"
	}

	return page.block(func(gtx Context) Dimensions {
		return page.ui.Button(gtx, &panel.turnOn, kit.Primary, icons.Lock, label)
	})
}

func signedOutText(data vault.Data) string {
	if len(data.Teams) > 0 {
		return "Signed out. Your own hosts stay on this computer; your teams' don't."
	}

	return "Signed out. Your hosts stay on this computer."
}

func (dialog *Dialog) teamRows(app base.Host, page page) []layout.Widget {
	store := app.Vault()

	if dialog.account.teamsRev != store.Revision() {
		dialog.account.teamsRev, dialog.account.shared = store.Revision(), store.Snapshot()
	}

	rows := make([]layout.Widget, 0, len(dialog.account.shared.Teams))

	for _, team := range dialog.account.shared.Teams {
		rows = append(rows, page.item(team.Name, sharing.About(dialog.account.shared, team), func(gtx Context) Dimensions {
			return page.ui.Label(gtx, kit.TextStyle{Color: page.ui.Th.TextMuted}, sharing.Access(team))
		}))
	}

	return rows
}

func (dialog *Dialog) syncRows(app base.Host, state vault.SyncState, page page) []layout.Widget {
	ui := page.ui
	panel := &dialog.account
	cloud := app.CloudSync().Status()
	status := "Not synced yet."

	if !state.LastSync.IsZero() {
		status = "Last synced " + state.LastSync.Local().Format(lastSyncLayout) + "."
	}

	if panel.busy() || cloud.Running {
		status = "Syncing…"
	}

	conflicts := cloud.Conflicts

	rows := []layout.Widget{
		page.item(accountsync.StoreName(*state.Account), status+" Syncs on its own when something changes. End-to-end encrypted.", func(gtx Context) Dimensions {
			return ui.Button(gtx, &panel.syncNow, kit.Secondary, icons.Refresh, "Sync now")
		}),
	}

	ended := errors.Is(cloud.Err, cloudsync.ErrSignedOut)

	if ended {
		rows[0] = page.itemColor(accountsync.StoreName(*state.Account), accountsync.Explain(cloud.Err), ui.Th.Danger, func(gtx Context) Dimensions {
			return ui.Button(gtx, &panel.again, kit.Primary, nil, "Sign in again")
		})
	}

	if cloud.Err != nil && !ended && !panel.busy() {
		rows = append(rows, page.note("The last sync failed. "+accountsync.Explain(cloud.Err), ui.Th.Danger))
	}

	if len(conflicts) > 0 {
		changed := "1 item"

		if len(conflicts) > 1 {
			changed = fmt.Sprintf("%d items", len(conflicts))
		}

		summary := changed + " with two versions: yours and " + conflicts[0].Device + "'s. Nothing is uploaded until you pick which version to keep."
		rows = append(rows, page.itemColor("Needs your review", summary, ui.Th.Warning, func(gtx Context) Dimensions {
			if panel.review.Clicked(gtx) {
				app.Open(syncconflicts.New(app, conflicts))
			}

			return ui.Button(gtx, &panel.review, kit.Primary, nil, "Review")
		}))
	}

	return rows
}
