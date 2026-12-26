package deskview

import (
	"image"
	"image/color"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"github.com/windgatesh/windgate/internal/common/theme"
	"github.com/windgatesh/windgate/internal/core/rdpx"
)

const (
	tileSize     = 256
	resizeSettle = 250 * time.Millisecond
	roundingSlop = 1
)

var letterbox = color.NRGBA{A: 0xff}

type Backend interface {
	Desktop() *rdpx.Conn
	ResizeDesktop(size image.Point, scale int)
}

type View struct {
	backend Backend
	conn    *rdpx.Conn
	live    bool

	canvas canvas
	cursor cursorImage

	size    image.Point
	sizedAt time.Time
	sent    image.Point
	place   placement

	wantFocus bool
	focused   bool
	lastInput time.Time
	at        f32.Point
	inside    bool
	buttons   pointer.Buttons
	held      key.Modifiers
	down      map[key.Name]rdpx.Scancode
	wheel     float32
	paste     func(text string)
	pasteBy   time.Time

	OnFocus        func()
	ShareClipboard bool
	Scancode       func(name string) (code byte, ok bool)
}

type placement struct {
	offset image.Point
	scale  float32
	screen image.Point
}

func New(backend Backend) *View {
	return &View{backend: backend, wantFocus: true, down: map[key.Name]rdpx.Scancode{}, place: placement{scale: 1}}
}

func (view *View) Focus() { view.wantFocus = true }

func (view *View) Release() {
	view.releaseKeys()
	view.canvas = canvas{}
	view.cursor = cursorImage{}
}

func (view *View) SetTheme(*theme.Theme) {}

func (view *View) LastInput() time.Time { return view.lastInput }

func (view *View) attach() {
	conn := view.backend.Desktop()
	view.live = conn != nil

	if conn == nil || conn == view.conn {
		return
	}

	view.conn = conn
	view.canvas = canvas{}
	view.cursor = cursorImage{}
	view.held, view.buttons, view.paste = 0, 0, nil
	clear(view.down)
}

func (view *View) Layout(gtx layout.Context) layout.Dimensions {
	size := gtx.Constraints.Max
	view.attach()
	view.fit(gtx, size)
	view.handleEvents(gtx)
	view.expirePaste(gtx.Now)

	if view.wantFocus {
		gtx.Execute(key.FocusCmd{Tag: view})
		view.wantFocus = false
	}

	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	paint.Fill(gtx.Ops, letterbox)
	event.Op(gtx.Ops, view)
	key.InputHintOp{Tag: view, Hint: key.HintAny}.Add(gtx.Ops)

	if view.conn != nil {
		view.place = placeScreen(view.conn.Screen.Size(), size)
		view.canvas.paint(gtx, view.conn.Screen, view.place)
		view.paintPointer(gtx)
	}

	return layout.Dimensions{Size: size}
}

func placeScreen(screen, size image.Point) placement {
	if screen.X <= 0 || screen.Y <= 0 {
		return placement{scale: 1}
	}

	scale := min(float32(size.X)/float32(screen.X), float32(size.Y)/float32(screen.Y))
	spare := size.Sub(screen)

	if spare.X >= 0 && spare.Y >= 0 && (spare.X <= roundingSlop || spare.Y <= roundingSlop) {
		scale = 1
	}

	shown := image.Pt(int(float32(screen.X)*scale), int(float32(screen.Y)*scale))
	return placement{offset: size.Sub(shown).Div(2), scale: scale, screen: screen}
}

func (place placement) toScreen(at f32.Point) image.Point {
	x := int((at.X - float32(place.offset.X)) / place.scale)
	y := int((at.Y - float32(place.offset.Y)) / place.scale)
	return image.Pt(min(max(x, 0), max(place.screen.X-1, 0)), min(max(y, 0), max(place.screen.Y-1, 0)))
}

func (view *View) fit(gtx layout.Context, size image.Point) {
	if size.X <= 0 || size.Y <= 0 || !gtx.Enabled() {
		return
	}

	if size != view.size {
		view.size, view.sizedAt = size, gtx.Now
	}

	if view.sent == size {
		return
	}

	ready := view.sizedAt.Add(resizeSettle)

	if view.sent != (image.Point{}) && gtx.Now.Before(ready) {
		gtx.Execute(op.InvalidateCmd{At: ready})
		return
	}

	view.sent = size
	view.backend.ResizeDesktop(size, int(gtx.Metric.PxPerDp*100))
}
