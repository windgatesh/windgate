package onboarding

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/windgatesh/windgate/internal/common/block"
	"github.com/windgatesh/windgate/internal/common/fonts"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/common/theme"
	"github.com/windgatesh/windgate/internal/common/themegrid"
	"github.com/windgatesh/windgate/internal/core/config"
	"github.com/windgatesh/windgate/internal/core/sshconfig"
	"github.com/windgatesh/windgate/internal/core/vault"
	"github.com/windgatesh/windgate/internal/desktop/base"
	"github.com/windgatesh/windgate/internal/desktop/hosts"
)

type (
	Context    = base.Context
	Dimensions = base.Dimensions
)

const (
	stepHome = iota
	stepLook
	stepTerminal
	stepSecurity
	stepHosts
	stepDone
	steps
)

const (
	minPassword = vault.MinPassword
	bodyGutter  = 12
	noStep      = -1
	firstRow    = 2
	foundRows   = 6
)

var cursorStyles = []string{config.CursorBlock, config.CursorBar, config.CursorUnderline}

var titles = [steps]string{
	stepLook:     "Pick your look",
	stepTerminal: "Your terminal",
	stepSecurity: "Protect your vault",
	stepHosts:    "Bring your servers",
	stepDone:     "Three keys away",
}

var says = [steps]string{
	stepLook:     "Point at one to see it, click to keep it.",
	stepTerminal: "The shell that opens with every new tab, and how it looks.",
	stepSecurity: "Hosts and keys are encrypted. A password locks them.",
	stepHosts:    "Import them, add one now, or do it later.",
	stepDone:     "Search Everywhere finds hosts, commands and settings. Press the keys to try it.",
}

type Intro struct {
	app  base.Host
	step int

	openAt   time.Time
	begin    widget.Clickable
	blocks   [blockCount]block.Block
	replica  replica
	card     vaultCard
	visible  kit.Anim
	raised   kit.Anim
	held     [blockCount]bool
	normal   *theme.Theme
	found    []sshconfig.Entry
	former   int
	typedLen int
	skipped  atomic.Bool

	finishArrival func()

	stepAt  time.Time
	leaveAt time.Time
	blocker bool
	body    kit.ScrollList

	themes    themegrid.Grid
	iconDark  widget.Clickable
	iconLight widget.Clickable
	termFont  kit.Select
	shell     kit.Select
	cursor    kit.Segmented

	password, confirm widget.Editor
	osUnlock          widget.Bool
	passErr, lastErr  string

	sshHosts   int
	importSSH  widget.Clickable
	addHost    widget.Clickable
	imported   bool
	importedAt time.Time
	openEditor bool

	openPalette bool
	pressedKeys bool

	back, next, skip widget.Clickable
}

func New(app base.Host) *Intro {
	settings := app.Settings()
	intro := &Intro{app: app, former: noStep}
	intro.osUnlock.Value = true

	for _, editor := range []*widget.Editor{&intro.password, &intro.confirm} {
		editor.SingleLine, editor.Mask = true, '•'
	}

	for index, terminalFont := range fonts.TerminalFonts {
		if terminalFont == settings.TerminalFont {
			intro.termFont.Value = index
		}
	}

	for index, profile := range app.Profiles() {
		if profile.ID == settings.Shell {
			intro.shell.Value = index
		}
	}

	for index, cursorStyle := range cursorStyles {
		if cursorStyle == settings.CursorStyle {
			intro.cursor.Value = index
		}
	}

	if home, err := os.UserHomeDir(); err == nil {
		res, _ := sshconfig.Parse(filepath.Join(home, ".ssh", "config"))
		intro.sshHosts = len(res.Entries)
		intro.found = res.Entries[:min(len(res.Entries), foundRows)]
	}

	return intro
}

func (intro *Intro) apply(fn func(settings *config.Settings)) {
	settings := intro.app.Settings()
	fn(&settings)
	intro.app.UpdateSettings(settings)
}

func (intro *Intro) leave(now time.Time) {
	if !intro.leaveAt.IsZero() {
		return
	}

	intro.leaveAt = now
}

func (intro *Intro) finish() bool {
	intro.apply(func(settings *config.Settings) { settings.Onboarded = true })

	if intro.openEditor {
		intro.app.OpenDocked(base.Right, hosts.NewEditor(intro.app, hosts.Defaults()))
	}

	if intro.openPalette {
		intro.app.ShowPalette()
	}

	return true
}

func (intro *Intro) savePassword() bool {
	pass := intro.password.Text()
	keyless := !intro.app.Vault().OSUnlock()

	if pass == "" && !keyless {
		return true
	}

	switch {
	case keyless && len([]rune(pass)) < minPassword:
		intro.passErr = fmt.Sprintf("Windgate can't reach a system keyring here, so it needs a master password of at least %d characters.", minPassword)
		return false
	case len([]rune(pass)) < minPassword:
		intro.passErr = fmt.Sprintf("Use at least %d characters, or leave it empty to skip.", minPassword)
		return false
	case pass != intro.confirm.Text():
		intro.passErr = "The passwords don't match."
		return false
	}

	store := intro.app.Vault()

	if err := store.SetPassword("", pass); err != nil {
		intro.passErr = err.Error()
		return false
	}

	if !keyless && !intro.osUnlock.Value {
		store.SetOSUnlock(false)
	}

	intro.password.SetText("")
	intro.confirm.SetText("")
	return true
}

func (intro *Intro) update(gtx Context) bool {
	now := gtx.Now
	settings := intro.app.Settings()

	if index, clicked := intro.themes.Clicked(gtx); clicked && theme.Names[index] != settings.Theme {
		intro.apply(func(settings *config.Settings) { settings.Theme = theme.Names[index] })
	}

	intro.readKeys(gtx)

	if intro.iconDark.Clicked(gtx) {
		intro.apply(func(settings *config.Settings) { settings.AppIcon = config.AppIconDark })
	}

	if intro.iconLight.Clicked(gtx) {
		intro.apply(func(settings *config.Settings) { settings.AppIcon = config.AppIconLight })
	}

	if file := fonts.TerminalFonts[intro.termFont.Value]; file != settings.TerminalFont {
		intro.apply(func(settings *config.Settings) { settings.TerminalFont = file })
	}

	if ps := intro.app.Profiles(); intro.shell.Value < len(ps) && ps[intro.shell.Value].ID != settings.Shell {
		id := ps[intro.shell.Value].ID
		intro.apply(func(settings *config.Settings) { settings.Shell = id })
	}

	if command := cursorStyles[intro.cursor.Value]; command != settings.CursorStyle {
		intro.apply(func(settings *config.Settings) { settings.CursorStyle = command })
	}

	if typedLen := intro.password.Len() + intro.confirm.Len(); typedLen != intro.typedLen {
		intro.typedLen, intro.passErr = typedLen, ""
	}

	if intro.importSSH.Clicked(gtx) && !intro.imported {
		intro.imported, intro.importedAt = true, now
		intro.app.ImportSSHConfig()
	}

	if intro.addHost.Clicked(gtx) {
		intro.openEditor = true
		intro.goTo(stepDone, now)
	}

	for {
		ev, ok := gtx.Event(key.Filter{Name: key.NameEscape})

		if !ok {
			break
		}

		if keyEvent, ok := ev.(key.Event); ok && keyEvent.State == key.Press {
			intro.leave(now)
			return false
		}
	}

	if intro.skip.Clicked(gtx) {
		intro.leave(now)
		return false
	}

	if intro.back.Clicked(gtx) && intro.step > 0 {
		intro.goTo(intro.step-1, now)
	}

	if intro.next.Clicked(gtx) {
		switch {
		case intro.step == stepDone:
			intro.leave(now)
		case intro.step == stepSecurity && !intro.savePassword():
		default:
			intro.goTo(intro.step+1, now)
		}
	}

	return false
}

func (intro *Intro) Layout(gtx Context) bool {
	size := gtx.Constraints.Max
	intro.normal = intro.app.Kit().Th
	base := intro.normal.Window
	base.A = 0xff
	kit.Rect(gtx, image.Rectangle{Max: size}, kit.Fade(base, 1-intro.gone(gtx.Now)))

	if !intro.leaveAt.IsZero() {
		return intro.farewell(gtx)
	}

	if intro.opening(gtx) {
		return false
	}

	intro.shutInput(gtx)

	if intro.step == stepHome {
		intro.homeInput(gtx)
	}

	if intro.update(gtx) {
		return true
	}

	intro.scene(gtx)

	if step, _ := intro.shownStep(gtx.Now); step != stepHome {
		intro.content(gtx, step)
	}

	intro.titleBar(gtx)
	return false
}

func (intro *Intro) titleBar(gtx Context) {
	if intro.blocks[0].Shape().Area().Max.X < gtx.Constraints.Max.X-gtx.Dp(controlsWidth) {
		intro.app.TitleBar(gtx)
		return
	}

	intro.app.Kit().Inverted(func() { intro.app.TitleBar(gtx) })
}

func (intro *Intro) shutInput(gtx Context) {
	area := clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops)
	event.Op(gtx.Ops, &intro.blocker)
	area.Pop()

	for {
		if _, ok := gtx.Event(pointer.Filter{Target: &intro.blocker, Kinds: pointer.Press | pointer.Release | pointer.Scroll}); !ok {
			return
		}
	}
}

const controlsWidth = unit.Dp(130)

func (intro *Intro) content(gtx Context, step int) {
	ui := intro.app.Kit()
	th := ui.Th
	_, column := intro.places(gtx, gtx.Constraints.Max)
	_, leaving := intro.shownStep(gtx.Now)

	if leaving {
		gtx = gtx.Disabled()
	}

	defer op.Offset(column.Min).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Constraints{Min: image.Pt(column.Dx(), 0), Max: column.Size()}
	macro := op.Record(gtx.Ops)
	dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(intro.rise(0, func(gtx Context) Dimensions {
			return ui.Label(gtx, kit.TextStyle{Size: titleSize, Weight: font.SemiBold}, titles[step])
		})),
		layout.Rigid(kit.Gap(8)),
		layout.Rigid(intro.rise(1, func(gtx Context) Dimensions {
			return ui.Label(gtx, kit.TextStyle{Color: th.TextMuted, MaxLines: 3}, says[step])
		})),
		layout.Rigid(kit.Gap(26)),
		layout.Flexed(1, func(gtx Context) Dimensions { return intro.scrollBody(gtx, step) }),
		layout.Rigid(kit.Gap(30)),
		layout.Rigid(intro.rise(firstRow+3, func(gtx Context) Dimensions { return intro.footer(gtx, step) })),
	)
	content := macro.Stop()
	defer op.Offset(image.Pt(0, max((column.Dy()-dims.Size.Y)/2, 0))).Push(gtx.Ops).Pop()
	content.Add(gtx.Ops)
}

const titleSize = unit.Sp(34)

func (intro *Intro) scrollBody(gtx Context, step int) Dimensions {
	gutter := gtx.Dp(bodyGutter)
	width := gtx.Constraints.Max.X
	gtx.Constraints.Min = image.Point{}
	gtx.Constraints.Max.X += 2 * gutter

	defer op.Offset(image.Pt(-gutter, 0)).Push(gtx.Ops).Pop()
	dims := intro.app.Kit().List(gtx, &intro.body, 1, func(gtx Context, _ int) Dimensions {
		return layout.Inset{Left: bodyGutter, Right: bodyGutter}.Layout(gtx, func(gtx Context) Dimensions { return intro.stepBody(gtx, step) })
	})

	return Dimensions{Size: image.Pt(width, dims.Size.Y)}
}

func (intro *Intro) stepBody(gtx Context, step int) Dimensions {
	switch step {
	case stepLook:
		return intro.look(gtx)
	case stepTerminal:
		return intro.terminal(gtx)
	case stepSecurity:
		return intro.security(gtx)
	case stepHosts:
		return intro.servers(gtx)
	case stepDone:
		return intro.shortcuts(gtx)
	}

	return Dimensions{}
}

func (intro *Intro) footer(gtx Context, step int) Dimensions {
	ui := intro.app.Kit()
	next := "Continue"

	if step == stepDone {
		next = "Open Windgate"
	}

	children := []layout.FlexChild{
		layout.Rigid(func(gtx Context) Dimensions {
			defer op.Offset(image.Pt(-gtx.Dp(ghostInset), 0)).Push(gtx.Ops).Pop()
			return ui.Button(gtx, &intro.back, kit.Ghost, nil, "Back")
		}),
		layout.Flexed(1, func(gtx Context) Dimensions { return Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 0)} }),
	}

	if step < stepDone {
		children = append(children, layout.Rigid(func(gtx Context) Dimensions { return ui.Button(gtx, &intro.skip, kit.Ghost, nil, "Skip") }), layout.Rigid(kit.Gap(8)))
	}

	children = append(children, layout.Rigid(func(gtx Context) Dimensions { return ui.Button(gtx, &intro.next, kit.Primary, nil, next) }))
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
}

const ghostInset = 14
