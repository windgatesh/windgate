package desktop

import (
	"image"
	"image/color"
	"math"
	"time"

	"gioui.org/f32"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"github.com/windgatesh/windgate/internal/common/block"
	"github.com/windgatesh/windgate/internal/common/kit"
)

const (
	dissolveTime = 680 * time.Millisecond
	dimShare     = 0.5
	contentFrom  = 0.45
	contentTo    = 0.85
	contentGone  = 0.14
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

	window, tint color.NRGBA
	spot, card   block.Shape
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
	dissolve.frozen.Add(gtx.Ops)
	kit.Rect(gtx, image.Rectangle{Max: gtx.Constraints.Max}, kit.Fade(dissolve.window, kit.EaseOut(portion(progress, 0, dimShare))))
	fadeScene(gtx, scene, portion(progress, contentTo, 1))
	shape := dissolve.spot.Toward(dissolve.card, block.Glide(progress))
	shape.Draw(gtx, dissolve.tint)
	dissolve.inside(gtx, shape, scene, portion(progress, contentFrom, contentTo))
}

func (dissolve *dissolve) unlock(gtx Context, scene op.CallOp, progress float32) {
	scene.Add(gtx.Ops)
	kit.Rect(gtx, image.Rectangle{Max: gtx.Constraints.Max}, kit.Fade(dissolve.window, 1-kit.EaseOut(portion(progress, contentGone/2, 1))))
	shape := dissolve.card.Toward(dissolve.spot, block.Glide(progress))
	shape.Draw(gtx, kit.Fade(dissolve.tint, 1-portion(progress, fadeFrom, 1)))
	dissolve.inside(gtx, shape, dissolve.frozen, 1-portion(progress, 0, contentGone))
}

func (dissolve *dissolve) inside(gtx Context, shape block.Shape, scene op.CallOp, opacity float32) {
	defer clip.UniformRRect(shape.Area(), shape.Corner()).Push(gtx.Ops).Pop()
	defer clip.UniformRRect(dissolve.card.Area(), dissolve.card.Corner()).Push(gtx.Ops).Pop()
	fadeScene(gtx, scene, opacity)
}

func fadeScene(gtx Context, scene op.CallOp, opacity float32) {
	if opacity <= 0 {
		return
	}

	defer paint.PushOpacity(gtx.Ops, opacity).Pop()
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

	return min(max(float32(now.Sub(dissolve.since))/float32(dissolveTime), 0), 1)
}

func (dissolve *dissolve) stop() {
	if !dissolve.running {
		return
	}

	dissolve.running, dissolve.frozen = false, op.CallOp{}
	dissolve.buffers[1-dissolve.live].Reset()
}
