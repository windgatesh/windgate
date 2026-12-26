package silk

import (
	"image"
	"image/color"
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
	followRate   = 0.1
)

type Look struct {
	Base     color.NRGBA
	Open     float32
	Gone     float32
	Strength float32
	Sparks   float32
	Pointer  f32.Point
}

type Silk struct {
	drawn time.Time
	field *field
	image paint.ImageOp
	last  Look
	size  image.Point
	at    f32.Point
}

func (silk *Silk) Layout(gtx layout.Context, look Look, elapsed time.Duration, pointer f32.Point) {
	size := gtx.Constraints.Max

	if size.X <= 0 || size.Y <= 0 || look.Strength <= 0 || look.Gone >= 1 {
		return
	}

	moving := !kit.Still()
	seconds := float64(stillSeconds)

	if moving {
		seconds += elapsed.Seconds()
	}

	if due := moving && gtx.Now.Sub(silk.drawn) >= frameEvery; silk.field == nil || size != silk.size || due {
		silk.follow(pointer, size)
		silk.drawn = gtx.Now
	}

	look.Pointer = silk.at

	if look != silk.last || silk.drawn.Equal(gtx.Now) {
		silk.field = render(look, float64(size.X)/float64(size.Y), seconds)
		silk.image = paint.NewImageOp(silk.field.image)
		silk.last, silk.size = look, size
	}

	if moving {
		gtx.Execute(op.InvalidateCmd{At: silk.drawn.Add(frameEvery)})
	}

	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	scaled := op.Affine(f32.AffineId().Scale(f32.Point{}, f32.Pt(float32(size.X)/fieldWidth, float32(size.Y)/fieldHeight))).Push(gtx.Ops)
	silk.image.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	scaled.Pop()
	paintGrain(gtx.Ops, size)
	silk.sparkle(gtx, look, seconds)
}

func (silk *Silk) follow(pointer f32.Point, size image.Point) {
	if pointer == (f32.Point{}) || kit.Still() {
		return
	}

	toward := f32.Pt(pointer.X/float32(size.X)*2-1, pointer.Y/float32(size.Y)*2-1)
	silk.at = silk.at.Add(toward.Sub(silk.at).Mul(followRate))
}
