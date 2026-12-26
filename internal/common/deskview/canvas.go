package deskview

import (
	"image"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"github.com/casvisor/gordp"

	"github.com/windgatesh/windgate/internal/core/rdpx"
)

type tile struct {
	img *image.RGBA
	op  paint.ImageOp
}

type canvas struct {
	size  image.Point
	side  int
	tiles map[image.Point]*tile
}

func (canvas *canvas) paint(gtx layout.Context, screen *rdpx.Screen, place placement) {
	side := tileSize
	filter := paint.FilterNearest

	if place.scale != 1 {
		side = max(place.screen.X, place.screen.Y)
		filter = paint.FilterLinear
	}

	screen.Changes(func(img *image.RGBA, dirty []image.Rectangle) { canvas.update(img, dirty, side, filter) })

	defer op.Offset(place.offset).Push(gtx.Ops).Pop()

	if place.scale != 1 {
		defer op.Affine(f32.AffineId().Scale(f32.Point{}, f32.Pt(place.scale, place.scale))).Push(gtx.Ops).Pop()
	}

	for at, tile := range canvas.tiles {
		moved := op.Offset(at.Mul(canvas.side)).Push(gtx.Ops)
		area := clip.Rect{Max: tile.img.Rect.Size()}.Push(gtx.Ops)
		tile.op.Add(gtx.Ops)
		paint.PaintOp{}.Add(gtx.Ops)
		area.Pop()
		moved.Pop()
	}
}

func (canvas *canvas) update(img *image.RGBA, dirty []image.Rectangle, side int, filter paint.ImageFilter) {
	size := img.Rect.Size()

	if canvas.tiles == nil || canvas.size != size || canvas.side != side {
		canvas.size, canvas.side, canvas.tiles = size, side, map[image.Point]*tile{}
		dirty = []image.Rectangle{img.Rect}
	}

	fresh := map[image.Point]struct{}{}

	for _, area := range dirty {
		for y := area.Min.Y / side; y*side < area.Max.Y; y++ {
			for x := area.Min.X / side; x*side < area.Max.X; x++ {
				fresh[image.Pt(x, y)] = struct{}{}
			}
		}
	}

	for at := range fresh {
		canvas.upload(img, at, filter)
	}
}

func (canvas *canvas) upload(img *image.RGBA, at image.Point, filter paint.ImageFilter) {
	area := image.Rectangle{Max: image.Pt(canvas.side, canvas.side)}.Add(at.Mul(canvas.side)).Intersect(img.Rect)
	current := canvas.tiles[at]

	if current == nil {
		current = &tile{img: image.NewRGBA(image.Rectangle{Max: area.Size()})}
		canvas.tiles[at] = current
	}

	width := area.Dx() * 4

	for y := range area.Dy() {
		from := img.PixOffset(area.Min.X, area.Min.Y+y)
		copy(current.img.Pix[y*current.img.Stride:][:width], img.Pix[from:from+width])
	}

	current.op = paint.NewImageOp(current.img)
	current.op.Filter = filter
}

type cursorImage struct {
	from *gordp.Pointer
	op   paint.ImageOp
}

func (view *View) paintPointer(gtx layout.Context) {
	shape := view.conn.Pointer()

	if !view.live || shape == nil || shape.Default {
		pointer.CursorDefault.Add(gtx.Ops)
		return
	}

	pointer.CursorNone.Add(gtx.Ops)

	if shape.Hidden || !view.inside || len(shape.RGBA) < shape.Width*shape.Height*4 || shape.Width == 0 {
		return
	}

	if view.cursor.from != shape {
		view.cursor = cursorImage{from: shape, op: paint.NewImageOp(&image.NRGBA{Pix: shape.RGBA, Stride: shape.Width * 4, Rect: image.Rect(0, 0, shape.Width, shape.Height)})}
	}

	defer op.Offset(view.at.Round().Sub(image.Pt(shape.HotX, shape.HotY))).Push(gtx.Ops).Pop()
	defer clip.Rect{Max: image.Pt(shape.Width, shape.Height)}.Push(gtx.Ops).Pop()
	view.cursor.op.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
}
