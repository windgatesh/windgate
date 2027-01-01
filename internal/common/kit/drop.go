package kit

import (
	"image"
	"image/color"

	"gioui.org/f32"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/windgatesh/windgate/internal/common/theme"
)

const (
	dropRadius = unit.Dp(18)
	dropFlare  = unit.Dp(14)
	dropNarrow = 0.8
	dropLine   = unit.Dp(1)
	arcReach   = 0.5523
)

type Floor struct {
	Area   image.Rectangle
	Fill   color.NRGBA
	Raised int
}

func (ui *Kit) DropWidth(gtx Context, wide unit.Dp) int {
	return min(gtx.Dp(wide), ui.Floor.Area.Dx()-2*gtx.Dp(dropFlare))
}

func (ui *Kit) Drop(gtx Context, size image.Point, open float32, content op.CallOp) {
	if size.Y <= 0 || open <= 0 {
		return
	}

	open = min(open, 1)
	ui.Floor.Raised = max(ui.Floor.Raised, size.Y)
	width := int(float32(size.X) * (dropNarrow + (1-dropNarrow)*open))
	floor, line, flare := ui.Floor.Area, gtx.Dp(dropLine), gtx.Dp(dropFlare)
	center := (floor.Min.X + floor.Max.X) / 2
	left := center - width/2

	if floor.Dy() > 0 {
		ink := Fade(ui.Th.Divider, open)
		Rect(gtx, image.Rect(floor.Min.X, floor.Min.Y, left-flare, floor.Min.Y+line), ink)
		Rect(gtx, image.Rect(left+width+flare, floor.Min.Y, floor.Max.X, floor.Min.Y+line), ink)
	}

	above := clip.Rect(image.Rect(0, 0, gtx.Constraints.Max.X, floor.Min.Y+line)).Push(gtx.Ops)
	turned := op.Affine(f32.AffineId().Scale(f32.Point{}, f32.Pt(1, -1)).Offset(f32.Pt(float32(left), float32(floor.Min.Y)))).Push(gtx.Ops)
	ui.dropBulge(gtx, image.Pt(width, size.Y), ui.Floor.Fill)
	turned.Pop()
	above.Pop()

	placed := op.Offset(image.Pt(center-size.X/2, floor.Min.Y-size.Y)).Push(gtx.Ops)
	content.Add(gtx.Ops)
	placed.Pop()
}

func (ui *Kit) dropBulge(gtx Context, size image.Point, fill color.NRGBA) {
	line := float32(gtx.Dp(dropLine))
	half := float32(size.Y) / 2
	radius := min(float32(gtx.Dp(dropRadius)), half)
	flare := min(float32(gtx.Dp(dropFlare)), half)
	ui.shadow(gtx, size, int(radius))
	paint.FillShape(gtx.Ops, theme.Solid(fill), clip.Outline{Path: dropPath(gtx, size, radius, flare, line)}.Op())
	paint.FillShape(gtx.Ops, ui.Th.Divider, clip.Stroke{Path: dropPath(gtx, size, radius, flare, 0), Width: line}.Op())
}

func dropPath(gtx Context, size image.Point, radius, flare, lift float32) clip.PathSpec {
	right, bottom := float32(size.X), float32(size.Y)
	near, bend := flare*(1-arcReach), radius*(1-arcReach)

	var path clip.Path
	path.Begin(gtx.Ops)
	path.MoveTo(f32.Pt(-flare, 0))
	path.CubeTo(f32.Pt(-near, 0), f32.Pt(0, near), f32.Pt(0, flare))
	path.LineTo(f32.Pt(0, bottom-radius))
	path.CubeTo(f32.Pt(0, bottom-bend), f32.Pt(bend, bottom), f32.Pt(radius, bottom))
	path.LineTo(f32.Pt(right-radius, bottom))
	path.CubeTo(f32.Pt(right-bend, bottom), f32.Pt(right, bottom-bend), f32.Pt(right, bottom-radius))
	path.LineTo(f32.Pt(right, flare))
	path.CubeTo(f32.Pt(right, near), f32.Pt(right+near, 0), f32.Pt(right+flare, 0))

	if lift > 0 {
		path.LineTo(f32.Pt(right+flare, -lift))
		path.LineTo(f32.Pt(-flare, -lift))
		path.Close()
	}

	return path.End()
}
