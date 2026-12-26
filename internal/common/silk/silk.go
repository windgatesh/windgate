package silk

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
	frameEvery   = 33 * time.Millisecond
	stillSeconds = 6
	opaque       = 255
)

type Look struct {
	Base     color.NRGBA
	Light    color.NRGBA
	Strength float32
	Shift    float32
	Calm     float32
}

type Silk struct {
	drawn time.Time
	image paint.ImageOp
	last  Look
	ready bool
}

func (silk *Silk) Layout(gtx layout.Context, look Look, elapsed time.Duration) {
	size := gtx.Constraints.Max

	if size.X <= 0 || size.Y <= 0 || look.Strength <= 0 {
		return
	}

	moving := !kit.Still()
	seconds := float64(stillSeconds)

	if moving {
		seconds += elapsed.Seconds()
	}

	if !silk.ready || look != silk.last || moving && gtx.Now.Sub(silk.drawn) >= frameEvery {
		silk.image = paint.NewImageOp(render(look, float64(size.X)/float64(size.Y), seconds))
		silk.last, silk.drawn, silk.ready = look, gtx.Now, true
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
}

func render(look Look, aspect, seconds float64) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, fieldWidth, fieldHeight))
	relief := spare.Get().(*relief)
	defer spare.Put(relief)
	relief.shape(aspect, seconds, float64(look.Shift))
	eachRow(fieldHeight, func(row int) { look.paintRow(img, relief, row) })
	return img
}

func (look Look) paintRow(img *image.RGBA, relief *relief, row int) {
	for column := range fieldWidth {
		glow := float64(look.Strength) * relief.glow(row, column, float64(look.Calm))
		mix := func(base, light uint8) uint8 {
			return uint8(math.Round(float64(base) + (float64(light)-float64(base))*glow))
		}
		img.SetRGBA(column, row, color.RGBA{R: mix(look.Base.R, look.Light.R), G: mix(look.Base.G, look.Light.G), B: mix(look.Base.B, look.Light.B), A: opaque})
	}
}
