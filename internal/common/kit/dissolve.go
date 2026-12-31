package kit

import (
	"image"

	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

const edgeSteps = 16

func Strips(gtx Context, area image.Rectangle, steps int, opacity func(along float32) float32, content op.CallOp) {
	for step := range steps {
		from, to := area.Dy()*step/steps, area.Dy()*(step+1)/steps

		if from == to {
			continue
		}

		strip := clip.Rect(image.Rect(area.Min.X, area.Min.Y+from, area.Max.X, area.Min.Y+to)).Push(gtx.Ops)
		layer := paint.PushOpacity(gtx.Ops, opacity((float32(step)+0.5)/float32(steps)))
		content.Add(gtx.Ops)
		layer.Pop()
		strip.Pop()
	}
}

func dissolveEdges(gtx Context, size image.Point, top, bottom int, content op.CallOp) {
	Strips(gtx, image.Rect(0, 0, size.X, top), edgeSteps, func(along float32) float32 { return along }, content)
	Strips(gtx, image.Rect(0, size.Y-bottom, size.X, size.Y), edgeSteps, func(along float32) float32 { return 1 - along }, content)
	defer clip.Rect(image.Rect(0, top, size.X, size.Y-bottom)).Push(gtx.Ops).Pop()
	content.Add(gtx.Ops)
}
