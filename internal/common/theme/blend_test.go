package theme

import (
	"image/color"
	"testing"
)

func TestEveryThemeKeepsOneBackground(t *testing.T) {
	for _, name := range Names {
		built := New(name)

		for part, tint := range map[string]color.NRGBA{"sheet": built.Sheet, "panel": built.Panel, "terminal": built.Background} {
			if tint != built.Window {
				t.Errorf("%s: got %v behind the %s, want the window's %v", name, tint, part, built.Window)
			}
		}
	}
}

func TestBlendGoesFromOneThemeToTheOther(t *testing.T) {
	from, to := New(Midnight), Build(Paper, Options{Density: DensityCompact})
	half := Blend(from, to, 0.5)

	if half.Window.R <= from.Window.R || half.Window.R >= to.Window.R {
		t.Fatalf("got %v halfway, want it between %v and %v", half.Window, from.Window, to.Window)
	}

	if half.RowHeight <= to.RowHeight || half.RowHeight >= from.RowHeight {
		t.Fatalf("got rows of %v halfway, want them between %v and %v", half.RowHeight, to.RowHeight, from.RowHeight)
	}

	if from.Window != New(Midnight).Window || Blend(from, to, 1) != to {
		t.Fatal("blending must not change the themes it starts from")
	}
}
