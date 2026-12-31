package kit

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
	"gioui.org/widget"

	"github.com/windgatesh/windgate/internal/common/fonts"
	"github.com/windgatesh/windgate/internal/common/theme"
)

func TestAButtonInTheFadedEdgeIsClickedOnce(t *testing.T) {
	shaper, _ := fonts.Load()
	ui := New(theme.Build(theme.Midnight, theme.Options{}), shaper)
	size := image.Pt(200, 300)
	list := ScrollList{Smooth: true}
	buttons := make([]widget.Clickable, 30)
	now := time.Now()
	clicks := 0
	var router input.Router
	var ops op.Ops

	frame := func() {
		ops.Reset()
		now = now.Add(16 * time.Millisecond)
		gtx := layout.Context{Ops: &ops, Now: now, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Source: router.Source(), Constraints: layout.Exact(size)}

		for index := range buttons {
			for buttons[index].Clicked(gtx) {
				clicks++
			}
		}

		ui.List(gtx, &list, len(buttons), func(gtx Context, index int) Dimensions {
			return buttons[index].Layout(gtx, func(Context) Dimensions { return Dimensions{Size: image.Pt(200, 40)} })
		})
		router.Frame(&ops)
	}

	click := func(from, to float32) {
		router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(50, from)})
		frame()
		router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(50, to)})
		frame()
		router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: f32.Pt(50, to)})
		frame()
		frame()
	}

	frame()
	list.Position.Offset = 100
	list.Position.BeforeEnd = true
	frame()
	frame()

	for want, edge := range [][2]float32{{4, 12}, {290, 296}, {150, 152}} {
		if click(edge[0], edge[1]); clicks != want+1 {
			t.Fatalf("pressing at %v: got %d clicks, want %d", edge, clicks, want+1)
		}
	}
}
