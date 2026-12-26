package desktop

import (
	"image"
	"time"

	gioapp "gioui.org/app"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/windgatesh/windgate/internal/common/icons"
	"github.com/windgatesh/windgate/internal/common/kit"
)

const (
	fullscreenShortcut = "F11"
	barIntro           = 2500 * time.Millisecond
	barLinger          = 400 * time.Millisecond
	barTitleWidth      = unit.Dp(260)
	barHeight          = unit.Dp(40)
	barReveal          = 2
)

type immersive struct {
	on        bool
	covered   bool
	maximized bool

	until    time.Time
	bar      image.Rectangle
	shown    float32
	slide    kit.Anim
	exit     widget.Clickable
	minimize widget.Clickable
	keys     remoteKeys
}

func fullscreenLabel(on bool) string {
	if on {
		return "Exit full screen"
	}

	return "Full screen"
}

func (app *App) toggleFullscreen() {
	if app.immersive.on {
		app.leaveFullscreen()
		return
	}

	if app.ws.activePane() == nil {
		app.toasts.Info("Nothing to show in full screen", "Open a terminal or connect to a host first.")
		return
	}

	app.hideSettings()
	app.immersive = immersive{on: true, maximized: app.maximized, until: time.Now().Add(barIntro)}
	app.win.Option(gioapp.Fullscreen.Option())
	app.ws.focusActive()
}

func (app *App) leaveFullscreen() {
	if !app.immersive.on {
		return
	}

	app.immersive.on = false
	mode := gioapp.Windowed

	if app.immersive.maximized {
		mode = gioapp.Maximized
	}

	app.win.Option(mode.Option())
	app.ws.focusActive()
}

func (app *App) trackFullscreen(mode gioapp.WindowMode) {
	switch mode {
	case gioapp.Fullscreen:
		app.immersive.covered = true
	case gioapp.Windowed, gioapp.Maximized:
		if app.immersive.covered {
			app.immersive.on, app.immersive.covered = false, false
		}
	}
}

func (app *App) checkFullscreen() {
	if app.immersive.on && (app.ws.activePane() == nil || app.showingSettings()) {
		app.leaveFullscreen()
	}
}

func (chrome *chrome) immersive(app *App, gtx Context) Dimensions {
	size := gtx.Constraints.Max
	app.ws.update(app, gtx)
	chrome.handleTabMenu(app)
	app.markSeenTabs(gtx.Now)
	app.palette.Area = image.Rectangle{Max: size}

	kit.Fill(gtx, app.th().Background)
	app.paintTermImage(gtx, size, 0)
	app.ws.layout(app, gtx)

	if pane := app.ws.activePane(); pane != nil {
		app.fullscreenBar(gtx, pane)
	}

	return Dimensions{Size: size}
}

func (app *App) fullscreenBar(gtx Context, pane *Pane) {
	immersive := &app.immersive

	if immersive.exit.Clicked(gtx) {
		app.leaveFullscreen()
	}

	if immersive.minimize.Clicked(gtx) {
		app.win.Perform(system.ActionMinimize)
	}

	at := app.kit.Pointer().Round()
	reach := immersive.bar
	reach.Max.Y = reach.Min.Y + barReveal

	if immersive.shown > 0 {
		reach = immersive.bar
	}

	if at.In(reach) || immersive.keys.menu.IsOpen() {
		immersive.until = later(immersive.until, gtx.Now.Add(barLinger))
	}

	open := gtx.Now.Before(immersive.until)

	if open {
		gtx.Execute(op.InvalidateCmd{At: immersive.until})
	}

	immersive.shown = immersive.slide.Animate(gtx, kit.B2F(open), kit.Normal)
	dims, call := app.fullscreenBarBody(gtx, pane)
	immersive.bar = image.Rectangle{Max: dims.Size}.Add(image.Pt((gtx.Constraints.Max.X-dims.Size.X)/2, 0))

	if immersive.shown <= 0 {
		return
	}

	defer op.Offset(image.Pt(immersive.bar.Min.X, -int(float32(dims.Size.Y)*(1-immersive.shown)))).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
}

func later(first, second time.Time) time.Time {
	if second.After(first) {
		return second
	}

	return first
}

func (app *App) fullscreenBarBody(gtx Context, pane *Pane) (Dimensions, op.CallOp) {
	immersive := &app.immersive
	ui, th := app.kit, app.th()
	button := func(clk *widget.Clickable, ic *icons.Icon, label, shortcut string) layout.FlexChild {
		return layout.Rigid(func(gtx Context) Dimensions {
			dims := ui.IconButtonSized(gtx, clk, ic, false, titleButton, titleIcon, th.TextMuted)
			app.chrome.buttonTip(app, gtx, clk, dims.Size, label, shortcut, kit.TipBelowEnd)
			return dims
		})
	}

	children := []layout.FlexChild{
		layout.Rigid(func(gtx Context) Dimensions { return pane.icon.Layout(gtx, 16, th.TextMuted) }),
		layout.Rigid(kit.Gap(8)),
		layout.Rigid(func(gtx Context) Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(barTitleWidth))
			return ui.Text(gtx, pane.sess.Title())
		}),
		layout.Rigid(kit.Gap(12)),
	}

	if pane.desk != nil {
		children = append(children, layout.Rigid(func(gtx Context) Dimensions { return immersive.keys.layout(app, gtx, pane) }))
	}

	children = append(children,
		button(&immersive.minimize, icons.Minimize, "Minimize", ""),
		button(&immersive.exit, icons.Windowed, fullscreenLabel(true), fullscreenShortcut),
	)

	outer := op.Record(gtx.Ops)
	body := op.Record(gtx.Ops)
	inner := gtx
	inner.Constraints = layout.Constraints{Min: image.Pt(0, gtx.Dp(barHeight)), Max: image.Pt(gtx.Constraints.Max.X, gtx.Dp(barHeight))}
	dims := layout.Inset{Left: 14, Right: 6}.Layout(inner, func(gtx Context) Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
	})
	content := body.Stop()

	area := clip.Rect{Max: dims.Size}.Push(gtx.Ops)
	event.Op(gtx.Ops, immersive)
	pointer.CursorDefault.Add(gtx.Ops)
	area.Pop()

	for {
		if _, ok := gtx.Event(pointer.Filter{Target: immersive, Kinds: pointer.Press | pointer.Release | pointer.Drag | pointer.Move | pointer.Enter | pointer.Leave}); !ok {
			break
		}
	}

	radius := gtx.Dp(th.RadiusLarge)
	shape := clip.Rect{Max: dims.Size}.Push(gtx.Ops)
	ui.SurfaceRect(gtx, image.Rect(0, -radius, dims.Size.X, dims.Size.Y), radius, th.Popup, true)
	shape.Pop()
	content.Add(gtx.Ops)
	return dims, outer.Stop()
}
