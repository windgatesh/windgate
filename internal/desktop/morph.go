package desktop

import (
	"image"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/windgatesh/windgate/internal/common/block"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/common/theme"
	"github.com/windgatesh/windgate/internal/desktop/base"
	"github.com/windgatesh/windgate/internal/desktop/onboarding"
)

const (
	launchHold   = 260 * time.Millisecond
	launchTime   = 640 * time.Millisecond
	launchAppear = 120 * time.Millisecond
	flightTime   = 520 * time.Millisecond
	clickReach   = 600 * time.Millisecond
	fadeFrom     = 0.8
	flightFade   = 0.5
	flightShut   = 0.2
	launchCorner = unit.Dp(24)

	spotWidth   = unit.Dp(10)
	spotHeight  = unit.Dp(20)
	spotRadius  = unit.Dp(3)
	seedSize    = unit.Dp(16)
	seedCorner  = unit.Dp(5)
	launchScale = 0.6
)

func portion(progress, from, to float32) float32 {
	return min(max((progress-from)/(to-from), 0), 1)
}

func (app *App) landing(gtx Context) block.Shape {
	if app.vault.Locked() {
		return app.lockCard
	}

	area := app.palette.Area

	if !app.showingSettings() {
		if shape, ok := app.workspaceSpot(gtx); ok {
			return shape.Move(area.Min)
		}
	}

	return block.Around(layout.FPt(area.Min.Add(area.Max)).Div(2), float32(gtx.Dp(spotWidth)), float32(gtx.Dp(spotHeight)), float32(gtx.Dp(spotRadius)))
}

func (app *App) workspaceSpot(gtx Context) (shape block.Shape, ok bool) {
	tab := app.ws.current()

	if tab == nil {
		return app.welcome.LogoBlock()
	}

	pane := tab.active

	if pane == nil {
		return block.Shape{}, false
	}

	shape, ok = pane.cursor(gtx)
	return shape.Move(tab.rects[pane].Min), ok
}

func (pane *Pane) cursor(gtx Context) (shape block.Shape, ok bool) {
	if pane.term == nil {
		return block.Shape{}, false
	}

	area, ok := pane.term.CursorArea()
	return block.Of(area, float32(gtx.Dp(1))), ok
}

type entrance struct {
	clock   block.Clock
	welcome bool
	whole   bool
	done    bool
}

func (app *App) enter(gtx Context) {
	entrance := &app.entrance

	if _, welcome := app.modal.(*onboarding.Intro); welcome {
		entrance.welcome = true
		return
	}

	if entrance.welcome {
		*entrance = entranceFromWelcome()
	}

	app.welcome.Await(!entrance.done && !kit.Still())

	if entrance.done || kit.Still() {
		entrance.done = true
		return
	}

	size := gtx.Constraints.Max
	elapsed := entrance.clock.Tick(gtx.Now)
	from, shown, wait := block.Of(image.Rectangle{Max: size}, float32(gtx.Dp(launchCorner))), float32(1), time.Duration(0)

	if !entrance.whole {
		shown = kit.EaseOut(portion(float32(elapsed), 0, float32(launchAppear)))
		from = block.Cursor(size, gtx.Metric.PxPerDp*(launchScale+(1-launchScale)*shown))
		wait = launchHold
	}

	progress := portion(float32(elapsed), float32(wait), float32(wait+launchTime))

	if progress >= 1 {
		entrance.done = true
		app.welcome.Await(false)
		gtx.Execute(op.InvalidateCmd{})
		return
	}

	if !entrance.whole {
		kit.Rect(gtx, image.Rectangle{Max: size}, kit.Fade(theme.Solid(app.th().Window), 1-kit.EaseOut(portion(progress, 0, flightFade))))
	}

	shape := from.Toward(app.landing(gtx), block.Glide(progress))
	shape.Draw(gtx, kit.Fade(theme.Solid(app.th().Text), shown*(1-app.vanished(progress))))
	gtx.Execute(op.InvalidateCmd{})
}

func entranceFromWelcome() entrance {
	return entrance{whole: true}
}

func (app *App) vanished(progress float32) float32 {
	if app.ws.current() == nil && !app.vault.Locked() && !app.showingSettings() {
		return 0
	}

	return portion(progress, fadeFrom, 1)
}

type flight struct {
	clock    block.Clock
	revealed float32
	origin   block.Shape
	flying   bool
	pending  bool
	closing  bool
}

func (app *App) launchForm(closing bool) {
	if kit.Still() || (closing && app.flight.origin == block.Shape{}) {
		return
	}

	app.flight = flight{origin: app.flight.origin, flying: true, closing: closing, pending: !closing, revealed: kit.B2F(closing)}
}

func (app *App) layoutFlight(gtx Context) {
	flight := &app.flight

	if !flight.flying {
		return
	}

	if flight.pending {
		flight.origin, flight.pending = app.formSeed(gtx), false
	}

	progress := portion(float32(flight.clock.Tick(gtx.Now)), 0, float32(flightTime))

	if progress >= 1 {
		flight.flying = false
		return
	}

	size, th := gtx.Constraints.Max, app.th()
	left := size.X - min(gtx.Dp(app.tools.width[base.Right]), size.X) + gtx.Dp(formSheetGap)
	panel := block.Of(image.Rect(left, gtx.Dp(headerHeight), size.X, size.Y), float32(gtx.Dp(th.RadiusLarge)))
	from, to, moved := flight.origin, panel, block.Glide(progress)
	flight.revealed = portion(progress, flightFade, 1)
	shown := 1 - flight.revealed

	if flight.closing {
		from, to = panel, flight.origin
		flight.revealed, shown = 1-portion(progress, 0, flightShut), 1-portion(progress, fadeFrom, 1)
	}

	shape := from.Toward(to, moved)
	shape.Draw(gtx, kit.Fade(theme.Solid(th.Popup), shown))
	kit.Border(gtx, shape.Area(), shape.Corner(), 1, kit.Fade(th.Divider, shown))
	gtx.Execute(op.InvalidateCmd{})
}

func (app *App) formSeed(gtx Context) block.Shape {
	if gtx.Now.Sub(app.kit.PressedAt()) > clickReach {
		return app.landing(gtx)
	}

	side := float32(gtx.Dp(seedSize))
	pointer := app.kit.Pointer()
	return block.Around(f32.Pt(pointer.X, pointer.Y), side, side, float32(gtx.Dp(seedCorner)))
}
