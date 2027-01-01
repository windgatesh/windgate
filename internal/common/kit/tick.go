package kit

import (
	"image"
	"image/color"
	"math"

	"gioui.org/f32"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
)

const (
	tickWidth = 0.1
	tickBend  = 0.36
)

var tickPoints = [3]f32.Point{{X: 0.28, Y: 0.52}, {X: 0.43, Y: 0.67}, {X: 0.72, Y: 0.35}}

func Tick(gtx Context, size unit.Dp, tint color.NRGBA, progress float32) Dimensions {
	side := gtx.Dp(size)
	dims := Dimensions{Size: image.Pt(side, side)}

	if progress <= 0 {
		return dims
	}

	start, bend, end := tickPoints[0].Mul(float32(side)), tickPoints[1].Mul(float32(side)), tickPoints[2].Mul(float32(side))
	width := max(float32(side)*tickWidth, 1.5)
	points := []f32.Point{start, start.Add(bend.Sub(start).Mul(min(progress/tickBend, 1)))}

	if progress > tickBend {
		points = append(points, bend.Add(end.Sub(bend).Mul(min((progress-tickBend)/(1-tickBend), 1))))
	}

	var path clip.Path
	path.Begin(gtx.Ops)
	path.MoveTo(points[0])

	for _, point := range points[1:] {
		path.LineTo(point)
	}

	paint.FillShape(gtx.Ops, tint, clip.Stroke{Path: path.End(), Width: width}.Op())

	for _, point := range points {
		roundDot(gtx, point, width/2, tint)
	}

	return dims
}

func roundDot(gtx Context, center f32.Point, radius float32, tint color.NRGBA) {
	var path clip.Path
	path.Begin(gtx.Ops)
	path.MoveTo(center.Add(f32.Pt(radius, 0)))
	path.ArcTo(center, center, 2*math.Pi)
	path.Close()
	paint.FillShape(gtx.Ops, tint, clip.Outline{Path: path.End()}.Op())
}
