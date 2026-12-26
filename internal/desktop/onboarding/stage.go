package onboarding

import (
	"image"
	"image/color"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/windgatesh/windgate/internal/common/block"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/common/theme"
)

const (
	stepExit    = 170 * time.Millisecond
	riseTime    = 620 * time.Millisecond
	riseStagger = 55 * time.Millisecond
	riseReach   = unit.Dp(20)
	sceneIn     = 260 * time.Millisecond
	sceneFade   = 360 * time.Millisecond
	leaveTime   = 720 * time.Millisecond
	leaveFade   = 0.4

	columnWidth  = unit.Dp(440)
	columnShare  = 0.4
	columnRight  = 0.06
	sceneLeft    = 0.05
	sceneRight   = 0.5
	sideMargin   = unit.Dp(40)
	topMargin    = unit.Dp(48)
	bottomMargin = unit.Dp(28)
	wideWindow   = unit.Dp(1000)
	narrowShare  = 0.3
	sceneHeight  = 420
)

func ease(progress float64) float64 {
	return progress * progress * (3 - 2*progress)
}

func clamp01(progress float64) float64 {
	return min(max(progress, 0), 1)
}

func paper(th *theme.Theme) color.NRGBA {
	return theme.Solid(th.Text)
}

func (intro *Intro) places(gtx Context, size image.Point) (scene, column image.Rectangle) {
	top, bottom := gtx.Dp(topMargin), size.Y-gtx.Dp(bottomMargin)

	if size.X >= gtx.Dp(wideWindow) {
		width := min(gtx.Dp(columnWidth), int(float32(size.X)*columnShare))
		right := size.X - int(float32(size.X)*columnRight)
		scene = image.Rect(int(float32(size.X)*sceneLeft), top, int(float32(size.X)*sceneRight), bottom)
		return scene, image.Rect(right-width, top, right, bottom)
	}

	margin := gtx.Dp(sideMargin)
	split := top + int(float32(bottom-top)*narrowShare)
	width := min(gtx.Dp(columnWidth)+margin, size.X-2*margin)
	left := (size.X - width) / 2
	return image.Rect(left, top, left+width, split), image.Rect(left, split+gtx.Dp(16), left+width, bottom)
}

func (intro *Intro) goTo(step int, now time.Time) {
	if step == intro.step {
		return
	}

	intro.former = intro.step
	intro.step, intro.stepAt, intro.passErr = step, now, ""
	intro.body.Position = layout.Position{}
}

func (intro *Intro) shownStep(now time.Time) (step int, leaving bool) {
	if intro.former != noStep && now.Sub(intro.stepAt) < stepExit && !kit.Still() {
		return intro.former, true
	}

	return intro.step, false
}

func (intro *Intro) rise(order int, content layout.Widget) layout.Widget {
	return func(gtx Context) Dimensions {
		if kit.Still() {
			return content(gtx)
		}

		elapsed := gtx.Now.Sub(intro.stepAt)
		reach := gtx.Dp(riseReach)

		if _, leaving := intro.shownStep(gtx.Now); leaving {
			gtx.Execute(op.InvalidateCmd{})
			gone := kit.EaseIn(float32(clamp01(elapsed.Seconds() / stepExit.Seconds())))
			return kit.Rise(gtx, 1-gone, image.Pt(0, -reach/2), content)
		}

		shown := kit.EaseOut(float32(clamp01((elapsed - stepExit - time.Duration(order)*riseStagger).Seconds() / riseTime.Seconds())))

		if shown < 1 {
			gtx.Execute(op.InvalidateCmd{})
		}

		return kit.Rise(gtx, shown, image.Pt(0, reach), content)
	}
}

func (intro *Intro) gone(now time.Time) float32 {
	if intro.leaveAt.IsZero() {
		return 0
	}

	return kit.EaseOut(float32(clamp01((now.Sub(intro.leaveAt).Seconds()/leaveTime.Seconds() - leaveFade) / (1 - leaveFade))))
}

func (intro *Intro) farewell(gtx Context) bool {
	size := gtx.Constraints.Max
	intro.shutInput(gtx)
	elapsed := gtx.Now.Sub(intro.leaveAt)

	if elapsed >= leaveTime || kit.Still() {
		return intro.finish()
	}

	progress := float32(elapsed.Seconds() / leaveTime.Seconds())
	stage := intro.stageOf(gtx, size)
	from := intro.frameShape(gtx, stage, 1)
	faded := 1 - kit.EaseOut(float32(clamp01(float64(progress/leaveFade))))
	intro.fadeHome(gtx, intro.step, faded)

	if intro.step != stepHome {
		intro.drawReplica(gtx, from.Toward(block.Of(image.Rectangle{Max: size}, 0), block.Glide(progress)), intro.step, faded)
	}

	for index := range intro.blocks {
		intro.blocks[index].Shape().Draw(gtx, kit.Fade(paper(intro.normal), faded))
	}

	gtx.Execute(op.InvalidateCmd{})
	return false
}
