package rdpx

import (
	"image"
	"image/color"
	"testing"
)

func numbered(width, height int) *image.RGBA {
	img := newCanvas(width, height)

	for y := range height {
		for x := range width {
			img.SetRGBA(x, y, color.RGBA{R: uint8(x), G: uint8(y), A: opaque})
		}
	}

	return img
}

func TestBlitCopiesOverlappingRows(t *testing.T) {
	for name, shift := range map[string]image.Point{"down": {X: 1, Y: 1}, "up": {X: -1, Y: -1}, "right": {X: 1}} {
		img, want := numbered(8, 8), numbered(8, 8)
		area := image.Rect(2, 2, 6, 6)
		blit(img, area.Add(shift), img, area.Min)

		for y := area.Min.Y; y < area.Max.Y; y++ {
			for x := area.Min.X; x < area.Max.X; x++ {
				if got := img.RGBAAt(x+shift.X, y+shift.Y); got != want.RGBAAt(x, y) {
					t.Fatalf("%s: got %v at %d,%d, want %v", name, got, x, y, want.RGBAAt(x, y))
				}
			}
		}
	}
}

func TestDrawOutsideTheScreenIsClipped(t *testing.T) {
	screen := newScreen(10, 10)
	screen.Changes(func(*image.RGBA, []image.Rectangle) {})
	pixels := make([]byte, 4*4*bytesPerPix)

	for index := range pixels {
		pixels[index] = 9
	}

	screen.draw(image.Rect(-2, -2, 2, 2), pixels)
	screen.draw(image.Rect(8, 8, 12, 12), pixels)
	screen.draw(image.Rect(0, 0, 40, 40), pixels)
	screen.Changes(func(img *image.RGBA, dirty []image.Rectangle) {
		if len(dirty) != 3 && len(dirty) != 2 {
			t.Fatalf("got %v dirty areas", dirty)
		}

		if got := img.RGBAAt(9, 9); got != (color.RGBA{9, 9, 9, opaque}) {
			t.Fatalf("got %v, want an opaque pixel", got)
		}
	})
}

func TestManyChangesMergeWithoutLosingAny(t *testing.T) {
	screen := newScreen(400, 10)
	screen.Changes(func(*image.RGBA, []image.Rectangle) {})

	for x := range maxDirty * 3 {
		screen.draw(image.Rect(x, 0, x+1, 1), make([]byte, bytesPerPix))
	}

	screen.Changes(func(_ *image.RGBA, dirty []image.Rectangle) {
		var all image.Rectangle

		for _, area := range dirty {
			all = all.Union(area)
		}

		if len(dirty) > maxDirty || all != image.Rect(0, 0, maxDirty*3, 1) {
			t.Fatalf("got %d areas covering %v", len(dirty), all)
		}
	})
}

func TestSurfaceReachesTheScreenWhenTheFrameEnds(t *testing.T) {
	screen := newScreen(20, 20)
	frames := 0
	surfaces := newSurfaces(screen, func() { frames++ })
	surfaces.CreateSurface(1, 8, 8)
	surfaces.MapSurfaceToOutput(1, 5, 6)
	surfaces.SolidFill(1, [4]byte{1, 2, 3, 0}, []image.Rectangle{image.Rect(0, 0, 100, 100)})
	transparent := []byte{7, 7, 7, 0, 8, 8, 8, opaque}
	surfaces.Bitmap(1, image.Rect(0, 0, 2, 1), transparent)
	surfaces.SurfaceToCache(1, image.Rect(1, 0, 2, 1), 4)
	surfaces.CacheToSurface(4, 1, []image.Point{{X: 7, Y: 7}, {X: 50, Y: 50}})
	surfaces.EndFrame(1)

	want := map[image.Point]color.RGBA{
		{X: 5, Y: 6}:   {1, 2, 3, opaque},
		{X: 6, Y: 6}:   {8, 8, 8, opaque},
		{X: 12, Y: 13}: {8, 8, 8, opaque},
		{X: 13, Y: 13}: {0, 0, 0, opaque},
	}
	screen.Changes(func(img *image.RGBA, _ []image.Rectangle) {
		for at, tint := range want {
			if got := img.RGBAAt(at.X, at.Y); got != tint {
				t.Errorf("got %v at %v, want %v", got, at, tint)
			}
		}
	})

	if frames != 1 {
		t.Fatalf("got %d frames, want 1", frames)
	}
}

func TestUnknownSurfacesAreIgnored(t *testing.T) {
	surfaces := newSurfaces(newScreen(4, 4), func() {})
	surfaces.CreateSurface(1, 1<<20, 1<<20)
	surfaces.Bitmap(1, image.Rect(0, 0, 1, 1), []byte{1, 1, 1, opaque})
	surfaces.SurfaceToSurface(1, 2, image.Rect(0, 0, 1, 1), []image.Point{{}})
	surfaces.DrawGlyph(3, 1, image.Rect(0, 0, 1, 1))
	surfaces.MapSurfaceToOutput(9, 0, 0)
	surfaces.EndFrame(1)

	if len(surfaces.list) != 0 {
		t.Fatalf("got %d surfaces, want 0", len(surfaces.list))
	}
}

func TestFitSizeStaysWithinTheProtocol(t *testing.T) {
	for given, want := range map[image.Point]image.Point{
		{X: 1281, Y: 801}:   {X: 1280, Y: 801},
		{X: 10, Y: 10}:      {X: 200, Y: 200},
		{X: 9001, Y: 20000}: {X: 8192, Y: 8192},
	} {
		if got := FitSize(given); got != want {
			t.Errorf("got %v for %v, want %v", got, given, want)
		}
	}
}
