package rdpx

import (
	"image"
	"sync"
)

const (
	maxSide     = 8192
	bytesPerPix = 4
	opaque      = 0xff
)

type Screen struct {
	mu      sync.Mutex
	img     *image.RGBA
	dirty   []image.Rectangle
	version uint64
}

const maxDirty = 64

func newScreen(width, height int) *Screen {
	screen := &Screen{}
	screen.resize(width, height)
	return screen
}

func validSize(width, height int) bool {
	return width > 0 && height > 0 && width <= maxSide && height <= maxSide
}

func (screen *Screen) Size() image.Point {
	screen.mu.Lock()
	defer screen.mu.Unlock()

	return screen.img.Rect.Size()
}

func (screen *Screen) Version() uint64 {
	screen.mu.Lock()
	defer screen.mu.Unlock()

	return screen.version
}

func (screen *Screen) Changes(visit func(img *image.RGBA, dirty []image.Rectangle)) {
	screen.mu.Lock()
	defer screen.mu.Unlock()

	visit(screen.img, screen.dirty)
	screen.dirty = screen.dirty[:0]
}

func (screen *Screen) resize(width, height int) {
	if !validSize(width, height) {
		return
	}

	screen.mu.Lock()
	defer screen.mu.Unlock()

	if screen.img != nil && screen.img.Rect.Dx() == width && screen.img.Rect.Dy() == height {
		return
	}

	screen.img = newCanvas(width, height)
	screen.dirty = append(screen.dirty[:0], screen.img.Rect)
	screen.version++
}

func newCanvas(width, height int) *image.RGBA {
	canvas := image.NewRGBA(image.Rect(0, 0, width, height))

	for index := bytesPerPix - 1; index < len(canvas.Pix); index += bytesPerPix {
		canvas.Pix[index] = opaque
	}

	return canvas
}

func (screen *Screen) mark(area image.Rectangle) {
	area = area.Intersect(screen.img.Rect)

	if area.Empty() {
		return
	}

	screen.version++

	if len(screen.dirty) < maxDirty {
		screen.dirty = append(screen.dirty, area)
		return
	}

	for _, other := range screen.dirty {
		area = area.Union(other)
	}

	screen.dirty = append(screen.dirty[:0], area)
}

func (screen *Screen) draw(area image.Rectangle, pixels []byte) {
	screen.mu.Lock()
	defer screen.mu.Unlock()

	copyOpaque(screen.img, area, pixels)
	screen.mark(area)
}

func (screen *Screen) present(source *image.RGBA, area image.Rectangle, at image.Point) {
	screen.mu.Lock()
	defer screen.mu.Unlock()

	target := area.Add(at).Intersect(screen.img.Rect)

	if target.Empty() {
		return
	}

	blit(screen.img, target, source, target.Min.Sub(at))
	screen.mark(target)
}

func copyOpaque(target *image.RGBA, area image.Rectangle, pixels []byte) {
	stride := area.Dx() * bytesPerPix

	if area.Empty() || len(pixels) < stride*area.Dy() {
		return
	}

	visible := area.Intersect(target.Rect)

	for y := visible.Min.Y; y < visible.Max.Y; y++ {
		from := (y-area.Min.Y)*stride + (visible.Min.X-area.Min.X)*bytesPerPix
		source := pixels[from : from+visible.Dx()*bytesPerPix]
		row := target.Pix[target.PixOffset(visible.Min.X, y):]
		copy(row, source)

		for index := bytesPerPix - 1; index < len(source); index += bytesPerPix {
			row[index] = opaque
		}
	}
}

func blit(target *image.RGBA, area image.Rectangle, source *image.RGBA, from image.Point) {
	visible := area.Intersect(target.Rect)
	from = from.Add(visible.Min.Sub(area.Min))
	region := visible.Sub(visible.Min).Add(from).Intersect(source.Rect)

	if region.Empty() {
		return
	}

	visible = region.Sub(from).Add(visible.Min)
	width := visible.Dx() * bytesPerPix
	first, last, step := 0, visible.Dy(), 1

	if target == source && visible.Min.Y > region.Min.Y {
		first, last, step = visible.Dy()-1, -1, -1
	}

	for y := first; y != last; y += step {
		to := target.PixOffset(visible.Min.X, visible.Min.Y+y)
		at := source.PixOffset(region.Min.X, region.Min.Y+y)
		copy(target.Pix[to:to+width], source.Pix[at:at+width])
	}
}
