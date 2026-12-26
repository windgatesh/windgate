package block

import (
	"image"
	"image/color"
	"math"
	"runtime"
	"sync"
	"time"

	"gioui.org/f32"

	"github.com/windgatesh/windgate/internal/common/mark"
	"github.com/windgatesh/windgate/internal/common/silk"
)

const (
	pixelBytes  = 4
	opaque      = 255
	maxPainters = 6
)

type Plate struct {
	Look   silk.Look
	Glyph  color.NRGBA
	Corner int
	Scale  float32
	Mark   float32
	Lift   float32
}

func (plate Plate) Paint(pixels []byte, size image.Point, elapsed time.Duration) {
	if size.X <= 0 || size.Y <= 0 || len(pixels) < size.X*size.Y*pixelBytes {
		return
	}

	moment := Opening(elapsed, size, plate.Scale, float32(plate.Corner))
	cloth := silk.Weave(plate.Look, size, elapsed)
	painters := min(runtime.NumCPU(), maxPainters)
	var group sync.WaitGroup

	for painter := range painters {
		group.Go(func() {
			for y := painter * size.Y / painters; y < (painter+1)*size.Y/painters; y++ {
				plate.paintRow(pixels[y*size.X*pixelBytes:][:size.X*pixelBytes], cloth, moment, y)
			}
		})
	}

	group.Wait()
	plate.paintMark(pixels, size, moment)
}

func (plate Plate) paintRow(row []byte, cloth *silk.Cloth, moment Moment, y int) {
	clear(row)
	window, middle := moment.Window, moment.Window.Center()
	outer := box{middle.X, middle.Y, window.Width, window.Height, window.Radius}
	inner := box{middle.X, middle.Y, window.Width - 2*plate.Scale, window.Height - 2*plate.Scale, window.Radius - plate.Scale}
	left, right := max(int(window.X)-1, 0), min(int(window.X+window.Width)+2, len(row)/pixelBytes)
	top, bottom := int(window.Y)-1, int(window.Y+window.Height)+2

	if y < top || y >= bottom || left >= right {
		return
	}

	cloth.PaintRow(row, y, left, right)
	rim := int(plate.Scale) + 3
	side := rim

	if y < top+int(window.Radius)+rim || y >= bottom-int(window.Radius)-rim {
		side = int(window.Radius) + rim
	}

	edge := y < top+rim || y >= bottom-rim

	for x := left; x < right; x++ {
		if moment.Opacity >= 1 && !edge && x == left+side && x < right-side {
			x = right - side
		}

		across, down := float32(x)+0.5, float32(y)+0.5
		cover := outer.cover(across, down)
		pixel := row[x*pixelBytes:][:pixelBytes]
		blend(pixel, plate.Glyph, moment.Rim*(1-inner.cover(across, down)))

		for index := range pixel {
			pixel[index] = uint8(float32(pixel[index])*cover*moment.Opacity + 0.5)
		}
	}
}

func (plate Plate) paintMark(pixels []byte, size image.Point, moment Moment) {
	center := f32.Pt(float32(size.X)/2, float32(size.Y)/2-plate.Lift*moment.Lifted)
	mask, corner := mark.Mask(plate.Mark*moment.Mark, center)
	area := mask.Rect.Add(corner).Intersect(image.Rectangle{Max: size})

	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			cover := float32(mask.AlphaAt(x-corner.X, y-corner.Y).A) / opaque
			blend(pixels[(y*size.X+x)*pixelBytes:][:pixelBytes], plate.Glyph, cover*moment.Opacity)
		}
	}
}

type box struct{ centerX, centerY, width, height, radius float32 }

func (box box) cover(x, y float32) float32 {
	awayX := abs(x-box.centerX) - box.width/2 + box.radius
	awayY := abs(y-box.centerY) - box.height/2 + box.radius
	outside := float32(math.Hypot(float64(max(awayX, 0)), float64(max(awayY, 0)))) + min(max(awayX, awayY), 0) - box.radius
	return min(max(0.5-outside, 0), 1)
}

func blend(pixel []byte, tint color.NRGBA, share float32) {
	if share <= 0 {
		return
	}

	for index, value := range [pixelBytes]uint8{tint.B, tint.G, tint.R, opaque} {
		pixel[index] = uint8(float32(value)*share + float32(pixel[index])*(1-share) + 0.5)
	}
}

func abs(value float32) float32 {
	return max(value, -value)
}
