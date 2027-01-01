package desktop

import (
	"image"
	"image/color"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"

	"github.com/windgatesh/windgate/internal/common/kit"
)

const (
	lockTime  = 420 * time.Millisecond
	lockDepth = 0.04
	goneShare = 0.4
	comeShare = 0.3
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
	window  color.NRGBA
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

	gtx.Execute(op.InvalidateCmd{})

	if dissolve.locked {
		dissolve.lock(gtx, scene, progress)
		return
	}

	dissolve.unlock(gtx, scene, progress)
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
	dissolve.drawn, dissolve.locked = true, locked

	if !turned {
		return
	}

	animate := !dissolve.running && !dissolve.instant && !kit.Still()
	dissolve.stop()
	dissolve.instant = false

	if animate {
		dissolve.running, dissolve.since, dissolve.frozen = true, now, dissolve.last
	}
}

func (dissolve *dissolve) progress(now time.Time) float32 {
	if !dissolve.running {
		return 1
	}

	return min(max(float32(now.Sub(dissolve.since))/float32(lockTime), 0), 1)
}

func (dissolve *dissolve) stop() {
	if !dissolve.running {
		return
	}

	dissolve.running, dissolve.frozen = false, op.CallOp{}
	dissolve.buffers[1-dissolve.live].Reset()
}
