package metrics

import (
	"image"
	"image/color"
	"math"

	"gioui.org/f32"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/common/theme"
)

const (
	lineWidth  = unit.Dp(2)
	sparkWidth = 1.5
	fillInk    = 0.05
	gridInk    = 0.09
	markInk    = 0.35
	markSize   = 8
	fullDisk   = 0.85
)

var (
	darkSeries  = [...]color.NRGBA{rgb(0x338ced), rgb(0xe76624), rgb(0x00a888)}
	lightSeries = [...]color.NRGBA{rgb(0x257de0), rgb(0xf47230), rgb(0x00b894)}
)

type line struct {
	name  string
	color color.NRGBA
	value func(sample) float64
}

type chart struct {
	lines  []line
	top    float64
	format func(float64) string
}

func rgb(hex uint32) color.NRGBA {
	return color.NRGBA{R: uint8(hex >> 16), G: uint8(hex >> 8), B: uint8(hex), A: 0xff}
}

func seriesColor(th *theme.Theme, index int) color.NRGBA {
	if th.Dark {
		return darkSeries[index]
	}

	return lightSeries[index]
}

func niceTop(peak, unit float64) float64 {
	if peak <= unit {
		return unit
	}

	for scale := unit; ; scale *= 10 {
		for _, step := range [...]float64{1, 2, 5} {
			if peak <= scale*step {
				return scale * step
			}
		}
	}
}

func niceBytes(peak float64) float64 {
	const kilo = 1024
	scale := float64(kilo)

	for peak > scale*kilo && !math.IsInf(peak, 0) {
		scale *= kilo
	}

	if top := niceTop(peak, scale); top < 1000*scale {
		return top
	}

	return scale * kilo
}

func (chart chart) runs(history History, line line, size image.Point) [][]f32.Point {
	var runs [][]f32.Point
	var run []f32.Point

	for index, sample := range history.samples {
		value := line.value(sample)

		if gap := index > 0 && sample.at.Sub(history.samples[index-1].at) > gapAfter; gap || value < 0 {
			runs, run = append(runs, run), nil
		}

		if value >= 0 {
			run = append(run, chart.point(history, index, value, size))
		}
	}

	return append(runs, run)
}

func (chart chart) point(history History, index int, value float64, size image.Point) f32.Point {
	share := float32(min(value/chart.top, 1))
	return f32.Pt(history.place(index)*float32(size.X), (1-share)*float32(size.Y))
}

func (chart chart) draw(gtx Context, history History, size image.Point, width float32) {
	inset := width / 2
	inner := image.Pt(size.X, size.Y-int(2*inset))
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()

	for _, line := range chart.lines {
		for _, run := range chart.runs(history, line, inner) {
			if len(run) < 2 {
				continue
			}

			for index := range run {
				run[index].Y += inset
			}

			if len(chart.lines) == 1 {
				paint.FillShape(gtx.Ops, kit.Fade(line.color, fillInk), clip.Outline{Path: under(gtx, run, float32(size.Y))}.Op())
			}

			paint.FillShape(gtx.Ops, line.color, clip.Stroke{Path: along(gtx, run), Width: width}.Op())
		}
	}
}

func along(gtx Context, run []f32.Point) clip.PathSpec {
	var path clip.Path
	path.Begin(gtx.Ops)
	path.MoveTo(run[0])

	for _, point := range run[1:] {
		path.LineTo(point)
	}

	return path.End()
}

func under(gtx Context, run []f32.Point, floor float32) clip.PathSpec {
	var path clip.Path
	path.Begin(gtx.Ops)
	path.MoveTo(f32.Pt(run[0].X, floor))

	for _, point := range run {
		path.LineTo(point)
	}

	path.LineTo(f32.Pt(run[len(run)-1].X, floor))
	path.Close()
	return path.End()
}
