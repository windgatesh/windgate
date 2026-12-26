package onboarding

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"time"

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
)

type (
	Context    = base.Context
	Dimensions = base.Dimensions
)

const (
	stepHome = iota
	stepLook
	stepWindow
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

var backdropKinds = []string{config.BackdropNone, config.BackdropAcrylic}

var cursorStyles = []string{config.CursorBlock, config.CursorBar, config.CursorUnderline}

var appIcons = []string{config.AppIconDark, config.AppIconLight}

var titles = [steps]string{
	stepLook:     "Pick a theme",
	stepWindow:   "Make it yours",
	stepTerminal: "Your terminal",
	stepSecurity: "Set a master password",
	stepHosts:    "Add your servers",
	stepDone:     "Three keys away",
}

type Intro struct {
	app  base.Host
	step int

	openAt  time.Time
	begin   widget.Clickable
	blocks  [blockCount]block.Block
	replica replica
	lock    lockView
	visible kit.Anim
	raised  kit.Anim
	held    [blockCount]bool
	normal  *theme.Theme
	found   []sshconfig.Entry
	former  int
	cloth   cloth
	bar     bar

	lift     atomic.Uint32
	behind   op.CallOp
	typedLen int
	skipped  atomic.Bool

	finishArrival func()

	stepAt  time.Time
	leaveAt time.Time
	blocker bool
	body    kit.ScrollList

	themes   themegrid.Grid
	termFont kit.Select
	backdrop choice
	letters  letters
	room     int
	shell    choice
	cursor   choice
	appIcon  choice
	demo     demo

	password, confirm widget.Editor
	openWith          choice
	peek              widget.Clickable
	passErr, lastErr  string

	sshHosts   int
	importSSH  widget.Clickable
	address    widget.Editor
	addServer  widget.Clickable
	servers    []*server
	imported   bool
	importedAt time.Time

	openPalette bool
	pressedKeys bool

	back, next, skip widget.Clickable
}

func New(app base.Host) *Intro {
	settings := app.Settings()
	intro := &Intro{app: app, former: noStep}
	intro.termFont.Height = selectHeight
	intro.backdrop.Value = slices.Index(backdropKinds, settings.Backdrop)
	intro.address.SingleLine, intro.address.Submit = true, true
	intro.themes.Tile, intro.themes.Share = themeTile, themeShare

	for _, editor := range []*widget.Editor{&intro.password, &intro.confirm} {
		editor.SingleLine, editor.Submit, editor.Mask = true, true, hiddenLetter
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

	if settings.AppIcon == config.AppIconLight {
		intro.appIcon.Value = 1
	}

	if home, err := os.UserHomeDir(); err == nil {
		res, _ := sshconfig.Parse(filepath.Join(home, ".ssh", "config"))
		intro.sshHosts = len(res.Entries)
		intro.found = res.Entries[:min(len(res.Entries), foundRows)]
		intro.listFound()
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
	intro.held, intro.pressedKeys = [blockCount]bool{true, true, true}, true

	if intro.openPalette {
		intro.app.ShowPalette()
	}
}

func (intro *Intro) finish() bool {
	intro.apply(func(settings *config.Settings) { settings.Onboarded = true })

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

	if !keyless && intro.openWith.Value == openPassword {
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

	if icon := appIcons[intro.appIcon.Value]; icon != settings.AppIcon {
		intro.apply(func(settings *config.Settings) { settings.AppIcon = icon })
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

	if picked := intro.backdrop.Value; picked != nothing && backdropKinds[picked] != settings.Backdrop {
		intro.apply(func(settings *config.Settings) { settings.Backdrop = backdropKinds[picked] })
	}

	if typedLen := intro.password.Len() + intro.confirm.Len(); typedLen != intro.typedLen {
		intro.typedLen, intro.passErr = typedLen, ""
	}

	if intro.importSSH.Clicked(gtx) && !intro.imported {
		intro.imported, intro.importedAt = true, now
		intro.app.ImportSSHConfig()
	}

	intro.readServer(gtx)
	submitted := intro.readPasswords(gtx)

	for !intro.termFont.IsOpen() {
		ev, ok := gtx.Event(key.Filter{Name: key.NameEscape})

		if !ok {
			break
		}

		if keyEvent, ok := ev.(key.Event); ok && keyEvent.State == key.Press {
			intro.leave(now)
			return false
		}
	}

	_, changing := intro.shownStep(now)

	if intro.back.Clicked(gtx) && !changing && intro.step > 0 {
		intro.goTo(intro.step-1, now)
	}

	if intro.skip.Clicked(gtx) && !changing && intro.step < stepDone {
		intro.password.SetText("")
		intro.confirm.SetText("")
		intro.goTo(intro.step+1, now)
		return false
	}

	if (intro.next.Clicked(gtx) || submitted) && !changing {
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
	cover := intro.cover(gtx.Now)
	kit.Rect(gtx, image.Rectangle{Max: size}, kit.Fade(theme.Solid(intro.normal.Window), cover))

	if intro.Leaving() {
		if cover == 1 {
			intro.drawCloth(gtx)
		}

		return intro.farewell(gtx)
	}

	if intro.opening(gtx) {
		return false
	}

	intro.drawCloth(gtx)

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

	intro.app.TitleBar(gtx)
	return false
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

func (intro *Intro) content(gtx Context, step int) {
	_, column := intro.places(gtx, gtx.Constraints.Max)
	_, leaving := intro.shownStep(gtx.Now)

	if leaving {
		gtx = gtx.Disabled()
	}

	defer op.Offset(column.Min).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Constraints{Min: image.Pt(column.Dx(), 0), Max: column.Size()}
	height := min(column.Dy(), gtx.Dp(blockHeight))
	defer op.Offset(image.Pt(0, (column.Dy()-height)/2)).Push(gtx.Ops).Pop()
	bar := height - gtx.Dp(footerHeight)
	gtx.Constraints.Max.Y = max(bar-gtx.Dp(footerGap-bodyRoom), 0)
	layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(intro.title(titles[step])),
		layout.Rigid(kit.Gap(26-bodyRoom)),
		layout.Flexed(1, func(gtx Context) Dimensions { return intro.scrollBody(gtx, step) }),
	)

	defer op.Offset(image.Pt(0, bar)).Push(gtx.Ops).Pop()
	gtx.Constraints.Max.Y = gtx.Dp(footerHeight)
	intro.placeBar(gtx, step)
}

const (
	titleSize   = unit.Sp(34)
	bodyRoom    = unit.Dp(18)
	blockHeight = unit.Dp(580)
)

func (intro *Intro) scrollBody(gtx Context, step int) Dimensions {
	gutter := gtx.Dp(bodyGutter)
	width := gtx.Constraints.Max.X
	gtx.Constraints.Min = image.Point{}
	gtx.Constraints.Max.X += 2 * gutter
	intro.room = max(gtx.Constraints.Max.Y-2*gtx.Dp(bodyRoom), 0)

	defer op.Offset(image.Pt(-gutter, 0)).Push(gtx.Ops).Pop()
	dims := intro.app.Kit().List(gtx, &intro.body, 1, func(gtx Context, _ int) Dimensions {
		return layout.Inset{Left: bodyGutter, Right: bodyGutter, Top: bodyRoom, Bottom: bodyRoom}.Layout(gtx, func(gtx Context) Dimensions { return intro.stepBody(gtx, step) })
	})

	return Dimensions{Size: image.Pt(width, dims.Size.Y)}
}

func (intro *Intro) stepBody(gtx Context, step int) Dimensions {
	switch step {
	case stepLook:
		return intro.look(gtx)
	case stepWindow:
		return intro.window(gtx)
	case stepTerminal:
		return intro.terminal(gtx)
	case stepSecurity:
		return intro.security(gtx)
	case stepHosts:
		return intro.addServers(gtx)
	case stepDone:
		return intro.shortcuts(gtx)
	}

	return Dimensions{}
}
