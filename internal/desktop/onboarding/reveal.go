package onboarding

import (
	"image"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/windgatesh/windgate/internal/common/block"
	"github.com/windgatesh/windgate/internal/common/kit"
)

const (
	veilBands = 12
	veilSoft  = unit.Dp(22)
	titleTime = 950 * time.Millisecond
	titleFade = 0.5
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

func (intro *Intro) title(content layout.Widget) layout.Widget {
	return func(gtx Context) Dimensions {
		if _, leaving := intro.shownStep(gtx.Now); leaving || kit.Still() {
			return intro.rise(0, content)(gtx)
		}

		shown := glided(gtx, gtx.Now.Sub(intro.stepAt)-stepExit, titleTime)

		if shown >= 1 {
			return content(gtx)
		}

		macro := op.Record(gtx.Ops)
		dims := content(gtx)
		words := macro.Stop()
		soft := gtx.Dp(veilSoft)
		down := intro.heading() * float32(dims.Size.Y) * (1 - shown)
		area := image.Rect(-soft, -4*soft, dims.Size.X+soft, dims.Size.Y+soft)

		if down < 0 {
			area = image.Rect(-soft, -soft, dims.Size.X+soft, dims.Size.Y+4*soft)
		}

		unveil(gtx, area, down > 0, func() {
			slide(gtx, shown/titleFade, down, func(gtx Context) Dimensions {
				words.Add(gtx.Ops)
				return dims
			})
		})

		return dims
	}
}
