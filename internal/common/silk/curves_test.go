package silk

import (
	"image/color"
	"math"
	"testing"
)

func TestCurvesFollowTheRealOnes(t *testing.T) {
	for angle := -40.0; angle <= 40; angle += 0.01 {
		if got, want := wave(angle), math.Sin(angle); math.Abs(got-want) > 1e-5 {
			t.Fatalf("wave(%v): got %v, want %v", angle, got, want)
		}
	}

	for at := 0.0; at < fadeReach; at += 0.003 {
		if got, want := fades.at(at), math.Exp(-at); math.Abs(got-want) > 1e-4 {
			t.Fatalf("fade at %v: got %v, want %v", at, got, want)
		}
	}
}

func BenchmarkRender(b *testing.B) {
	for b.Loop() {
		render(Look{Dye: Dye{Base: color.NRGBA{R: 10, G: 10, B: 10, A: opaque}}, Open: 1, Strength: 1}, 1.6, stillSeconds)
	}
}
