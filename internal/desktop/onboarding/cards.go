package onboarding

import (
	"image"
	"image/color"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/windgatesh/windgate/internal/common/icons"
	"github.com/windgatesh/windgate/internal/common/kit"
)

const (
	cardGap     = unit.Dp(10)
	mostColumns = 4
	cardPress   = 0.03
	cardRing    = 1.5
	cardPad     = unit.Dp(16)
	labelGap    = unit.Dp(10)
	arrowReach  = unit.Dp(5)

	cardKey uint8 = 130
)

type choice struct {
	Value  int
	clicks []widget.Clickable
}

func columnsFor(count int) int {
	if count > mostColumns {
		return mostColumns - 1
	}

	return max(count, 1)
}

func (intro *Intro) card(gtx Context, click *widget.Clickable, size image.Point, chosen float32, content func(gtx Context, hover float32)) Dimensions {
	ui := intro.app.Kit()
	th := ui.Th
	hover := ui.Hover(gtx, kit.Key(click, cardKey), click.Hovered())
	pressed := ui.Animated(gtx, kit.Key(click, cardKey+1), kit.B2F(click.Pressed()), kit.Fast)
	area, radius := image.Rectangle{Max: size}, gtx.Dp(th.Radius)
	gtx.Constraints = layout.Exact(size)

	return click.Layout(gtx, func(gtx Context) Dimensions {
		scale := 1 - cardPress*pressed
		defer op.Affine(f32.AffineId().Scale(layout.FPt(size).Div(2), f32.Pt(scale, scale))).Push(gtx.Ops).Pop()
		kit.RRect(gtx, area, radius, th.Field)
		kit.RRect(gtx, area, radius, kit.Fade(th.Hover, max(hover, chosen)))
		kit.Border(gtx, area, radius, 1+(cardRing-1)*chosen, kit.Lerp(kit.Lerp(th.FieldLine, th.TextFaint, hover), th.Text, chosen))
		content(gtx, hover)
		kit.Cursor(gtx, size, pointer.CursorPointer)
		return Dimensions{Size: size}
	})
}

func (intro *Intro) cards(gtx Context, picked *choice, count int, height int, content func(gtx Context, index int, lit float32)) Dimensions {
	if len(picked.clicks) != count {
		picked.clicks = make([]widget.Clickable, count)
	}

	ui := intro.app.Kit()
	gap, columns := gtx.Dp(cardGap), columnsFor(count)
	size := image.Pt((gtx.Constraints.Max.X-gap*(columns-1))/columns, height)

	for index := range picked.clicks {
		click := &picked.clicks[index]

		if click.Clicked(gtx) {
			picked.Value = index
		}

		chosen := ui.Animated(gtx, kit.Key(click, chosenKey), kit.B2F(picked.Value == index), kit.Normal)
		placed := op.Offset(image.Pt(index%columns*(size.X+gap), index/columns*(size.Y+gap))).Push(gtx.Ops)
		intro.card(gtx, click, size, chosen, func(gtx Context, hover float32) { content(gtx, index, max(chosen, hover)) })
		placed.Pop()
	}

	rows := (count + columns - 1) / columns
	return Dimensions{Size: image.Pt(gtx.Constraints.Max.X, rows*(size.Y+gap)-gap)}
}

func (intro *Intro) labelled(name string, content layout.Widget) layout.Widget {
	return func(gtx Context) Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx Context) Dimensions {
				return intro.app.Kit().Label(gtx, kit.TextStyle{Weight: font.Medium}, name)
			}),
			layout.Rigid(kit.Gap(labelGap)),
			layout.Rigid(content),
		)
	}
}

func (intro *Intro) stretched(gtx Context, taken unit.Dp, parts int, least, most unit.Dp) int {
	return min(max((intro.room-gtx.Dp(taken))/parts, gtx.Dp(least)), gtx.Dp(most))
}

func (intro *Intro) stacked(gtx Context, symbol *icons.Icon, name string, tint color.NRGBA) {
	layout.Center.Layout(gtx, func(gtx Context) Dimensions {
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx Context) Dimensions { return symbol.Layout(gtx, 24, tint) }),
			layout.Rigid(kit.Gap(8)),
			layout.Rigid(func(gtx Context) Dimensions {
				ui := intro.app.Kit()
				return ui.Label(gtx, kit.TextStyle{Size: ui.Th.TextSizeSmall, Weight: font.Medium, Color: tint}, name)
			}),
		)
	})
}
