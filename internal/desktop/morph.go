package desktop

import (
	"image"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/windgatesh/windgate/internal/common/block"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/common/theme"
	"github.com/windgatesh/windgate/internal/desktop/onboarding"
)

const (
	launchHold   = 260 * time.Millisecond
	launchTime   = 640 * time.Millisecond
	launchAppear = 120 * time.Millisecond
	fadeFrom     = 0.8
	flightFade   = 0.5

	spotWidth   = unit.Dp(10)
	spotHeight  = unit.Dp(20)
	spotRadius  = unit.Dp(3)
	launchScale = 0.6
)

func portion(progress, from, to float32) float32 {
	return min(max((progress-from)/(to-from), 0), 1)
}

func (app *App) landing(gtx Context) block.Shape {
	if app.vault.Locked() {
		return app.lockLogo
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
	done    bool
}

func (app *App) enter(gtx Context) {
	entrance := &app.entrance

	if _, welcome := app.modal.(*onboarding.Intro); welcome {
		entrance.welcome = true
		return
	}

	if entrance.welcome {
		*entrance = afterWelcome()

		if kit.Still() {
			app.welcome.Rest(gtx.Now)
		}
	}

	app.welcome.Await(!entrance.done && !kit.Still())

	if entrance.done || kit.Still() {
		entrance.done = true
		return
	}

	size := gtx.Constraints.Max
	elapsed := entrance.clock.Tick(gtx.Now)
	shown := kit.EaseOut(portion(float32(elapsed), 0, float32(launchAppear)))
	from := block.Cursor(size, gtx.Metric.PxPerDp*(launchScale+(1-launchScale)*shown))
	progress := portion(float32(elapsed), float32(launchHold), float32(launchHold+launchTime))

	if progress >= 1 {
		entrance.done = true
		app.welcome.Await(false)
	}

	kit.Rect(gtx, image.Rectangle{Max: size}, kit.Fade(theme.Solid(app.th().Window), 1-kit.EaseOut(portion(progress, 0, flightFade))))

	shape := from.Toward(app.landing(gtx), block.Glide(progress))
	shape.Draw(gtx, kit.Fade(theme.Solid(app.th().Text), shown*(1-app.vanished(progress))))
	gtx.Execute(op.InvalidateCmd{})
}

func afterWelcome() entrance {
	return entrance{done: true}
}

func (app *App) vanished(progress float32) float32 {
	if app.vault.Locked() || (app.ws.current() == nil && !app.showingSettings()) {
		return 0
	}

	return portion(progress, fadeFrom, 1)
}
