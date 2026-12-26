package silk

import (
	"math"
	"testing"
)

func TestWaveFollowsTheSine(t *testing.T) {
	for angle := -40.0; angle <= 40; angle += 0.01 {
		if got, want := wave(angle), math.Sin(angle); math.Abs(got-want) > 1e-5 {
			t.Fatalf("wave(%v): got %v, want %v", angle, got, want)
		}
	}
}

func BenchmarkRender(b *testing.B) {
	for b.Loop() {
		render(Look{Strength: 1, Calm: 0.5}, 1.6, stillSeconds)
	}
}
