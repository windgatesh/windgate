package kit

import (
	"image"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/windgatesh/windgate/internal/common/icons"
)

type Select struct {
	Value int

	btn    widget.Clickable
	menu   Menu
	seen   int
	former int
	turn   Anim
}

func (choices *Select) IsOpen() bool {
	return choices.menu.IsOpen()
}

func (choices *Select) Update(gtx Context) bool {
	if index, ok := choices.menu.Chosen(); ok && index != choices.Value {
		choices.Value = index
		return true
	}

	return false
}

type Option struct {
	Label string
	Icon  *icons.Icon
}

func (ui *Kit) Select(gtx Context, choices *Select, options []string) Dimensions {
	opts := make([]Option, len(options))

	for index, option := range options {
		opts[index].Label = option
	}

	return ui.SelectOptions(gtx, choices, opts)
}

func (ui *Kit) turnOption(gtx Context, open *Select, options []Option) Dimensions {
	if open.Value < 0 || open.Value >= len(options) {
		return Dimensions{}
	}

	if !open.turn.init {
		open.turn.Set(1)
		open.seen = open.Value
	}

	if open.seen != open.Value {
		open.former, open.seen = open.seen, open.Value
		open.turn.Set(0)
	}

	tint, turned := ui.Th.Text, open.turn.Animate(gtx, 1, Slow)

	if turned >= 1 || open.former >= len(options) {
		return ui.Label(gtx, TextStyle{Color: tint}, options[open.Value].Label)
	}

	way := float32(1)

	if open.Value < open.former {
		way = -1
	}

	reach := float32(gtx.Constraints.Max.Y) / 2
	leaving := op.Affine(f32.AffineId().Offset(f32.Pt(0, -way*reach*turned))).Push(gtx.Ops)
	ui.Label(gtx, TextStyle{Color: Fade(tint, 1-turned)}, options[open.former].Label)
	leaving.Pop()
	defer op.Affine(f32.AffineId().Offset(f32.Pt(0, way*reach*(1-turned)))).Push(gtx.Ops).Pop()
	return ui.Label(gtx, TextStyle{Color: Fade(tint, turned)}, options[open.Value].Label)
}

func (ui *Kit) SelectOptions(gtx Context, open *Select, options []Option) Dimensions {
	th := ui.Th
	open.Update(gtx)
	fieldHeight := gtx.Dp(th.FieldHeight)

	if open.btn.Clicked(gtx) {
		items := make([]MenuItem, len(options))

		for index, option := range options {
			items[index] = MenuItem{Label: option.Label, Icon: option.Icon, Checked: index == open.Value}
		}

		open.menu.Open(items, image.Pt(0, fieldHeight+gtx.Dp(2)))
	}

	var current Option

	if open.Value >= 0 && open.Value < len(options) {
		current = options[open.Value]
	}

	dims := open.btn.Layout(gtx, func(gtx Context) Dimensions {
		height := fieldHeight
		width := gtx.Constraints.Max.X

		if gtx.Constraints.Min.X > 0 {
			width = gtx.Constraints.Min.X
		}

		size := image.Pt(width, height)
		area := image.Rectangle{Max: size}
		active := max(ui.Hover(gtx, Key(open, keyHover), open.btn.Hovered()), ui.Animated(gtx, Key(open, keyActive), B2F(open.menu.IsOpen()), Fast))
		RRect(gtx, area, gtx.Dp(th.RadiusSmall), th.Field)
		RRect(gtx, area, gtx.Dp(th.RadiusSmall), Fade(th.Hover, active))
		Border(gtx, area, gtx.Dp(th.RadiusSmall), 1, Lerp(th.FieldLine, th.TextFaint, active))

		gtx.Constraints = layout.Exact(size)
		layout.Inset{Left: 8, Right: 4}.Layout(gtx, func(gtx Context) Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx Context) Dimensions {
					if current.Icon == nil {
						return Dimensions{}
					}

					return layout.Inset{Right: 8}.Layout(gtx, func(gtx Context) Dimensions {
						return current.Icon.Layout(gtx, 16, th.TextMuted)
					})
				}),
				layout.Flexed(1, func(gtx Context) Dimensions {
					gtx.Constraints.Min.Y = height
					return layout.W.Layout(gtx, func(gtx Context) Dimensions {
						return ui.turnOption(gtx, open, options)
					})
				}),
				layout.Rigid(func(gtx Context) Dimensions {
					return icons.ExpandMore.Layout(gtx, 18, Lerp(th.TextMuted, th.Text, active))
				}),
			)
		})
		Cursor(gtx, size, pointer.CursorPointer)
		return Dimensions{Size: size}
	})

	open.menu.Width = unit.Dp(float32(dims.Size.X) / gtx.Metric.PxPerDp)
	ui.Menu(gtx, &open.menu)
	return dims
}
