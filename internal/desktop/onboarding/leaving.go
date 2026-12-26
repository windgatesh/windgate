package onboarding

import (
	"image"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"github.com/windgatesh/windgate/internal/common/block"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/common/theme"
)

const (
	leaveHold   = 150 * time.Millisecond
	leaveGrow   = 980 * time.Millisecond
	leaveTime   = leaveHold + leaveGrow
	leaveClear  = 480 * time.Millisecond
	leaveSwap   = 150 * time.Millisecond
	leaveCome   = leaveHold + 90*time.Millisecond
	leaveSettle = leaveHold + 280*time.Millisecond
	leaveGather = 0.04
	leaveRim    = 0.14
	leaveSmall  = 0.5
)

func (intro *Intro) SettleAt() time.Time {
	return intro.leaveAt.Add(leaveSettle)
}

func (intro *Intro) Behind(scene op.CallOp) {
	intro.behind = scene
}

func (intro *Intro) grown(now time.Time) float32 {
	if !intro.Leaving() {
		return 0
	}

	return block.Glide(float32(clamp01((now.Sub(intro.leaveAt) - leaveHold).Seconds() / leaveGrow.Seconds())))
}

func (intro *Intro) cover(now time.Time) float32 {
	if !intro.Leaving() {
		return 1
	}

	return 1 - kit.EaseOut(share(now.Sub(intro.leaveAt)-leaveTime, leaveClear))
}

func (intro *Intro) farewell(gtx Context) bool {
	elapsed := gtx.Now.Sub(intro.leaveAt)

	if elapsed >= leaveTime+leaveClear || kit.Still() {
		intro.behind.Add(gtx.Ops)
		intro.shutInput(gtx)
		return intro.finish()
	}

	if elapsed >= leaveTime {
		intro.behind.Add(gtx.Ops)
		intro.shutInput(gtx)
		gtx.Execute(op.InvalidateCmd{})
		return false
	}

	intro.leaveColumn(gtx, elapsed)
	intro.leaveWindow(gtx, elapsed)
	intro.shutInput(gtx)
	gtx.Execute(op.InvalidateCmd{})
	return false
}

func (intro *Intro) leaveColumn(gtx Context, elapsed time.Duration) {
	shown := 1 - share(elapsed, stepExit)

	if shown <= 0 {
		return
	}

	kit.Rise(gtx, shown, image.Pt(0, -gtx.Dp(riseReach)/2), func(gtx Context) Dimensions {
		if intro.step == stepHome {
			intro.home(gtx, gtx.Constraints.Max)
			return Dimensions{Size: gtx.Constraints.Max}
		}

		intro.content(gtx.Disabled(), intro.step)
		return Dimensions{Size: gtx.Constraints.Max}
	})
	fadeIn(gtx, shown, func() { intro.app.TitleBar(gtx.Disabled()) })
}

func (intro *Intro) leaveWindow(gtx Context, elapsed time.Duration) {
	size := gtx.Constraints.Max
	stage := intro.stageOf(gtx, size)
	from, shown := intro.frameShape(gtx, stage, 1), float32(1)
	replica, scene := 1-share(elapsed-leaveHold, leaveSwap), share(elapsed-leaveCome, leaveSwap)

	if intro.step == stepHome {
		from = block.Around(layout.FPt(size).Div(2), float32(size.X)*leaveSmall, float32(size.Y)*leaveSmall, from.Radius)
		shown, replica, scene = share(elapsed-leaveHold/2, leaveHold), 0, 1
	}

	if intro.step == stepDone {
		intro.leaveKeys(gtx, stage)
	}

	gathered := 1 - leaveGather*share(elapsed, leaveHold)
	from = block.Around(from.Center(), from.Width*gathered, from.Height*gathered, from.Radius)
	grown := intro.grown(gtx.Now)
	frame := from.Toward(block.Of(image.Rectangle{Max: size}, 0), grown)

	fadeIn(gtx, shown, func() {
		intro.leaveScene(gtx, frame, scene)
		intro.drawReplica(gtx, frame, intro.step, replica)
		intro.leaveCaret(gtx, stage, replica)
		kit.Border(gtx, frame.Area(), frame.Corner(), gtx.Metric.PxPerDp, kit.Fade(intro.normal.Text, leaveRim*(1-grown)))
	})
}

func (intro *Intro) leaveScene(gtx Context, frame block.Shape, shown float32) {
	size := layout.FPt(gtx.Constraints.Max)
	area := frame.Area()
	scale := max(frame.Width/max(size.X, 1), frame.Height/max(size.Y, 1))
	defer clip.UniformRRect(area, frame.Corner()).Push(gtx.Ops).Pop()
	kit.Rect(gtx, area, theme.Solid(intro.normal.Window))
	defer op.Affine(f32.AffineId().Scale(f32.Point{}, f32.Pt(scale, scale)).Offset(f32.Pt(frame.X, frame.Y))).Push(gtx.Ops).Pop()
	fadeIn(gtx, shown, func() { intro.behind.Add(gtx.Ops) })
}

func (intro *Intro) leaveKeys(gtx Context, stage stage) {
	for index, shape := range intro.keycaps(gtx, stage) {
		intro.blocks[index].Set(shape)
		intro.drawKey(gtx, stage, index, shape)
	}

	intro.keyNames(gtx, stage, 1)
}

func (intro *Intro) leaveCaret(gtx Context, stage stage, shown float32) {
	if !insideReplica(intro.step) || shown <= 0 {
		return
	}

	defer clip.Rect(intro.replica.frame.Area()).Push(gtx.Ops).Pop()
	intro.shapes(gtx, stage)[0].Draw(gtx, kit.Fade(intro.blockTint(1), shown))
}
