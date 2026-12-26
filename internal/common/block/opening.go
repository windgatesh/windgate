package block

import (
	"image"
	"math"
	"time"

	"gioui.org/layout"
)

const (
	appearTime = 200 * time.Millisecond
	blinkOff   = 430 * time.Millisecond
	blinkOn    = 680 * time.Millisecond
	growAt     = 1000 * time.Millisecond
	growTime   = 820 * time.Millisecond
	Length     = growAt + growTime
	growRate   = 9

	CursorWidth  = 26
	CursorHeight = 34
	CursorRadius = 7
)

func Cursor(size image.Point, scale float32) Shape {
	return Around(layout.FPt(size).Div(2), CursorWidth*scale, CursorHeight*scale, CursorRadius*scale)
}

func Opening(elapsed time.Duration, size image.Point, scale, corner float32) (window, cursor Shape, opacity float32) {
	appeared := glide(elapsed, appearTime)

	if elapsed >= blinkOff && elapsed < blinkOn {
		return Shape{}, Shape{}, 0
	}

	cursor = Cursor(size, scale*(0.6+0.4*appeared))

	if elapsed < growAt {
		return Shape{}, cursor, appeared
	}

	whole := Shape{Width: float32(size.X), Height: float32(size.Y), Radius: corner}
	return cursor.Toward(whole, glide(elapsed-growAt, growTime)), cursor, 1
}

func glide(elapsed, whole time.Duration) float32 {
	return Glide(float32(elapsed.Seconds() / whole.Seconds()))
}

func Glide(progress float32) float32 {
	progress = min(max(progress, 0), 1)

	if progress == 1 {
		return 1
	}

	away := growRate * float64(progress)
	return float32(1 - (1+away)*math.Exp(-away))
}
