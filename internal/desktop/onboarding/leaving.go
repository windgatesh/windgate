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
)

const (
	leaveGone   = 260 * time.Millisecond
	leaveFly    = 820 * time.Millisecond
	leaveHold   = 190 * time.Millisecond
	leaveGrow   = 940 * time.Millisecond
	growAt      = leaveFly + leaveHold
	leaveTime   = growAt + leaveGrow
	leaveClear  = 480 * time.Millisecond
	leaveWord   = 170 * time.Millisecond
	leaveCome   = 380 * time.Millisecond
	leaveShow   = 300 * time.Millisecond
	leaveSettle = 460 * time.Millisecond
	leaveSmall  = 0.41
	leaveGather = 0.02
	leaveCorner = 18
	leaveRim    = 0.2
)

func (intro *Intro) SettleAt() time.Time {
	return intro.leaveAt.Add(leaveSettle)
}

func (intro *Intro) Behind(scene op.CallOp) {
	intro.behind = scene
}

func swell(elapsed, whole time.Duration) float32 {
	left := 1 - share(elapsed, whole)
	return 1 - left*left
}

func (intro *Intro) grown(now time.Time) float32 {
	if !intro.Leaving() {
		return 0
	}

	return swell(now.Sub(intro.leaveAt)-growAt, leaveGrow)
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

	gtx.Execute(op.InvalidateCmd{})

	if elapsed >= leaveTime {
		intro.behind.Add(gtx.Ops)
		intro.shutInput(gtx)
		return false
	}

	intro.leaveContents(gtx.Disabled(), 1-share(elapsed, leaveGone))
	intro.leaveWindow(gtx, elapsed)
	intro.shutInput(gtx)
	return false
}

func (intro *Intro) shutInput(gtx Context) {
	intro.stage.begin()
	intro.readStage(gtx)
}

func (intro *Intro) leaveContents(gtx Context, shown float32) {
	if shown <= 0 {
		return
	}

	intro.content(gtx, intro.step, phase{shown: shown}, false)
	intro.drawCorner(gtx, shown)
	fadeIn(gtx, shown, func() {
		intro.drawAside(gtx)
		intro.app.TitleBar(gtx)
	})
}

func (intro *Intro) leaveWindow(gtx Context, elapsed time.Duration) {
	size := gtx.Constraints.Max
	whole := layout.FPt(size)
	flown := swell(elapsed, leaveFly)
	small := leaveSmall * (1 - leaveGather*share(elapsed-leaveFly, leaveHold))
	corner := leaveCorner * gtx.Metric.PxPerDp
	frame := intro.forward.shape.Toward(block.Around(whole.Div(2), whole.X*small, whole.Y*small, corner), flown)
	grown := intro.grown(gtx.Now)
	frame = frame.Toward(block.Of(image.Rectangle{Max: size}, 0), grown)
	tones := intro.tones(gtx.Now)

	paintShape(gtx, frame, kit.Lerp(intro.forward.fill, tones.dye.Base, flown))
	intro.leaveScene(gtx, frame, share(elapsed-leaveCome, leaveShow))
	kit.Border(gtx, frame.Area(), frame.Corner(), gtx.Metric.PxPerDp, kit.Fade(tones.text, leaveRim*flown*(1-grown)))

	if word := 1 - share(elapsed, leaveWord); word > 0 {
		intro.forwardContent(gtx, frame, kit.B2F(intro.step != stepHome), 1, 0, kit.Fade(intro.forward.inside, word))
	}
}

func (intro *Intro) leaveScene(gtx Context, frame block.Shape, shown float32) {
	size := layout.FPt(gtx.Constraints.Max)
	scale := max(frame.Width/max(size.X, 1), frame.Height/max(size.Y, 1))
	defer clip.UniformRRect(frame.Area(), frame.Corner()).Push(gtx.Ops).Pop()
	defer op.Affine(f32.AffineId().Scale(f32.Point{}, f32.Pt(scale, scale)).Offset(f32.Pt(frame.X, frame.Y))).Push(gtx.Ops).Pop()
	fadeIn(gtx, shown, func() { intro.behind.Add(gtx.Ops) })
}
