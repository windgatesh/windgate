package kit

import (
	"image"
	"math"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"

	"github.com/windgatesh/windgate/internal/core/privacy"
)

const (
	blurCopies  = 56
	blurSpread  = 0.23
	blurInk     = 1.3
	blurFalloff = 0.65
	goldenTurn  = 2.39996
)

var blurOffsets = func() (offsets [blurCopies]f32.Point) {
	for index := range offsets {
		share := (float64(index) + 0.5) / blurCopies
		reach := math.Pow(share, blurFalloff)
		turn := float64(index) * goldenTurn
		offsets[index] = f32.Pt(float32(reach*math.Cos(turn)), float32(reach*math.Sin(turn)))
	}

	return offsets
}()

func Blur(gtx Context, reach float32, draw func(gtx Context, ink float32)) {
	macro := op.Record(gtx.Ops)
	draw(gtx, blurInk/blurCopies)
	call := macro.Stop()

	for _, offset := range blurOffsets {
		moved := op.Affine(f32.Affine2D{}.Offset(offset.Mul(reach))).Push(gtx.Ops)
		call.Add(gtx.Ops)
		moved.Pop()
	}
}

func (ui *Kit) blurredLabel(gtx Context, style TextStyle, face font.Font, value string, spans []privacy.Span) Dimensions {
	areas := ui.textAreas(gtx, style, face, value, spans)
	macro := op.Record(gtx.Ops)
	dims := ui.drawLabel(gtx, style, face, value)
	sharp := macro.Stop()

	around := clip.Outline{Path: Around(gtx, dims.Size, areas)}.Op().Push(gtx.Ops)
	sharp.Add(gtx.Ops)
	around.Pop()

	Blur(gtx, float32(gtx.Sp(style.Size))*blurSpread, func(gtx Context, ink float32) {
		faint := style
		faint.Color = Fade(style.Color, ink)
		macro := op.Record(gtx.Ops)
		ui.drawLabel(gtx, faint, face, value)
		call := macro.Stop()

		for _, area := range areas {
			inside := clip.Rect(area).Push(gtx.Ops)
			call.Add(gtx.Ops)
			inside.Pop()
		}
	})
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
