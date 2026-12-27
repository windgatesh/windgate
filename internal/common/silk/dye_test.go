package silk

import (
	"image/color"
	"testing"
)

func TestSweepEndsOnTheNewColors(t *testing.T) {
	former := Dye{Base: color.NRGBA{R: 10, G: 10, B: 10, A: opaque}, Deep: color.NRGBA{R: 130, G: 130, B: 140, A: opaque}}
	fresh := Dye{Base: color.NRGBA{R: 240, G: 236, B: 230, A: opaque}, Deep: color.NRGBA{R: 200, G: 100, B: 90, A: opaque}}

	for _, aspect := range []float64{1.3, 1.6, 2.4} {
		from := render(Look{Dye: former, Open: 1, Strength: 1, Low: 1}, aspect, stillSeconds)
		to := render(Look{Dye: fresh, Open: 1, Strength: 1, Low: 1}, aspect, stillSeconds)
		look := Look{Dye: fresh, Former: former, Open: 1, Strength: 1, Low: 1}

		if got := render(look, aspect, stillSeconds); string(got.Pix) != string(from.Pix) {
			t.Errorf("aspect %v: the sweep starts with new colors", aspect)
		}

		look.Swept = 1

		if got := render(look, aspect, stillSeconds); string(got.Pix) != string(to.Pix) {
			t.Errorf("aspect %v: the sweep ends with old colors", aspect)
		}
	}
}
