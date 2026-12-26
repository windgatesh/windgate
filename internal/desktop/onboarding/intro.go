package onboarding

import (
	"image"
	"image/color"
	"slices"
	"sync/atomic"
	"time"

	"gioui.org/io/key"
	"gioui.org/op"
	"gioui.org/text"

	"github.com/windgatesh/windgate/internal/common/fonts"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/common/theme"
	"github.com/windgatesh/windgate/internal/core/config"
	"github.com/windgatesh/windgate/internal/desktop/base"
)

type (
	Context    = base.Context
	Dimensions = base.Dimensions
)

const (
	stepHome = iota
	stepTheme
	stepBackground
	stepFont
	stepServers
	stepPassword
	steps
)

type Intro struct {
	app  base.Host
	page page

	step, last int
	passage    passage

	openAt        time.Time
	leaveAt       time.Time
	lift          atomic.Uint32
	skipped       atomic.Bool
	finishArrival func()
	behind        op.CallOp

	cloth   cloth
	sweep   sweep
	stage   stage
	forward forward
	corner  corner
	aside   aside
	refocus bool

	themes    wheel
	faces     wheel
	glass     glass
	turned    turned
	caret     caret
	terminals *text.Shaper
	servers   servers
	password  password
}

func New(app base.Host) *Intro {
	settings := app.Settings()
	intro := &Intro{app: app, last: stepPassword, refocus: true}
	intro.passage.former = noStep
	intro.themes.at = max(slices.Index(theme.Names, settings.Theme), 0)
	intro.faces.at = max(slices.Index(fonts.TerminalFonts, settings.TerminalFont), 0)
	intro.glass.wheel.at = max(slices.Index(backdropKinds, settings.Backdrop), 0)
	intro.caret.style = max(slices.Index(cursorStyles, settings.CursorStyle), 0)
	intro.password.start(!app.Vault().OSUnlock())
	intro.servers.find(app.Vault())

	if app.Vault().HasPassword() {
		intro.last = stepServers
	}

	return intro
}

func (intro *Intro) Leaving() bool { return !intro.leaveAt.IsZero() }

func (intro *Intro) apply(change func(settings *config.Settings)) {
	settings := intro.app.Settings()
	change(&settings)
	intro.app.UpdateSettings(settings)
}

func (intro *Intro) ink(now time.Time) color.NRGBA {
	return intro.tones(now).text
}

func (intro *Intro) Layout(gtx Context) bool {
	intro.page = pageOf(gtx, gtx.Constraints.Max)
	cover := intro.cover(gtx.Now)
	intro.applyGlass(gtx)

	if cover < 1 || intro.glass.shown <= 0 {
		kit.Rect(gtx, image.Rectangle{Max: intro.page.size}, kit.Fade(intro.tones(gtx.Now).dye.Base, cover))
	}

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
	intro.readKeys(gtx)
	intro.readClicks(gtx)
	intro.readStage(gtx)

	if intro.Leaving() {
		gtx.Execute(op.InvalidateCmd{})
	}

	intro.stage.begin()
	intro.contents(gtx)
	intro.drawCorner(gtx, 1)
	intro.drawAside(gtx)
	intro.drawForward(gtx)
	intro.app.TitleBar(gtx)
	intro.focus(gtx)
	return false
}

func (intro *Intro) contents(gtx Context) {
	former, came := intro.passage.phases(gtx.Now, intro.page)

	if came.shown < 1 || came.down != 0 || former.shown > 0 {
		gtx.Execute(op.InvalidateCmd{})
	}

	if former.shown > 0 {
		intro.content(gtx.Disabled(), intro.passage.former, former, false)
	}

	intro.content(gtx, intro.step, came, true)
}

func (intro *Intro) content(gtx Context, step int, phase phase, live bool) {
	defer op.Offset(image.Pt(0, int(phase.down))).Push(gtx.Ops).Pop()
	ink := kit.Fade(intro.ink(gtx.Now), phase.shown)

	switch step {
	case stepHome:
		slide(gtx, phase.shown, 0, func(gtx Context) Dimensions { return intro.home(gtx, intro.page.size) })
	case stepTheme:
		intro.drawThemes(gtx, ink, live)
	case stepBackground:
		intro.drawGlass(gtx, ink, live)
	case stepFont:
		intro.drawFaces(gtx, ink, live)
	case stepServers:
		intro.drawServers(gtx, ink, live)
	case stepPassword:
		intro.drawPassword(gtx, ink, live)
	}
}

func (intro *Intro) focus(gtx Context) {
	if !intro.refocus {
		return
	}

	intro.refocus = false

	switch {
	case intro.step == stepServers:
		gtx.Execute(key.FocusCmd{Tag: &intro.servers.line.editor})
	case intro.step == stepPassword && intro.password.wheel.at == withPassword:
		gtx.Execute(key.FocusCmd{Tag: &intro.password.line.editor})
	default:
		gtx.Execute(key.FocusCmd{})
	}
}

func (intro *Intro) advance(gtx Context) {
	if intro.step == stepServers && intro.servers.line.text() != "" {
		intro.addServer(gtx.Now)
		return
	}

	if intro.step == stepPassword && !intro.sealed(gtx.Now) {
		return
	}

	if intro.step < intro.last {
		intro.goTo(intro.beside(1), gtx.Now)
		return
	}

	intro.saveServers()
	intro.leave()
}

func (intro *Intro) back(now time.Time) {
	if intro.step == stepHome {
		intro.leave()
		return
	}

	intro.goTo(intro.beside(-1), now)
}

func (intro *Intro) leave() {
	if !intro.Leaving() {
		intro.leaveAt = time.Now()
	}
}

func (intro *Intro) finish() bool {
	intro.apply(func(settings *config.Settings) { settings.Onboarded = true })
	return true
}
