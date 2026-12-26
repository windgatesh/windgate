package silk

import (
	"image"
	"image/color"
	"math"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"
)

type Screen uint8

const (
	Satin Screen = iota
	Dots
	Cells
	Glass
	Engraving
)

const (
	dotPitch  = unit.Dp(9)
	dotRadius = 1.7

	cellWidth  = unit.Dp(12)
	cellHeight = unit.Dp(22)
	cellGap    = 1
	cellRound  = 2

	ribWidth   = unit.Dp(36)
	ribSamples = 12
	ribRows    = 180
	ribBend    = 3.2
	ribShade   = 0.75

	linePitch = unit.Dp(5)
	lineCover = 0.88

	maskReach   = 256
	touchReach  = 0.16
	touchBright = 0.14
)

var (
	gains  = [...]float64{Satin: 1, Dots: 2.7, Cells: 1.7, Glass: 1.45, Engraving: 1.9}
	floors = [...]float64{Satin: 0.45, Dots: 0.15, Cells: 0.2, Glass: 0.35, Engraving: 0.3}
)

type screenKey struct {
	screen Screen
	pitch  image.Point
	base   color.NRGBA
}

type grid struct {
	count, pitch image.Point
	scale        f32.Point
	filter       paint.ImageFilter
}

func (screen Screen) grid(gtx layout.Context) grid {
	size := gtx.Constraints.Max
	cells := func(width, height unit.Dp) grid {
		pitch := image.Pt(max(gtx.Dp(width), 1), max(gtx.Dp(height), 1))
		count := image.Pt((size.X+pitch.X-1)/pitch.X, (size.Y+pitch.Y-1)/pitch.Y)
		return grid{count: count, pitch: pitch, scale: layout.FPt(pitch), filter: paint.FilterNearest}
	}

	switch screen {
	case Dots:
		return cells(dotPitch, dotPitch)
	case Cells:
		return cells(cellWidth, cellHeight)
	case Glass:
		ribs := cells(ribWidth, ribWidth)
		count := image.Pt(ribs.count.X*ribSamples, ribRows)
		scale := f32.Pt(float32(ribs.pitch.X)/ribSamples, float32(size.Y)/ribRows)
		return grid{count: count, pitch: ribs.pitch, scale: scale}
	}

	pitch := max(gtx.Dp(linePitch), 2)
	scale := f32.Pt(float32(size.X)/fieldWidth, float32(size.Y)/fieldHeight)
	return grid{count: image.Pt(fieldWidth, fieldHeight), pitch: image.Pt(pitch, pitch), scale: scale}
}

func (screen Screen) seen(column int, across, columns float64) float64 {
	if screen != Glass {
		return across
	}

	within := (float64(column%ribSamples)+0.5)/ribSamples - 0.5
	return across + within*(ribBend-1)*ribSamples/columns
}

func (screen Screen) vary(column, row int) float64 {
	if screen != Cells {
		return 1
	}

	_, chance := math.Modf(math.Abs(math.Sin(float64(column)*127.1+float64(row)*311.7) * 43758.5))
	return 0.45 + 0.55*chance
}

func (screen Screen) cover(at, pitch f32.Point, dp float64) float64 {
	fromX := math.Abs(float64(at.X)+0.5-float64(pitch.X)/2) / dp
	fromY := math.Abs(float64(at.Y)+0.5-float64(pitch.Y)/2) / dp

	switch screen {
	case Dots:
		return clamp((math.Hypot(fromX, fromY)-dotRadius)*dp + 0.5)
	case Cells:
		halfX, halfY := float64(pitch.X)/2/dp-cellGap-cellRound, float64(pitch.Y)/2/dp-cellGap-cellRound
		return clamp((math.Hypot(max(fromX-halfX, 0), max(fromY-halfY, 0))-cellRound)*dp + 0.5)
	case Glass:
		return ribShade * math.Pow(float64(at.X)/float64(pitch.X), 1.6)
	}

	along := math.Mod(float64(at.X+at.Y), float64(pitch.X)) / float64(pitch.X)
	return lineCover * smooth(math.Abs(along-0.5)*3.2)
}

func (screen Screen) mask(key screenKey, dp float64) paint.ImageOp {
	repeat := func(pitch int) int { return pitch * max(maskReach/pitch, 1) }
	img := image.NewNRGBA(image.Rect(0, 0, repeat(key.pitch.X), repeat(key.pitch.Y)))

	for row := range img.Rect.Max.Y {
		for column := range img.Rect.Max.X {
			tint := key.base
			at := layout.FPt(image.Pt(column%key.pitch.X, row%key.pitch.Y))
			tint.A = uint8(math.Round(opaque * screen.cover(at, layout.FPt(key.pitch), dp)))
			img.SetNRGBA(column, row, tint)
		}
	}

	mask := paint.NewImageOp(img)
	mask.Filter = paint.FilterNearest
	return mask
}

func tiled(ops *op.Ops, tile paint.ImageOp, size image.Point) {
	pitch := tile.Size()

	for top := 0; top < size.Y; top += pitch.Y {
		for left := 0; left < size.X; left += pitch.X {
			moved := op.Offset(image.Pt(left, top)).Push(ops)
			tile.Add(ops)
			paint.PaintOp{}.Add(ops)
			moved.Pop()
		}
	}
}

func clamp(value float64) float64 {
	return min(max(value, 0), 1)
}
