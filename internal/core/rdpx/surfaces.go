package rdpx

import (
	"image"

	"github.com/casvisor/gordp"
)

const (
	maxSurfaces = 256
	maxCached   = 25600
	maxGlyphs   = 4096
)

var _ gordp.GFXHandler = (*surfaces)(nil)

type surface struct {
	img    *image.RGBA
	at     image.Point
	mapped bool
	dirty  image.Rectangle
}

type surfaces struct {
	screen  *Screen
	list    map[uint16]*surface
	cached  map[uint16]*image.RGBA
	glyphs  map[uint16]*image.RGBA
	onFrame func()
}

func newSurfaces(screen *Screen, onFrame func()) *surfaces {
	return &surfaces{
		screen:  screen,
		list:    map[uint16]*surface{},
		cached:  map[uint16]*image.RGBA{},
		glyphs:  map[uint16]*image.RGBA{},
		onFrame: onFrame,
	}
}

func (surfaces *surfaces) ResetGraphics(width, height int) {
	surfaces.screen.resize(width, height)
}

func (surfaces *surfaces) CreateSurface(id uint16, width, height int) {
	if !validSize(width, height) || len(surfaces.list) >= maxSurfaces {
		return
	}

	surfaces.list[id] = &surface{img: newCanvas(width, height)}
}

func (surfaces *surfaces) DeleteSurface(id uint16) {
	delete(surfaces.list, id)
}

func (surfaces *surfaces) MapSurfaceToOutput(id uint16, x, y int) {
	target, ok := surfaces.list[id]

	if !ok {
		return
	}

	target.at, target.mapped = image.Pt(x, y), true
	target.touch(target.img.Rect)
}

func (surface *surface) touch(area image.Rectangle) {
	surface.dirty = surface.dirty.Union(area.Intersect(surface.img.Rect))
}

func (surfaces *surfaces) StartFrame(uint32) {}

func (surfaces *surfaces) EndFrame(uint32) {
	for _, target := range surfaces.list {
		if !target.mapped || target.dirty.Empty() {
			continue
		}

		surfaces.screen.present(target.img, target.dirty, target.at)
		target.dirty = image.Rectangle{}
	}

	surfaces.onFrame()
}

func (surfaces *surfaces) SolidFill(id uint16, tint [4]byte, areas []image.Rectangle) {
	target, ok := surfaces.list[id]

	if !ok {
		return
	}

	for _, area := range areas {
		area = area.Intersect(target.img.Rect)

		for y := area.Min.Y; y < area.Max.Y; y++ {
			row := target.img.Pix[target.img.PixOffset(area.Min.X, y):][:area.Dx()*bytesPerPix]

			for index := 0; index < len(row); index += bytesPerPix {
				copy(row[index:], []byte{tint[0], tint[1], tint[2], opaque})
			}
		}

		target.touch(area)
	}
}

func (surfaces *surfaces) SurfaceToSurface(from, to uint16, area image.Rectangle, points []image.Point) {
	source, ok := surfaces.list[from]

	if !ok {
		return
	}

	target, ok := surfaces.list[to]

	if !ok {
		return
	}

	area = area.Intersect(source.img.Rect)
	copied := cut(source.img, area)

	for _, point := range points {
		target.paste(copied, point)
	}
}

func cut(source *image.RGBA, area image.Rectangle) *image.RGBA {
	area = area.Intersect(source.Rect)
	copied := image.NewRGBA(image.Rectangle{Max: area.Size()})
	blit(copied, copied.Rect, source, area.Min)
	return copied
}

func (surface *surface) paste(source *image.RGBA, at image.Point) {
	area := source.Rect.Add(at)
	blit(surface.img, area, source, image.Point{})
	surface.touch(area)
}

func (surfaces *surfaces) SurfaceToCache(id uint16, area image.Rectangle, slot uint16) {
	source, ok := surfaces.list[id]

	if !ok || int(slot) > maxCached {
		return
	}

	surfaces.cached[slot] = cut(source.img, area)
}

func (surfaces *surfaces) CacheToSurface(slot uint16, id uint16, points []image.Point) {
	source, ok := surfaces.cached[slot]

	if !ok {
		return
	}

	target, ok := surfaces.list[id]

	if !ok {
		return
	}

	for _, point := range points {
		target.paste(source, point)
	}
}

func (surfaces *surfaces) EvictCache(slot uint16) {
	delete(surfaces.cached, slot)
}

func (surfaces *surfaces) Bitmap(id uint16, area image.Rectangle, pixels []byte) {
	target, ok := surfaces.list[id]

	if !ok || len(pixels) < area.Dx()*area.Dy()*bytesPerPix {
		return
	}

	visible := area.Intersect(target.img.Rect)

	for y := visible.Min.Y; y < visible.Max.Y; y++ {
		for x := visible.Min.X; x < visible.Max.X; x++ {
			from := ((y-area.Min.Y)*area.Dx() + x - area.Min.X) * bytesPerPix

			if pixels[from+bytesPerPix-1] == 0 {
				continue
			}

			to := target.img.PixOffset(x, y)
			copy(target.img.Pix[to:to+bytesPerPix-1], pixels[from:])
		}
	}

	target.touch(visible)
}

func (surfaces *surfaces) StoreGlyph(index uint16, id uint16, area image.Rectangle) {
	source, ok := surfaces.list[id]

	if !ok || int(index) >= maxGlyphs {
		return
	}

	surfaces.glyphs[index] = cut(source.img, area)
}

func (surfaces *surfaces) DrawGlyph(index uint16, id uint16, area image.Rectangle) {
	glyph, ok := surfaces.glyphs[index]

	if !ok {
		return
	}

	target, ok := surfaces.list[id]

	if !ok {
		return
	}

	copyOpaque(target.img, area, glyph.Pix)
	target.touch(area)
}
