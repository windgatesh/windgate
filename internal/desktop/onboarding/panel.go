package onboarding

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/windgatesh/windgate/internal/common/icons"
	"github.com/windgatesh/windgate/internal/common/kit"
)

const (
	entryRow  = unit.Dp(60)
	entryIcon = 18

	entryKey uint8 = 140
)

func (intro *Intro) panel(gtx Context, size image.Point, lit float32, content func(gtx Context)) Dimensions {
	th := intro.app.Kit().Th
	area, radius := image.Rectangle{Max: size}, gtx.Dp(th.Radius)
	kit.RRect(gtx, area, radius, th.Field)
	inside := clip.UniformRRect(area, radius).Push(gtx.Ops)
	gtx.Constraints = layout.Exact(size)
	content(gtx)
	inside.Pop()
	kit.Border(gtx, area, radius, 1, kit.Lerp(th.FieldLine, th.TextFaint, lit))
	return Dimensions{Size: size}
}

func (intro *Intro) lit(gtx Context, editors ...*widget.Editor) float32 {
	focused := false

	for _, editor := range editors {
		focused = focused || gtx.Focused(editor)
	}

	return intro.app.Kit().Animated(gtx, kit.Key(editors[0], entryKey), kit.B2F(focused), kit.Normal)
}

func (intro *Intro) entry(gtx Context, editor *widget.Editor, symbol *icons.Icon, hint string, trailing layout.Widget) {
	ui := intro.app.Kit()
	th := ui.Th
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(entryRow))
	focus := ui.Animated(gtx, kit.Key(editor, entryKey+1), kit.B2F(gtx.Focused(editor)), kit.Normal)
	ui.FieldArea(gtx, editor, size)
	gtx.Constraints = layout.Exact(size)

	layout.Inset{Left: cardPad, Right: cardPad}.Layout(gtx, func(gtx Context) Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx Context) Dimensions {
				return symbol.Layout(gtx, entryIcon, kit.Lerp(th.TextFaint, th.Text, focus))
			}),
			layout.Rigid(kit.Gap(cardPad)),
			layout.Flexed(1, func(gtx Context) Dimensions {
				gtx.Constraints.Min.Y = 0
				return ui.Editor(gtx, editor, hint, false)
			}),
			layout.Rigid(func(gtx Context) Dimensions {
				gtx.Constraints.Min = image.Point{}
				return trailing(gtx)
			}),
		)
	})
}

func lowered(gtx Context, down int, content func(gtx Context)) {
	defer op.Offset(image.Pt(0, down)).Push(gtx.Ops).Pop()
	content(gtx)
}
