package block

import (
	"image"
	"math"
	"time"

	"gioui.org/layout"
)

const (
	appearFade = 220 * time.Millisecond
	appearTime = 560 * time.Millisecond
	appearFrom = 0.78
	gatherAt   = 620 * time.Millisecond
	gatherTime = 200 * time.Millisecond
	gatherBy   = 0.06
	GrowAt     = gatherAt + gatherTime
	growTime   = 1120 * time.Millisecond
	Length     = GrowAt + growTime
	liftAt     = GrowAt + 340*time.Millisecond
	liftTime   = 1000 * time.Millisecond
	growRate   = 9

	tileSide   = 128
	tileRadius = 30
	tileMark   = 0.56
	tileRim    = 0.2

	CursorWidth  = 26
	CursorHeight = 34
	CursorRadius = 7
)

type Moment struct {
	Window                     Shape
	Opacity, Rim, Mark, Lifted float32
}

func Cursor(size image.Point, scale float32) Shape {
	return Around(layout.FPt(size).Div(2), CursorWidth*scale, CursorHeight*scale, CursorRadius*scale)
}

func Opening(elapsed time.Duration, size image.Point, scale, corner float32) Moment {
	gathered := math.Sin(math.Pi / 2 * float64(share(elapsed-gatherAt, gatherTime)))
	tile := (appearFrom + (1-appearFrom)*glide(elapsed, appearTime)) * (1 - gatherBy*float32(gathered))
	grown := glide(elapsed-GrowAt, growTime)
	whole := Shape{Width: float32(size.X), Height: float32(size.Y), Radius: corner}
	start := Around(layout.FPt(size).Div(2), tileSide*scale*tile, tileSide*scale*tile, tileRadius*scale*tile)

	return Moment{
		Window:  start.Toward(whole, grown),
		Opacity: share(elapsed, appearFade),
		Rim:     tileRim * (1 - grown),
		Mark:    tileMark*tile + (1-tileMark*tile)*grown,
		Lifted:  glide(elapsed-liftAt, liftTime),
	}
}

func share(elapsed, whole time.Duration) float32 {
	return min(max(float32(elapsed.Seconds()/whole.Seconds()), 0), 1)
}

func glide(elapsed, whole time.Duration) float32 {
	return Glide(share(elapsed, whole))
}

func Glide(progress float32) float32 {
	progress = min(max(progress, 0), 1)

	if progress == 1 {
		return 1
	}

	away := growRate * float64(progress)
	return float32(1 - (1+away)*math.Exp(-away))
}
