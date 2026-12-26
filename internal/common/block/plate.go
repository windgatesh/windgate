package block

import (
	"image"
	"image/color"
	"math"
	"time"
)

const (
	pixelBytes = 4
	opaque     = 255
)

type Plate struct {
	Base   color.NRGBA
	Tint   color.NRGBA
	Corner int
	Scale  float32
}

func (plate Plate) Paint(pixels []byte, size image.Point, elapsed time.Duration) {
	if size.X <= 0 || size.Y <= 0 || len(pixels) < size.X*size.Y*pixelBytes {
		return
	}

	clear(pixels[:size.X*size.Y*pixelBytes])

	window, cursor, opacity := Opening(elapsed, size, plate.Scale, float32(plate.Corner))
	draw := func(shape Shape, tint color.NRGBA) {
		if opacity <= 0 || shape.Width <= 0 {
			return
		}

		center := shape.Center()
		fill(pixels, size, box{center.X, center.Y, shape.Width, shape.Height, shape.Radius}, tint, opacity)
	}
	draw(window, plate.Base)
	draw(cursor, plate.Tint)

	plate.trim(pixels, size)
}

func (plate Plate) trim(pixels []byte, size image.Point) {
	corner := min(plate.Corner, size.X/2, size.Y/2)
	whole := box{float32(size.X) / 2, float32(size.Y) / 2, float32(size.X), float32(size.Y), float32(corner)}

	for line := range 2 * corner {
		y := line

		if line >= corner {
			y = size.Y - 1 - (line - corner)
		}

		for side := range 2 * corner {
			x := side

			if side >= corner {
				x = size.X - 1 - (side - corner)
			}

			pixel := pixels[(y*size.X+x)*pixelBytes:][:pixelBytes]
			cover := whole.cover(float32(x)+0.5, float32(y)+0.5)

			for index := range pixel {
				pixel[index] = uint8(float32(pixel[index])*cover + 0.5)
			}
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

func fill(pixels []byte, size image.Point, box box, tint color.NRGBA, opacity float32) {
	left, right := max(int(box.centerX-box.width/2)-1, 0), min(int(box.centerX+box.width/2)+2, size.X)
	top, bottom := max(int(box.centerY-box.height/2)-1, 0), min(int(box.centerY+box.height/2)+2, size.Y)
	rim := int(box.radius) + 3

	for y := top; y < bottom; y++ {
		row := pixels[y*size.X*pixelBytes:][:size.X*pixelBytes]
		plain := opacity >= 1 && y >= top+rim && y < bottom-rim && left+rim < right-rim

		if plain {
			solid(row[(left+rim)*pixelBytes:(right-rim)*pixelBytes], tint)
		}

		for x := left; x < right; x++ {
			if plain && x == left+rim {
				x = right - rim
			}

			blend(row[x*pixelBytes:][:pixelBytes], tint, opacity*box.cover(float32(x)+0.5, float32(y)+0.5))
		}
	}
}

func solid(line []byte, tint color.NRGBA) {
	copy(line, []byte{tint.B, tint.G, tint.R, opaque})

	for done := pixelBytes; done < len(line); done *= 2 {
		copy(line[done:], line[:done])
	}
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
