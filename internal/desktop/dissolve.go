package desktop

import (
	"image"
	"image/color"
	"math"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"github.com/windgatesh/windgate/internal/common/kit"
)

const (
	spreadTime = 680 * time.Millisecond
	lockTime   = 420 * time.Millisecond
	lockDepth  = 0.04
	goneShare  = 0.4
	comeShare  = 0.3
)

type dissolve struct {
	buffers [2]op.Ops
	live    int
	last    op.CallOp
	frozen  op.CallOp
	since   time.Time
	drawn   bool
	locked  bool
	running bool
	instant bool
	kicked  bool
	turned  bool
	origin  f32.Point
	window  color.NRGBA
}

func (dissolve *dissolve) kick(origin f32.Point) {
	dissolve.kicked, dissolve.origin = true, origin
}

func (dissolve *dissolve) begin() *op.Ops {
	if !dissolve.running {
		dissolve.live = 1 - dissolve.live
	}

	return &dissolve.buffers[dissolve.live]
}

func (dissolve *dissolve) finish(gtx Context, scene op.CallOp, locked bool) {
	dissolve.track(gtx.Now, locked)
	dissolve.last = scene
	progress := dissolve.progress(gtx.Now)

	if progress >= 1 {
		dissolve.stop()
		scene.Add(gtx.Ops)
		return
	}

	switch {
	case !dissolve.turned:
		dissolve.spread(gtx, scene, progress)
	case dissolve.locked:
		dissolve.lock(gtx, scene, progress)
	default:
		dissolve.unlock(gtx, scene, progress)
	}

	gtx.Execute(op.InvalidateCmd{})
}

func (dissolve *dissolve) spread(gtx Context, scene op.CallOp, progress float32) {
	size := gtx.Constraints.Max
	reachX := max(dissolve.origin.X, float32(size.X)-dissolve.origin.X)
	reachY := max(dissolve.origin.Y, float32(size.Y)-dissolve.origin.Y)
	radius := int(math.Ceil(math.Hypot(float64(reachX), float64(reachY)) * float64(progress*progress*(3-2*progress))))
	center := dissolve.origin.Round()
	dissolve.frozen.Add(gtx.Ops)
	defer clip.Ellipse(image.Rectangle{Min: center, Max: center}.Inset(-radius)).Push(gtx.Ops).Pop()
	scene.Add(gtx.Ops)
}

func (dissolve *dissolve) lock(gtx Context, scene op.CallOp, progress float32) {
	kit.Rect(gtx, image.Rectangle{Max: gtx.Constraints.Max}, dissolve.window)
	fadeScene(gtx, 1-portion(progress, 0, goneShare), func() { sunk(gtx, dissolve.frozen, kit.EaseOut(progress)) })
	fadeScene(gtx, portion(progress, comeShare, 1), func() { scene.Add(gtx.Ops) })
}

func (dissolve *dissolve) unlock(gtx Context, scene op.CallOp, progress float32) {
	kit.Rect(gtx, image.Rectangle{Max: gtx.Constraints.Max}, dissolve.window)
	fadeScene(gtx, kit.EaseOut(portion(progress, comeShare, 1)), func() { sunk(gtx, scene, 1-kit.EaseOut(progress)) })

	if gone := portion(progress, 0, goneShare); gone < 1 {
		fadeScene(gtx, 1-gone, func() { dissolve.frozen.Add(gtx.Ops) })
	}
}

func fadeScene(gtx Context, opacity float32, draw func()) {
	defer paint.PushOpacity(gtx.Ops, opacity).Pop()
	draw()
}

func sunk(gtx Context, scene op.CallOp, depth float32) {
	scale := 1 - lockDepth*depth
	center := layout.FPt(gtx.Constraints.Max).Div(2)
	defer op.Affine(f32.AffineId().Scale(center, f32.Pt(scale, scale))).Push(gtx.Ops).Pop()
	scene.Add(gtx.Ops)
}

func (dissolve *dissolve) track(now time.Time, locked bool) {
	turned := dissolve.drawn && locked != dissolve.locked
	changed := turned || (dissolve.drawn && dissolve.kicked)
	dissolve.drawn, dissolve.locked, dissolve.kicked = true, locked, false

	if !changed {
		return
	}

	animate := !dissolve.running && !dissolve.instant && !kit.Still()
	dissolve.stop()
	dissolve.instant, dissolve.turned = false, turned

	if animate {
		dissolve.running, dissolve.since, dissolve.frozen = true, now, dissolve.last
	}
}

func (dissolve *dissolve) progress(now time.Time) float32 {
	if !dissolve.running {
		return 1
	}

	return min(max(float32(now.Sub(dissolve.since))/float32(dissolve.span()), 0), 1)
}

func (dissolve *dissolve) span() time.Duration {
	if dissolve.turned {
		return lockTime
	}

	return spreadTime
}

func (dissolve *dissolve) stop() {
	if !dissolve.running {
		return
	}

	dissolve.running, dissolve.frozen = false, op.CallOp{}
	dissolve.buffers[1-dissolve.live].Reset()
}
