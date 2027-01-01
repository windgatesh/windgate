package kit

import (
	"image"
	"image/color"
	"math"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"

	"github.com/windgatesh/windgate/internal/core/privacy"
)

const (
	coverWidth  = 176
	coverHeight = 40
	coverInk    = 0.85
	coverTints  = 32
)

type smudge struct {
	x, y, wide, tall, ink float64
}

var smudges = []smudge{
	{x: 0.10, y: 0.49, wide: 8.0, tall: 8.5, ink: 0.70},
	{x: 0.19, y: 0.52, wide: 9.0, tall: 8.0, ink: 0.55},
	{x: 0.33, y: 0.48, wide: 13.0, tall: 8.0, ink: 0.62},
	{x: 0.42, y: 0.53, wide: 8.0, tall: 8.5, ink: 0.45},
	{x: 0.55, y: 0.50, wide: 14.0, tall: 7.5, ink: 0.60},
	{x: 0.66, y: 0.47, wide: 7.5, tall: 8.5, ink: 0.55},
	{x: 0.76, y: 0.52, wide: 12.0, tall: 8.0, ink: 0.55},
	{x: 0.89, y: 0.50, wide: 8.0, tall: 8.0, ink: 0.68},
}

var coverShade = func() (shade [coverWidth * coverHeight]float64) {
	for index := range shade {
		column, row := float64(index%coverWidth)+0.5, float64(index/coverWidth)+0.5
		clear := 1.0

		for _, smudge := range smudges {
			across := (column - smudge.x*coverWidth) / smudge.wide
			down := (row - smudge.y*coverHeight) / smudge.tall
			clear *= 1 - smudge.ink*math.Exp(-(across*across+down*down)/2)
		}

		shade[index] = 1 - clear
	}

	return shade
}()

func (ui *Kit) Cover(gtx Context, area image.Rectangle, ink color.NRGBA) {
	scale := f32.Pt(float32(area.Dx())/coverWidth, float32(area.Dy())/coverHeight)
	defer op.Affine(f32.AffineId().Scale(f32.Point{}, scale).Offset(layout.FPt(area.Min))).Push(gtx.Ops).Pop()
	defer paint.PushOpacity(gtx.Ops, float32(ink.A)/0xff).Pop()
	defer clip.Rect{Max: image.Pt(coverWidth, coverHeight)}.Push(gtx.Ops).Pop()
	ui.coverImage(ink).Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
}

func (ui *Kit) coverImage(ink color.NRGBA) paint.ImageOp {
	ink.A = 0xff

	if ready, ok := ui.covers[ink]; ok {
		return ready
	}

	if ui.covers == nil || len(ui.covers) >= coverTints {
		ui.covers = map[color.NRGBA]paint.ImageOp{}
	}

	drawn := image.NewNRGBA(image.Rect(0, 0, coverWidth, coverHeight))

	for index, shade := range coverShade {
		tint := ink
		tint.A = uint8(0xff * coverInk * shade)
		drawn.SetNRGBA(index%coverWidth, index/coverWidth, tint)
	}

	ui.covers[ink] = paint.NewImageOp(drawn)
	return ui.covers[ink]
}

func (ui *Kit) coveredLabel(gtx Context, style TextStyle, face font.Font, value string, spans []privacy.Span) Dimensions {
	areas := ui.textAreas(gtx, style, face, value, spans)
	macro := op.Record(gtx.Ops)
	dims := ui.drawLabel(gtx, style, face, value)
	call := macro.Stop()

	around := clip.Outline{Path: Around(gtx, dims.Size, areas)}.Op().Push(gtx.Ops)
	call.Add(gtx.Ops)
	around.Pop()

	for _, area := range areas {
		ui.Cover(gtx, area, style.Color)
	}

	return dims
}

func (ui *Kit) textAreas(gtx Context, style TextStyle, face font.Font, value string, spans []privacy.Span) []image.Rectangle {
	var measure widget.Selectable
	measure.MaxLines, measure.Alignment = style.MaxLines, style.Align
	measure.SetText(value)

	macro := op.Record(gtx.Ops)
	measure.Layout(gtx.Disabled(), ui.Shaper, face, style.Size, op.CallOp{}, op.CallOp{})
	macro.Stop()

	var areas []image.Rectangle
	var regions []widget.Region

	for _, span := range spans {
		regions = measure.Regions(span.Start, span.End, regions[:0])

		for _, region := range regions {
			areas = append(areas, region.Bounds)
		}
	}

	return areas
}

func Around(gtx Context, size image.Point, holes []image.Rectangle) clip.PathSpec {
	var path clip.Path
	path.Begin(gtx.Ops)
	bounds := image.Rectangle{Max: size}.Inset(-size.Y)
	path.MoveTo(f32.Pt(float32(bounds.Min.X), float32(bounds.Min.Y)))
	path.LineTo(f32.Pt(float32(bounds.Max.X), float32(bounds.Min.Y)))
	path.LineTo(f32.Pt(float32(bounds.Max.X), float32(bounds.Max.Y)))
	path.LineTo(f32.Pt(float32(bounds.Min.X), float32(bounds.Max.Y)))
	path.Close()

	for _, hole := range holes {
		path.MoveTo(f32.Pt(float32(hole.Min.X), float32(hole.Min.Y)))
		path.LineTo(f32.Pt(float32(hole.Min.X), float32(hole.Max.Y)))
		path.LineTo(f32.Pt(float32(hole.Max.X), float32(hole.Max.Y)))
		path.LineTo(f32.Pt(float32(hole.Max.X), float32(hole.Min.Y)))
		path.Close()
	}

	return path.End()
}

func (ui *Kit) drawLabel(gtx Context, style TextStyle, face font.Font, value string) Dimensions {
	macro := op.Record(gtx.Ops)
	paint.ColorOp{Color: style.Color}.Add(gtx.Ops)
	call := macro.Stop()
	return widget.Label{MaxLines: style.MaxLines, Alignment: style.Align}.Layout(gtx, ui.Shaper, face, style.Size, value, call)
}
