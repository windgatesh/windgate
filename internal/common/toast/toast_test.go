package toast

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/windgatesh/windgate/internal/common/fonts"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/common/theme"
)

func TestAToastWaitsWhileThePointerIsOnIt(t *testing.T) {
	shaper, _ := fonts.Load()
	ui := kit.New(theme.Build(theme.Midnight, theme.Options{}), shaper)
	size := image.Pt(800, 600)
	ui.Floor.Area = image.Rectangle{Min: image.Pt(0, size.Y), Max: size}
	now := time.Now()
	var stack Stack
	var router input.Router
	var ops op.Ops

	move := func(at f32.Point) {
		router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: at})

		for range 40 {
			ops.Reset()
			now = now.Add(16 * time.Millisecond)
			stack.Layout(layout.Context{Ops: &ops, Now: now, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Source: router.Source(), Constraints: layout.Exact(size)}, ui)
			router.Frame(&ops)
		}
	}

	stack.Info("Saved", "")
	it := stack.items[0]
	move(f32.Pt(10, 300))
	move(f32.Pt(400, 570))
	it.until = time.Now().Add(-time.Second)
	move(f32.Pt(401, 570))

	if it.leaving {
		t.Fatal("the toast left with the pointer on it")
	}

	move(f32.Pt(10, 300))

	if it.leaving {
		t.Fatal("the toast left as soon as the pointer moved away")
	}

	it.until = time.Now().Add(-time.Second)
	move(f32.Pt(11, 300))

	if len(stack.items) != 0 {
		t.Fatal("the toast is still there after its time")
	}
}
