package mark

import (
	"image"
	"image/draw"
	"math"

	"gioui.org/f32"
	"golang.org/x/image/vector"
)

func Mask(height float32, center f32.Point) (mask *image.Alpha, corner image.Point) {
	scale := height / midnightHigh
	left, top := center.X-midnightWidth*scale/2, center.Y-height/2
	corner = image.Pt(int(math.Floor(float64(left))), int(math.Floor(float64(top))))
	size := image.Pt(int(midnightWidth*scale)+2, int(height)+2)
	left, top = left-float32(corner.X), top-float32(corner.Y)

	shape := vector.NewRasterizer(size.X, size.Y)
	shape.DrawOp = draw.Src
	traceSteps(shape, scale, left, top, 0, 0, 0, wave)
	traceSteps(shape, scale, left, top, waveStep, 0, 0, wave)
	traceSteps(shape, scale, left, top, 0, 696, 0, block)
	mask = image.NewAlpha(image.Rectangle{Max: size})
	shape.Draw(mask, mask.Rect, image.Opaque, image.Point{})
	return mask, corner
}
