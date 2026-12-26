package block

import (
	"image"
	"image/color"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
)

func TestWindowGrowsBehindTheCursor(t *testing.T) {
	size := image.Pt(600, 400)
	pixels := make([]byte, size.X*size.Y*pixelBytes)
	plate := Plate{Base: color.NRGBA{R: 10, G: 10, B: 10, A: 255}, Tint: color.NRGBA{R: 240, G: 240, B: 240, A: 255}, Corner: 8, Scale: 1}
	at := func(x, y int) [2]byte {
		offset := (y*size.X + x) * pixelBytes
		return [2]byte{pixels[offset], pixels[offset+3]}
	}
	light, dark, nothing := [2]byte{240, 255}, [2]byte{10, 255}, [2]byte{}

	for _, test := range []struct {
		elapsed              time.Duration
		middle, side, corner [2]byte
	}{
		{appearTime, light, nothing, nothing},
		{blinkOff, nothing, nothing, nothing},
		{Length, light, dark, nothing},
	} {
		plate.Paint(pixels, size, test.elapsed)

		if got := [3][2]byte{at(300, 200), at(1, 200), at(0, 0)}; got != [3][2]byte{test.middle, test.side, test.corner} {
			t.Errorf("at %v got %v, want %v %v %v", test.elapsed, got, test.middle, test.side, test.corner)
		}
	}
}

func TestBlockReachesAMovedTarget(t *testing.T) {
	var block Block
	now := time.Now()
	block.Set(Shape{Width: 10, Height: 10})
	first, second := Shape{X: 300, Y: 200, Width: 400, Height: 90, Radius: 20}, Shape{X: 20, Y: 40, Width: 8, Height: 18}

	for frame := range 120 {
		now = now.Add(16 * time.Millisecond)
		target := first

		if frame > 10 {
			target = second
		}

		shape, arrived := block.Move(layout.Context{Ops: new(op.Ops), Now: now}, target, MoveTime)

		if arrived && frame > 11 {
			if !shape.near(second) {
				t.Fatalf("got %+v, want %+v", shape, second)
			}

			return
		}
	}

	t.Fatal("the block never arrived")
}

func TestClockSkipsHitches(t *testing.T) {
	var clock Clock
	now := time.Now()
	clock.Tick(now)

	if got := clock.Tick(now.Add(time.Second)); got != tick {
		t.Fatalf("got %v after a hitch, want %v", got, tick)
	}
}

func BenchmarkPlate(b *testing.B) {
	size := image.Pt(1920, 1200)
	pixels := make([]byte, size.X*size.Y*pixelBytes)

	for b.Loop() {
		Plate{Corner: 12, Scale: 1.5}.Paint(pixels, size, growAt+growTime/2)
	}
}
