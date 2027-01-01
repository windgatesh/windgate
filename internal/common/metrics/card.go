package metrics

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"time"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/core/format"
	"github.com/windgatesh/windgate/internal/core/sshx"
)

const (
	cardWidth   = unit.Dp(360)
	cardPad     = unit.Dp(12)
	cardGap     = unit.Dp(6)
	chartHeight = unit.Dp(84)
	meterHeight = unit.Dp(5)
	shownDisks  = 8
)

func (bar *Bar) card(gtx Context, ui *kit.Kit, item *item, metric metric, history History, x int) {
	width := gtx.Dp(cardWidth)
	left := min(0, bar.room-x-width-gtx.Dp(cardGap))
	macro := op.Record(gtx.Ops)
	body := op.Record(gtx.Ops)
	inside := gtx
	inside.Constraints = layout.Constraints{Max: image.Pt(width, math.MaxInt16)}
	dims := layout.UniformInset(cardPad).Layout(inside, func(gtx Context) Dimensions {
		gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, 0)
		return item.content(gtx, ui, metric, history)
	})
	content := body.Stop()
	gap := gtx.Dp(cardGap)

	above := op.Offset(image.Pt(left, -dims.Size.Y-gap)).Push(gtx.Ops)
	ui.SurfaceRect(gtx, image.Rectangle{Max: dims.Size}, gtx.Dp(ui.Th.RadiusSmall), ui.Th.Popup, true)
	reach := clip.Rect{Max: dims.Size.Add(image.Pt(0, gap))}.Push(gtx.Ops)
	event.Op(gtx.Ops, &item.over)
	content.Add(gtx.Ops)
	reach.Pop()
	above.Pop()
	op.Defer(gtx.Ops, macro.Stop())
}

func (item *item) content(gtx Context, ui *kit.Kit, metric metric, history History) Dimensions {
	th := ui.Th
	small := kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted}
	drawn := len(metric.chart.lines) > 0 && len(history.samples) >= 2
	alone := drawn && len(metric.chart.lines) == 1
	picked, aside := -1, ""

	if drawn && item.pointing {
		picked = history.nearest(item.at)
		aside = ago(history.samples[len(history.samples)-1].at.Sub(history.samples[picked].at))
	}

	if alone {
		aside = metric.chart.reading(history, picked, aside)
	}

	rows := []layout.FlexChild{
		layout.Rigid(func(gtx Context) Dimensions {
			return spread(gtx,
				func(gtx Context) Dimensions {
					return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Weight: font.SemiBold}, metric.title)
				},
				func(gtx Context) Dimensions { return ui.Label(gtx, small, aside) },
			)
		}),
		layout.Rigid(kit.Gap(8)),
	}

	if len(metric.disks) > 0 {
		for _, disk := range metric.disks[:min(len(metric.disks), shownDisks)] {
			rows = append(rows, layout.Rigid(func(gtx Context) Dimensions { return diskRow(gtx, ui, disk) }), layout.Rigid(kit.Gap(10)))
		}

		if more := len(metric.disks) - shownDisks; more > 0 {
			rows = append(rows, layout.Rigid(func(gtx Context) Dimensions { return ui.Label(gtx, small, fmt.Sprintf("%d more", more)) }), layout.Rigid(kit.Gap(8)))
		}
	}

	if drawn && len(metric.disks) > 0 {
		rows = append(rows, layout.Rigid(kit.Gap(6)))
	}

	if drawn {
		rows = append(rows,
			layout.Rigid(func(gtx Context) Dimensions { return item.plot(gtx, ui, metric.chart, history, picked) }),
			layout.Rigid(kit.Gap(8)),
		)

		shown := history.at(picked)
		named := metric.chart.lines

		if alone {
			named = nil
		}

		for _, line := range named {
			rows = append(rows, layout.Rigid(func(gtx Context) Dimensions { return legendRow(gtx, ui, line, metric.chart.format, shown) }), layout.Rigid(kit.Gap(3)))
		}
	}

	if len(metric.detail) > 0 && drawn {
		rows = append(rows, layout.Rigid(kit.Gap(6)))
	}

	for _, line := range metric.detail {
		rows = append(rows, layout.Rigid(func(gtx Context) Dimensions { return ui.Label(gtx, small, line) }))
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func (item *item) plot(gtx Context, ui *kit.Kit, chart chart, history History, picked int) Dimensions {
	th := ui.Th
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(chartHeight))
	width := float32(gtx.Dp(lineWidth))

	for _, share := range [...]float32{0, 0.5, 1} {
		y := int(share * float32(size.Y-1))
		kit.Rect(gtx, image.Rect(0, y, size.X, y+1), th.Raised(gridInk))
	}

	if picked >= 0 {
		x := int(history.place(picked) * float32(size.X-1))
		kit.Rect(gtx, image.Rect(x, 0, x+1, size.Y), th.Raised(markInk))
	}

	chart.draw(gtx, history, size, width)

	if picked >= 0 {
		item.marks(gtx, ui, chart, history, picked, size, width)
	}

	hit := clip.Rect{Max: size}.Push(gtx.Ops)
	event.Op(gtx.Ops, &item.at)
	hit.Pop()
	item.width = size.X

	faint := kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextFaint}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx Context) Dimensions { return Dimensions{Size: size} }),
		layout.Rigid(kit.Gap(4)),
		layout.Rigid(func(gtx Context) Dimensions {
			return spread(gtx,
				func(gtx Context) Dimensions {
					return ui.Label(gtx, faint, fmt.Sprintf("%d min ago", int(window.Minutes())))
				},
				func(gtx Context) Dimensions { return ui.Label(gtx, faint, "Top "+chart.format(chart.top)) },
			)
		}),
	)
}

func (item *item) marks(gtx Context, ui *kit.Kit, chart chart, history History, picked int, size image.Point, width float32) {
	radius, ring := gtx.Dp(markSize)/2, gtx.Dp(2)
	inner := image.Pt(size.X, size.Y-int(width))

	for _, line := range chart.lines {
		value := line.value(history.samples[picked])

		if value < 0 {
			continue
		}

		at := chart.point(history, picked, value, inner).Round().Add(image.Pt(0, int(width/2)))
		dot(gtx, at, radius+ring, ui.Th.Popup)
		dot(gtx, at, radius, line.color)
	}
}

func dot(gtx Context, at image.Point, radius int, tint color.NRGBA) {
	area := image.Rectangle{Min: at.Sub(image.Pt(radius, radius)), Max: at.Add(image.Pt(radius, radius))}
	paint.FillShape(gtx.Ops, tint, clip.Ellipse(area).Op(gtx.Ops))
}

func (chart chart) reading(history History, picked int, when string) string {
	value := chart.lines[0].value(history.at(picked))

	if value < 0 {
		return when
	}

	if when == "" {
		return chart.format(value)
	}

	return chart.format(value) + " · " + when
}

func legendRow(gtx Context, ui *kit.Kit, line line, show func(float64) string, shown sample) Dimensions {
	th := ui.Th
	value := "–"

	if known := line.value(shown); known >= 0 {
		value = show(known)
	}

	return spread(gtx,
		func(gtx Context) Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx Context) Dimensions {
					size := image.Pt(gtx.Dp(10), gtx.Dp(lineWidth))
					kit.RRect(gtx, image.Rectangle{Max: size}, size.Y/2, line.color)
					return Dimensions{Size: size}
				}),
				layout.Rigid(kit.Gap(8)),
				layout.Rigid(func(gtx Context) Dimensions {
					return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted}, line.name)
				}),
			)
		},
		func(gtx Context) Dimensions { return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall}, value) },
	)
}

func diskRow(gtx Context, ui *kit.Kit, disk sshx.Disk) Dimensions {
	th := ui.Th
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx Context) Dimensions {
			return spread(gtx,
				func(gtx Context) Dimensions { return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall}, disk.Mount) },
				func(gtx Context) Dimensions {
					free := format.Size(int64(disk.Free)) + " free of " + format.Size(int64(disk.Total))
					return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted}, free+" · "+percent(disk.Share()))
				},
			)
		}),
		layout.Rigid(kit.Gap(5)),
		layout.Rigid(func(gtx Context) Dimensions {
			return meter(gtx, ui, image.Pt(gtx.Constraints.Max.X, gtx.Dp(meterHeight)), disk.Share())
		}),
	)
}

func meter(gtx Context, ui *kit.Kit, size image.Point, share float64) Dimensions {
	tint := seriesColor(ui.Th, 0)

	if share >= fullDisk {
		tint = ui.Th.Danger
	}

	kit.RRect(gtx, image.Rectangle{Max: size}, size.Y/2, ui.Th.Raised(0.12))

	if filled := int(float64(size.X) * min(max(share, 0), 1)); filled > 0 {
		kit.RRect(gtx, image.Rect(0, 0, max(filled, size.Y), size.Y), size.Y/2, tint)
	}

	return Dimensions{Size: size}
}

func spread(gtx Context, left, right layout.Widget) Dimensions {
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, layout.Flexed(1, left), layout.Rigid(kit.Gap(10)), layout.Rigid(right))
}

func ago(passed time.Duration) string {
	if passed < time.Second {
		return "now"
	}

	if passed < time.Minute {
		return fmt.Sprintf("%d s ago", int(passed.Seconds()))
	}

	return fmt.Sprintf("%d min %d s ago", int(passed.Minutes()), int(passed.Seconds())%60)
}

func (item *item) read(gtx Context) {
	for {
		received, ok := gtx.Event(pointer.Filter{Target: &item.over, Kinds: pointer.Enter | pointer.Leave | pointer.Cancel})

		if !ok {
			break
		}

		if moved, ok := received.(pointer.Event); ok {
			item.over = moved.Kind == pointer.Enter
		}
	}

	for {
		received, ok := gtx.Event(pointer.Filter{Target: &item.at, Kinds: pointer.Enter | pointer.Move | pointer.Leave | pointer.Cancel})

		if !ok {
			return
		}

		if moved, ok := received.(pointer.Event); ok {
			item.pointing = moved.Kind == pointer.Enter || moved.Kind == pointer.Move
			item.at = moved.Position.X / float32(max(item.width, 1))
		}
	}
}
