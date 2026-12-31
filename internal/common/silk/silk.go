package silk

import (
	"image"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"github.com/windgatesh/windgate/internal/common/kit"
)

const (
	frameEvery   = 33 * time.Millisecond
	stillSeconds = 20

	travelSeconds = 5
)

type Look struct {
	Dye
	Former   Dye
	Swept    float32
	Open     float32
	Low      float32
	Travel   float32
	Strength float32
	Glass    float32
}

type Silk struct {
	drawn time.Time
	image paint.ImageOp
	last  Look
	size  image.Point
}

func (silk *Silk) Layout(gtx layout.Context, look Look, elapsed time.Duration) {
	size := gtx.Constraints.Max

	if size.X <= 0 || size.Y <= 0 || look.Strength <= 0 {
		return
	}

	moving := !kit.Still()
	seconds := float64(stillSeconds)

	if moving {
		seconds += elapsed.Seconds() + float64(look.Travel)*travelSeconds
	}

	if due := moving && gtx.Now.Sub(silk.drawn) >= frameEvery; silk.drawn.IsZero() || size != silk.size || due {
		silk.drawn = gtx.Now
	}

	if look != silk.last || silk.drawn.Equal(gtx.Now) {
		silk.image = paint.NewImageOp(render(look, float64(size.X)/float64(size.Y), seconds))
		silk.last, silk.size = look, size
	}

	if moving {
		gtx.Execute(op.InvalidateCmd{At: silk.drawn.Add(frameEvery)})
	}

	silk.paint(gtx, size)
}

func (silk *Silk) Rest(gtx layout.Context, look Look, seconds float64) {
	size := gtx.Constraints.Max

	if size.X <= 0 || size.Y <= 0 {
		return
	}

	if silk.drawn.IsZero() || look != silk.last || size != silk.size {
		silk.image = paint.NewImageOp(render(look, float64(size.X)/float64(size.Y), stillSeconds+seconds))
		silk.last, silk.size, silk.drawn = look, size, gtx.Now
	}

	silk.paint(gtx, size)
}

func (silk *Silk) paint(gtx layout.Context, size image.Point) {
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	scaled := op.Affine(f32.AffineId().Scale(f32.Point{}, f32.Pt(float32(size.X)/fieldWidth, float32(size.Y)/fieldHeight))).Push(gtx.Ops)
	silk.image.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	scaled.Pop()
	paintGrain(gtx.Ops, size)
}
