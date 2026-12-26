package silk

import (
	"image"
	"image/color"
	"math/rand/v2"
	"sync"

	"gioui.org/op"
	"gioui.org/op/paint"
)

const (
	grainTile  = 256
	grainTone  = 72
	grainAlpha = 16
	grainSeed  = 7
)

var grain = sync.OnceValue(func() paint.ImageOp {
	source := rand.New(rand.NewPCG(grainSeed, grainSeed))
	img := image.NewNRGBA(image.Rect(0, 0, grainTile, grainTile))

	for row := range grainTile {
		for column := range grainTile {
			tone := uint8(source.IntN(2) * grainTone)
			img.SetNRGBA(column, row, color.NRGBA{R: tone, G: tone, B: tone, A: uint8(source.IntN(grainAlpha))})
		}
	}

	tile := paint.NewImageOp(img)
	tile.Filter = paint.FilterNearest
	return tile
})

func paintGrain(ops *op.Ops, size image.Point) {
	tile := grain()

	for top := 0; top < size.Y; top += grainTile {
		for left := 0; left < size.X; left += grainTile {
			moved := op.Offset(image.Pt(left, top)).Push(ops)
			tile.Add(ops)
			paint.PaintOp{}.Add(ops)
			moved.Pop()
		}
	}
}
