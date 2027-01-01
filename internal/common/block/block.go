package block

import (
	"image"
	"image/color"
	"math"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"

	"github.com/windgatesh/windgate/internal/common/kit"
)

const tick = 20 * time.Millisecond

type Shape struct {
	X, Y, Width, Height, Radius float32
}

func Of(area image.Rectangle, radius float32) Shape {
	return Shape{X: float32(area.Min.X), Y: float32(area.Min.Y), Width: float32(area.Dx()), Height: float32(area.Dy()), Radius: radius}
}

func Around(center f32.Point, width, height, radius float32) Shape {
	return Shape{X: center.X - width/2, Y: center.Y - height/2, Width: width, Height: height, Radius: radius}
}

func (shape Shape) Center() f32.Point {
	return f32.Pt(shape.X+shape.Width/2, shape.Y+shape.Height/2)
}

func (shape Shape) Move(by image.Point) Shape {
	shape.X += float32(by.X)
	shape.Y += float32(by.Y)
	return shape
}

func (shape Shape) Toward(other Shape, share float32) Shape {
	mix := func(from, to float32) float32 { return from + (to-from)*share }
	return Shape{
		X:      mix(shape.X, other.X),
		Y:      mix(shape.Y, other.Y),
		Width:  mix(shape.Width, other.Width),
		Height: mix(shape.Height, other.Height),
		Radius: mix(shape.Radius, other.Radius),
	}
}

func (shape Shape) Area() image.Rectangle {
	round := func(value float32) int { return int(math.Round(float64(value))) }
	return image.Rect(round(shape.X), round(shape.Y), round(shape.X+shape.Width), round(shape.Y+shape.Height))
}

func (shape Shape) Corner() int {
	return int(max(min(shape.Radius, shape.Width/2, shape.Height/2), 0))
}

func (shape Shape) Draw(gtx layout.Context, tint color.NRGBA) {
	if area := shape.Area(); !area.Empty() && tint.A > 0 {
		kit.RRect(gtx, area, shape.Corner(), tint)
	}
}

type Clock struct {
	elapsed time.Duration
	last    time.Time
}

func (clock *Clock) Tick(now time.Time) time.Duration {
	if !clock.last.IsZero() {
		clock.elapsed += min(now.Sub(clock.last), tick)
	}

	clock.last = now
	return clock.elapsed
}
