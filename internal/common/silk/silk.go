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
	brightest    = 0.95
	touchFollow  = 0.22
)

type Look struct {
	Base     color.NRGBA
	Light    color.NRGBA
	Strength float32
	Shift    float32
	Calm     float32
	Screen   Screen
}

type Silk struct {
	drawn time.Time
	image paint.ImageOp
	last  Look
	ready bool

	mask  paint.ImageOp
	key   screenKey
	touch f32.Point
}

func (silk *Silk) Layout(gtx layout.Context, look Look, elapsed time.Duration, pointer f32.Point) {
	size := gtx.Constraints.Max

	if size.X <= 0 || size.Y <= 0 || look.Strength <= 0 {
		return
	}

	moving := !kit.Still()
	seconds := float64(stillSeconds)

	if moving {
		seconds += elapsed.Seconds()
	}

	grid := look.Screen.grid(gtx)

	if !silk.ready || silk.image.Size() != grid.count || look != silk.last || moving && gtx.Now.Sub(silk.drawn) >= frameEvery {
		silk.follow(pointer)
		silk.image = paint.NewImageOp(look.weave(grid.count, touched(silk.touch, size), float64(size.X)/float64(size.Y), seconds))
		silk.image.Filter = grid.filter
		silk.last, silk.drawn, silk.ready = look, gtx.Now, true
	}

	if moving {
		gtx.Execute(op.InvalidateCmd{At: silk.drawn.Add(frameEvery)})
	}

	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	scaled := op.Affine(f32.AffineId().Scale(f32.Point{}, grid.scale)).Push(gtx.Ops)
	silk.image.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	scaled.Pop()
	silk.screen(gtx, look, grid.pitch)
	paintGrain(gtx.Ops, size)
}

func (silk *Silk) screen(gtx layout.Context, look Look, pitch image.Point) {
	if look.Screen == Satin {
		return
	}

	if key := (screenKey{screen: look.Screen, pitch: pitch, base: look.Base}); key != silk.key {
		silk.key, silk.mask = key, look.Screen.mask(key, float64(gtx.Metric.PxPerDp))
	}

	tiled(gtx.Ops, silk.mask, gtx.Constraints.Max)
}

func (silk *Silk) follow(pointer f32.Point) {
	if silk.touch == (f32.Point{}) {
		silk.touch = pointer
	}

	silk.touch = silk.touch.Add(pointer.Sub(silk.touch).Mul(touchFollow))
}

func touched(touch f32.Point, size image.Point) f32.Point {
	if touch == (f32.Point{}) {
		return f32.Pt(-1, -1)
	}

	return f32.Pt(touch.X/float32(size.X), touch.Y/float32(size.Y))
}

func render(look Look, aspect, seconds float64) *image.RGBA {
	return look.weave(image.Pt(fieldWidth, fieldHeight), f32.Pt(-1, -1), aspect, seconds)
}

func (look Look) weave(count image.Point, touch f32.Point, aspect, seconds float64) *image.RGBA {
	img := image.NewRGBA(image.Rectangle{Max: count})
	relief := spare.Get().(*relief)
	defer spare.Put(relief)
	relief.shape(aspect, seconds, float64(look.Shift))
	eachRow(count.Y, func(row int) { look.paintRow(img, relief, row, touch, aspect) })
	return img
}

func (look Look) paintRow(img *image.RGBA, relief *relief, row int, touch f32.Point, aspect float64) {
	columns, rows := float64(img.Rect.Max.X), float64(img.Rect.Max.Y)
	strength := float64(look.Strength) * brightest * gains[look.Screen]
	down := (float64(row) + 0.5) / rows

	for column := range img.Rect.Max.X {
		across := look.Screen.seen(column, (float64(column)+0.5)/columns, columns)
		light := relief.glow(across, down, float64(look.Calm), floors[look.Screen])

		if look.Screen != Satin {
			awayX, awayY := (across-float64(touch.X))*aspect, down-float64(touch.Y)
			light += touchBright * smooth(1-math.Sqrt(awayX*awayX+awayY*awayY)/touchReach)
		}

		glow := min(strength*look.Screen.vary(column, row)*light, 1)
		mix := func(base, light uint8) uint8 {
			return uint8(math.Round(float64(base) + (float64(light)-float64(base))*glow))
		}
		img.SetRGBA(column, row, color.RGBA{R: mix(look.Base.R, look.Light.R), G: mix(look.Base.G, look.Light.G), B: mix(look.Base.B, look.Light.B), A: opaque})
	}
}
