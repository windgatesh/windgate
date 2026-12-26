package onboarding

import (
	"image"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/windgatesh/windgate/internal/common/block"
	"github.com/windgatesh/windgate/internal/common/kit"
)

const (
	veilBands   = 12
	veilSoft    = unit.Dp(22)
	titleTime   = 950 * time.Millisecond
	titleFade   = 0.5
	wordStagger = 80 * time.Millisecond
)

func (intro *Intro) heading() float32 {
	if intro.step < intro.former {
		return -1
	}

	return 1
}

func glided(gtx Context, elapsed, whole time.Duration) float32 {
	shown := block.Glide(float32(clamp01(elapsed.Seconds() / whole.Seconds())))

	if shown < 1 {
		gtx.Execute(op.InvalidateCmd{})
	}

	return shown
}

func slide(gtx Context, opacity, down float32, content layout.Widget) Dimensions {
	defer paint.PushOpacity(gtx.Ops, min(max(opacity, 0), 1)).Pop()
	defer op.Affine(f32.AffineId().Offset(f32.Pt(0, down))).Push(gtx.Ops).Pop()
	return content(gtx)
}

func slideAcross(gtx Context, opacity, right float32, content layout.Widget) Dimensions {
	defer paint.PushOpacity(gtx.Ops, min(max(opacity, 0), 1)).Pop()
	defer op.Affine(f32.AffineId().Offset(f32.Pt(right, 0))).Push(gtx.Ops).Pop()
	return content(gtx)
}

func unveil(gtx Context, area image.Rectangle, below bool, draw func()) {
	soft := gtx.Dp(veilSoft)
	part := func(from, to int, opacity float32) {
		band := image.Rect(area.Min.X, area.Min.Y+from, area.Max.X, area.Min.Y+to)

		if below {
			band = image.Rect(area.Min.X, area.Max.Y-to, area.Max.X, area.Max.Y-from)
		}

		defer clip.Rect(band).Push(gtx.Ops).Pop()
		defer paint.PushOpacity(gtx.Ops, opacity).Pop()
		draw()
	}

	for band := range veilBands {
		part(band*soft/veilBands, (band+1)*soft/veilBands, (float32(band)+0.5)/veilBands)
	}

	part(soft, area.Dy(), 1)
}

func (intro *Intro) title(value string) layout.Widget {
	label := func(gtx Context, value string) Dimensions {
		return intro.app.Kit().Label(gtx, kit.TextStyle{Size: titleSize, Weight: font.SemiBold}, value)
	}
	whole := func(gtx Context) Dimensions { return label(gtx, value) }
	words := strings.Fields(value)

	return func(gtx Context) Dimensions {
		elapsed := gtx.Now.Sub(intro.stepAt) - stepExit

		if _, leaving := intro.shownStep(gtx.Now); leaving || kit.Still() || elapsed >= titleTime+time.Duration(len(words))*wordStagger {
			return intro.rise(0, whole)(gtx)
		}

		dims := measure(gtx, whole)
		gtx.Constraints = unbounded

		if measure(gtx, whole).Size.X > dims.Size.X {
			return intro.rise(0, whole)(gtx)
		}

		for index, word := range words {
			before := measure(gtx, func(gtx Context) Dimensions { return label(gtx, strings.Join(words[:index+1], " ")) }).Size.X
			width := measure(gtx, func(gtx Context) Dimensions { return label(gtx, word) }).Size.X
			intro.unveilWord(gtx, image.Rect(before-width, 0, before, dims.Size.Y), elapsed-time.Duration(index)*wordStagger, func(gtx Context) Dimensions { return label(gtx, word) })
		}

		return dims
	}
}

func measure(gtx Context, content layout.Widget) Dimensions {
	macro := op.Record(gtx.Ops)
	dims := content(gtx)
	macro.Stop()
	return dims
}

func (intro *Intro) unveilWord(gtx Context, area image.Rectangle, elapsed time.Duration, word layout.Widget) {
	shown := glided(gtx, elapsed, titleTime)
	defer op.Offset(area.Min).Push(gtx.Ops).Pop()

	if shown >= 1 {
		word(gtx)
		return
	}

	soft := gtx.Dp(veilSoft)
	down := intro.heading() * float32(area.Dy()) * (1 - shown)
	room := image.Rect(-soft, -4*soft, area.Dx()+soft, area.Dy()+soft)

	if down < 0 {
		room = image.Rect(-soft, -soft, area.Dx()+soft, area.Dy()+4*soft)
	}

	unveil(gtx, room, down > 0, func() { slide(gtx, shown/titleFade, down, word) })
}
