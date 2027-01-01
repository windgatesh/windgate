package metrics

import (
	"cmp"
	"fmt"
	"image"
	"image/color"
	"slices"
	"time"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/windgatesh/windgate/internal/common/icons"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/common/theme"
	"github.com/windgatesh/windgate/internal/core/format"
	"github.com/windgatesh/windgate/internal/core/sshx"
)

type (
	Context    = layout.Context
	Dimensions = layout.Dimensions
)

const (
	Height      = unit.Dp(30)
	barLeft     = unit.Dp(10)
	sparkRoom   = unit.Dp(44)
	sparkHeight = unit.Dp(14)
	meterRoom   = unit.Dp(38)
)

type Bar struct {
	Lead  layout.Widget
	Tail  layout.Widget
	items []item
	room  int
}

type item struct {
	row      widget.Clickable
	over     bool
	pointing bool
	at       float32
	width    int
}

func (bar *Bar) Items() int {
	return len(bar.items)
}

func (bar *Bar) Reset() {
	bar.items = nil
}

func (bar *Bar) Layout(gtx Context, ui *kit.Kit, stats sshx.Stats, hist History, have bool, err error) Dimensions {
	th := ui.Th
	height := gtx.Dp(Height)
	size := image.Pt(gtx.Constraints.Max.X, height)
	kit.Rect(gtx, image.Rectangle{Max: size}, kit.Lerp(th.Editor, th.Window, 0.45))
	muted := kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted}

	bar.room = size.X
	across := gtx.Dp(barLeft)
	placed := func(widget layout.Widget) layout.Widget {
		return func(gtx Context) Dimensions {
			dims := widget(gtx)
			across += dims.Size.X
			return dims
		}
	}

	var children []layout.FlexChild

	if bar.Lead != nil {
		children = append(children, layout.Rigid(placed(bar.Lead)), layout.Rigid(placed(kit.Gap(12))))
	}

	switch {
	case have:
		ms := serverMetrics(th, stats, hist)

		if len(bar.items) != len(ms) {
			bar.items = make([]item, len(ms))
		}

		for index, metric := range ms {
			children = append(children, layout.Rigid(placed(func(gtx Context) Dimensions {
				return bar.item(gtx, ui, &bar.items[index], metric, hist, across)
			})))
		}
	case err == sshx.ErrNoStats:
		children = append(children, layout.Rigid(func(gtx Context) Dimensions { return ui.Label(gtx, muted, "No metrics (not a Linux server)") }))
	default:
		children = append(children, layout.Rigid(func(gtx Context) Dimensions { return ui.Label(gtx, muted, "Reading metrics…") }))
	}

	if bar.Tail != nil {
		children = append(children, layout.Flexed(1, func(gtx Context) Dimensions { return Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 0)} }), layout.Rigid(bar.Tail))
	}

	gtx.Constraints = layout.Exact(size)
	layout.Inset{Left: barLeft, Right: 14}.Layout(gtx, func(gtx Context) Dimensions {
		gtx.Constraints.Min.Y = height
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
	})

	return Dimensions{Size: size}
}

type metric struct {
	icon   *icons.Icon
	value  string
	title  string
	detail []string
	chart  chart
	spark  bool
	disks  []sshx.Disk
}

func serverMetrics(th *theme.Theme, stats sshx.Stats, history History) []metric {
	first, second, third := seriesColor(th, 0), seriesColor(th, 1), seriesColor(th, 2)
	out := []metric{cpuMetric(first, stats), memoryMetric(first, second, stats)}

	if len(stats.Disks) > 0 {
		out = append(out, diskMetric(first, second, stats, history))
	}

	if stats.RxRate >= 0 {
		out = append(out, networkMetric(first, second, stats, history))
	}

	return append(out, loadMetric([...]color.NRGBA{first, second, third}, stats, history),
		metric{icon: icons.Clock, value: format.Uptime(stats.Uptime), title: "Uptime", detail: osLines(stats)})
}

func cpuMetric(tint color.NRGBA, stats sshx.Stats) metric {
	cpu := metric{icon: icons.CPU, value: "…", title: "CPU", spark: true}

	if stats.CPU >= 0 {
		cpu.value = percent(stats.CPU)
	}

	cpu.chart = chart{top: 1, format: percent, lines: []line{{"In use", tint, func(sample sample) float64 { return sample.cpu }}}}
	cpu.detail = []string{fmt.Sprintf("%d cores", stats.Cores)}

	if stats.Cores == 1 {
		cpu.detail = []string{"1 core"}
	}

	return cpu
}

func memoryMetric(used, swap color.NRGBA, stats sshx.Stats) metric {
	memory := metric{icon: icons.Memory, value: size(stats.MemUsed) + " / " + size(stats.MemTotal), title: "Memory", spark: true}
	memory.chart = chart{top: 1, format: percent, lines: []line{{"Memory", used, func(sample sample) float64 { return sample.mem }}}}
	memory.detail = []string{size(stats.MemTotal-stats.MemUsed) + " available of " + size(stats.MemTotal)}

	if stats.SwapTotal > 0 {
		memory.chart.lines = append(memory.chart.lines, line{"Swap", swap, func(sample sample) float64 { return sample.swap }})
		memory.detail = append(memory.detail, fmt.Sprintf("Swap %s of %s", size(stats.SwapUsed), size(stats.SwapTotal)))
	}

	return memory
}

func diskMetric(read, write color.NRGBA, stats sshx.Stats, history History) metric {
	fullest := slices.MaxFunc(stats.Disks, func(first, second sshx.Disk) int { return cmp.Compare(first.Share(), second.Share()) })
	disk := metric{icon: icons.Disk, value: percent(fullest.Share()), title: "Disks", disks: stats.Disks}

	if len(stats.Disks) == 1 {
		disk.title = "Disk"
	}

	if fullest.Mount != "/" {
		disk.value += " " + fullest.Mount
	}

	if stats.ReadRate >= 0 {
		disk.chart = rateChart(history, []line{
			{"Read", read, func(sample sample) float64 { return sample.read }},
			{"Write", write, func(sample sample) float64 { return sample.write }},
		})
	}

	return disk
}

func networkMetric(received, sent color.NRGBA, stats sshx.Stats, history History) metric {
	return metric{icon: icons.TransferOutline, title: "Network",
		value: "↓ " + rate(stats.RxRate) + "  ↑ " + rate(stats.TxRate),
		chart: rateChart(history, []line{
			{"Received", received, func(sample sample) float64 { return sample.rx }},
			{"Sent", sent, func(sample sample) float64 { return sample.tx }},
		}),
		detail: []string{size(stats.RxTotal) + " received and " + size(stats.TxTotal) + " sent since boot"},
	}
}

func loadMetric(tints [3]color.NRGBA, stats sshx.Stats, history History) metric {
	lines := []line{
		{"1 min", tints[0], func(sample sample) float64 { return sample.load1 }},
		{"5 min", tints[1], func(sample sample) float64 { return sample.load5 }},
		{"15 min", tints[2], func(sample sample) float64 { return sample.load15 }},
	}

	return metric{icon: icons.Gauge, value: load(stats.Load1), title: "Load average",
		chart: chart{lines: lines, top: niceTop(history.peak(lines), 1), format: load}}
}

func rateChart(history History, lines []line) chart {
	return chart{lines: lines, top: niceBytes(history.peak(lines)), format: rate}
}

func percent(share float64) string { return fmt.Sprintf("%.0f%%", share*100) }

func load(value float64) string { return fmt.Sprintf("%.2f", value) }

func size(count uint64) string { return format.Size(int64(count)) }

func rate(count float64) string { return format.Size(int64(count)) + "/s" }

func osLines(stats sshx.Stats) []string {
	var labels []string
	since := time.Now().Add(-stats.Uptime)
	labels = append(labels, "Up since "+since.Format("Jan 2, 15:04"))

	if stats.OS != "" {
		labels = append(labels, stats.OS)
	}

	if stats.Kernel != "" {
		labels = append(labels, stats.Kernel)
	}

	if stats.Hostname != "" {
		labels = append(labels, "Host "+stats.Hostname)
	}

	return labels
}

func (bar *Bar) item(gtx Context, ui *kit.Kit, item *item, metric metric, history History, x int) Dimensions {
	th := ui.Th
	item.read(gtx)
	dims := item.row.Layout(gtx, func(gtx Context) Dimensions {
		hv := ui.Hover(gtx, kit.Key(item, 0), item.row.Hovered() || item.over)
		return layout.Inset{Left: 6, Right: 10}.Layout(gtx, func(gtx Context) Dimensions {
			gtx.Constraints.Min.Y = gtx.Dp(Height)
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx Context) Dimensions { return metric.icon.Layout(gtx, 14, kit.Lerp(th.TextMuted, th.Text, hv)) }),
				layout.Rigid(kit.Gap(6)),
				layout.Rigid(func(gtx Context) Dimensions { return metric.glance(gtx, ui, history) }),
				layout.Rigid(func(gtx Context) Dimensions {
					return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.Text}, metric.value)
				}),
			)
		})
	})

	if item.row.Hovered() || item.over {
		bar.card(gtx, ui, item, metric, history, x)
	}

	return dims
}

func (metric metric) glance(gtx Context, ui *kit.Kit, history History) Dimensions {
	switch {
	case metric.spark:
		return layout.Inset{Right: 6}.Layout(gtx, func(gtx Context) Dimensions {
			size := image.Pt(gtx.Dp(sparkRoom), gtx.Dp(sparkHeight))
			kit.Rect(gtx, image.Rect(0, size.Y-1, size.X, size.Y), ui.Th.Raised(gridInk))
			glance := metric.chart
			glance.lines = glance.lines[:1]
			glance.draw(gtx, history, size, sparkWidth*gtx.Metric.PxPerDp)
			return Dimensions{Size: size}
		})
	case len(metric.disks) > 0:
		return layout.Inset{Right: 6}.Layout(gtx, func(gtx Context) Dimensions {
			share := 0.0

			for _, disk := range metric.disks {
				share = max(share, disk.Share())
			}

			return meter(gtx, ui, image.Pt(gtx.Dp(meterRoom), gtx.Dp(meterHeight)), share)
		})
	}

	return Dimensions{}
}
