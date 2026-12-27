package mark

import (
	"image"
	"image/color"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

const (
	sweepShare   = 0.6
	secondWave   = 0.18
	blockStart   = 0.55
	Blockless    = blockStart
	sweepFrom    = 0.45
	blockSmall   = 0.3
	blockCenterX = 735
	blockCenterY = 94.5
	blockLeft    = 660
	blockHigh    = 189
	blockRadius  = 36
)

func Assemble(gtx layout.Context, themeName string, size unit.Dp, fill color.NRGBA, progress, cursor float32) layout.Dimensions {
	dimensions := Size(gtx, themeName, size)
	scale := float32(dimensions.Y) / midnightHigh

	for index, delay := range [2]float32{0, secondWave} {
		arrived := settle((progress - delay) / sweepShare)
		offset := op.Affine(f32.AffineId().Offset(f32.Pt(-(1-arrived)*sweepFrom*float32(dimensions.X), 0))).Push(gtx.Ops)
		fillSteps(gtx, scale, float32(index)*waveStep, f32.Point{}, wave, dimmed(fill, arrived))
		offset.Pop()
	}

	popped := settle((progress - blockStart) / (1 - blockStart))
	grown := blockSmall + (1-blockSmall)*popped
	defer op.Affine(f32.AffineId().Scale(f32.Pt(blockCenterX*scale, blockCenterY*scale), f32.Pt(grown, grown))).Push(gtx.Ops).Pop()
	paintBlock(gtx, scale, dimmed(fill, popped*cursor))
	return layout.Dimensions{Size: dimensions}
}

func paintBlock(gtx layout.Context, scale float32, fill color.NRGBA) {
	fillSteps(gtx, scale, 0, f32.Pt(696, 0), block, fill)
}

func settle(progress float32) float32 {
	progress = 1 - min(max(progress, 0), 1)
	return 1 - progress*progress*progress
}

func dimmed(fill color.NRGBA, opacity float32) color.NRGBA {
	fill.A = uint8(float32(fill.A) * min(max(opacity, 0), 1))
	return fill
}

func Block(size image.Point) (area image.Rectangle, radius float32) {
	scale := float32(size.Y) / midnightHigh
	return image.Rect(int(blockLeft*scale+0.5), 0, int(midnightWidth*scale+0.5), int(blockHigh*scale+0.5)), blockRadius * scale
}
