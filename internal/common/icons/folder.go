package icons

import (
	"image/color"
	"math"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
)

const (
	folderOutline = "M6 3h2.93a4 4 0 0 1 2.83 1.17l.65.66a2 2 0 0 0 1.42.59H18a4 4 0 0 1 4 4V17a4 4 0 0 1-4 4H6a4 4 0 0 1-4-4V7a4 4 0 0 1 4-4zM6 5a2 2 0 0 0-2 2v10a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V9.42a2 2 0 0 0-2-2h-4.17a4 4 0 0 1-2.83-1.17l-.66-.66a2 2 0 0 0-1.41-.58z"
	folderPlus    = "M12 9.2a1 1 0 0 1 1 1v2h2a1 1 0 1 1 0 2h-2v2a1 1 0 1 1-2 0v-2H9a1 1 0 1 1 0-2h2v-2a1 1 0 0 1 1-1z"
	folderBack    = 0.45
	folderLine    = 2
	cornerReach   = 0.5523
)

var (
	Folder       = outlined(evenOdd(parsePath(folderOutline)))
	NewFolder    = outlined(evenOdd(parsePath(folderOutline + folderPlus)))
	FolderOpen   = custom(drawFolderOpen)
	FolderFilled = custom(func(ops *op.Ops, size float32, tint color.NRGBA) { drawFolder(ops, size, tint, 0) })
)

type corner struct {
	at     f32.Point
	radius float32
}

func FolderAt(gtx layout.Context, size unit.Dp, tint color.NRGBA, openness float32) layout.Dimensions {
	return custom(func(ops *op.Ops, scale float32, tint color.NRGBA) { drawFolder(ops, scale, tint, openness) }).Layout(gtx, size, tint)
}

func drawFolder(ops *op.Ops, size float32, tint color.NRGBA, openness float32) {
	factor := size / viewBox
	between := func(shut, open float32) float32 { return shut + (open-shut)*openness }
	right := between(22, 20)
	back := []corner{{f32.Pt(2, 3), 4}, {f32.Pt(10.6, 3), 2.4}, {f32.Pt(13, 5.4), 2.4}, {f32.Pt(right, 5.4), 4}, {f32.Pt(right, 21), 4}, {f32.Pt(2, 21), 4}}
	front := []corner{{f32.Pt(between(2, 5.4), between(9.4, 11)), 3}, {f32.Pt(between(22, 23.6), between(9.4, 11)), 3}, {f32.Pt(right, 21), 4}, {f32.Pt(2, 21), 4}}

	behind := tint
	behind.A = uint8(float32(tint.A) * folderBack)
	paint.FillShape(ops, behind, clip.Outline{Path: rounded(ops, back, factor)}.Op())
	paint.FillShape(ops, tint, clip.Outline{Path: rounded(ops, front, factor)}.Op())
}

func drawFolderOpen(ops *op.Ops, size float32, tint color.NRGBA) {
	factor := size / viewBox

	var path clip.Path
	path.Begin(ops)
	addRounded(&path, []corner{{f32.Pt(6.2, 10.6), 2.6}, {f32.Pt(22.6, 10.6), 2.6}, {f32.Pt(19.6, 20), 3}, {f32.Pt(3, 20), 3}}, factor, true)
	addRounded(&path, []corner{{f32.Pt(3, 18), 0}, {f32.Pt(3, 4), 3}, {f32.Pt(10.4, 4), 2.2}, {f32.Pt(12.6, 6.2), 2.2}, {f32.Pt(19.4, 6.2), 3}, {f32.Pt(19.4, 10.6), 0}}, factor, false)
	paint.FillShape(ops, tint, clip.Stroke{Path: path.End(), Width: folderLine * factor}.Op())
}

func rounded(ops *op.Ops, corners []corner, factor float32) clip.PathSpec {
	var path clip.Path
	path.Begin(ops)
	addRounded(&path, corners, factor, true)
	return path.End()
}

func addRounded(path *clip.Path, corners []corner, factor float32, closed bool) {
	count := len(corners)

	for index, current := range corners {
		before := toward(current, corners[(index+count-1)%count].at)
		after := toward(current, corners[(index+1)%count].at)

		step := path.LineTo

		if index == 0 {
			step = path.MoveTo
		}

		step(before.Mul(factor))

		if current.radius > 0 {
			path.CubeTo(pull(before, current.at).Mul(factor), pull(after, current.at).Mul(factor), after.Mul(factor))
		}
	}

	if closed {
		path.Close()
	}
}

func toward(from corner, to f32.Point) f32.Point {
	way := to.Sub(from.at)
	length := float32(math.Hypot(float64(way.X), float64(way.Y)))
	return from.at.Add(way.Mul(min(from.radius, length/2) / length))
}

func pull(from, to f32.Point) f32.Point {
	return from.Add(to.Sub(from).Mul(cornerReach))
}
