package kit

import (
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
)

func animate(motion *Anim, start time.Time, from, until time.Duration, target float32, seen func(float32)) {
	for at := from; at <= until; at += 5 * time.Millisecond {
		seen(motion.Animate(layout.Context{Ops: new(op.Ops), Now: start.Add(at)}, target, Slow))
	}
}

func TestInterruptedMotionKeepsItsSpeed(t *testing.T) {
	start := time.Unix(100, 0)
	motion := &Anim{}
	motion.Set(0)
	var values []float32
	record := func(value float32) { values = append(values, value) }
	animate(motion, start, 0, 60*time.Millisecond, 300, record)
	before := values[len(values)-1] - values[len(values)-2]
	turn := len(values)
	animate(motion, start, 65*time.Millisecond, 600*time.Millisecond, 0, record)

	if after := values[turn+1] - values[turn]; after <= 0 || after > before {
		t.Fatalf("got a step of %v after turning, want it slowing down from %v", after, before)
	}

	if last := values[len(values)-1]; last != 0 {
		t.Fatalf("got %v at rest, want 0", last)
	}
}

func TestMotionNeverOvershoots(t *testing.T) {
	start := time.Unix(100, 0)

	for _, second := range []float32{0, 40, 120, 300, 900} {
		motion := &Anim{}
		motion.Set(0)
		animate(motion, start, 0, 80*time.Millisecond, 300, func(float32) {})
		from := motion.Value(start.Add(80 * time.Millisecond))
		animate(motion, start, 85*time.Millisecond, 700*time.Millisecond, second, func(value float32) {
			if value > max(from, second, 300) || value < min(from, second) {
				t.Fatalf("got %v between %v and %v", value, from, second)
			}
		})
	}
}
