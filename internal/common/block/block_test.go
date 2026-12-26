package block

import (
	"image"
	"image/color"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/windgatesh/windgate/internal/common/silk"
)

func TestTileBecomesTheWindow(t *testing.T) {
	size := image.Pt(600, 400)
	pixels := make([]byte, size.X*size.Y*pixelBytes)
	plate := Plate{Look: silk.Look{Base: color.NRGBA{R: 10, G: 10, B: 10, A: 255}}, Corner: 8, Scale: 1, Mark: 60}
	alpha := func(x, y int) byte { return pixels[(y*size.X+x)*pixelBytes+3] }

	for _, test := range []struct {
		elapsed time.Duration
		want    [3]byte
	}{
		{0, [3]byte{}},
		{gatherAt, [3]byte{opaque, 0, 0}},
		{Length, [3]byte{opaque, opaque, 0}},
	} {
		plate.Paint(pixels, size, test.elapsed)

		if got := [3]byte{alpha(300, 200), alpha(1, 200), alpha(0, 0)}; got != test.want {
			t.Errorf("at %v got middle, side and corner %v, want %v", test.elapsed, got, test.want)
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
		Plate{Corner: 12, Scale: 1.5, Mark: 90}.Paint(pixels, size, Length)
	}
}
