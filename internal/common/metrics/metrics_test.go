package metrics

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
	"github.com/windgatesh/windgate/internal/core/sshx"
)

func TestTheCardStaysOpenWhileThePointerIsOnItsChart(t *testing.T) {
	const barTop = 370
	shaper, _ := fonts.Load()
	ui := kit.New(theme.Build(theme.Midnight, theme.Options{}), shaper)
	start := time.Now()
	stats := sshx.Stats{CPU: 0.5, Cores: 1, MemUsed: 1, MemTotal: 2, RxRate: -1, ReadRate: -1}
	var history History

	for index := range 20 {
		history.Push(start.Add(time.Duration(index)*3*time.Second), stats)
	}

	var bar Bar
	var router input.Router
	var ops op.Ops

	move := func(at f32.Point) {
		router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: at})

		for range 3 {
			ops.Reset()
			gtx := layout.Context{Ops: &ops, Now: start, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Source: router.Source(), Constraints: layout.Exact(image.Pt(800, 400))}
			below := op.Offset(image.Pt(0, barTop)).Push(&ops)
			bar.Layout(gtx, ui, stats, history, true, nil)
			below.Pop()
			router.Frame(&ops)
		}
	}

	move(f32.Pt(0, 0))
	move(f32.Pt(40, barTop+15))
	move(f32.Pt(100, barTop-3))

	for y := float32(barTop - 10); y > 0 && !bar.items[0].pointing; y -= 10 {
		move(f32.Pt(100, y))
	}

	if cpu := bar.items[0]; !cpu.over || !cpu.pointing {
		t.Fatal("the card closed before the pointer reached its chart")
	}

	move(f32.Pt(700, 5))

	if bar.items[0].over {
		t.Fatal("the card stayed open after the pointer left it")
	}
}

func TestChartTopsAreRound(t *testing.T) {
	const kilo, mega = 1024, 1024 * 1024
	cases := map[float64]float64{0: kilo, 900: kilo, 1500: 2 * kilo, 300 * kilo: 500 * kilo, 900 * kilo: mega, 3 * mega: 5 * mega}

	for peak, want := range cases {
		if got := niceBytes(peak); got != want {
			t.Errorf("niceBytes(%v): got %v, want %v", peak, got, want)
		}
	}

	if got := niceTop(2.4, 1); got != 5 {
		t.Errorf("niceTop: got %v, want 5", got)
	}
}

func TestHistoryBreaksTheLineWhereItStoppedMeasuring(t *testing.T) {
	start := time.Now()
	var history History

	for _, second := range []int{0, 3, 6, 60, 63} {
		history.Push(start.Add(time.Duration(second)*time.Second), sshx.Stats{CPU: 0.5})
	}

	busy := line{value: func(sample sample) float64 { return sample.cpu }}
	var lengths []int

	for _, run := range (chart{top: 1}).runs(history, busy, image.Pt(100, 100)) {
		lengths = append(lengths, len(run))
	}

	if len(lengths) != 2 || lengths[0] != 3 || lengths[1] != 2 {
		t.Fatalf("got runs of %v samples, want 3 and 2", lengths)
	}

	history.Push(start.Add(window+10*time.Second), sshx.Stats{})

	if got := len(history.samples); got != 3 {
		t.Fatalf("got %d samples kept, want the 3 within the window", got)
	}
}
