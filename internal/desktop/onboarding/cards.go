package onboarding

import (
	"image"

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
	cardGap    = unit.Dp(10)
	cardPress  = 0.03
	cardRing   = 1.5
	cardPad    = unit.Dp(16)
	labelGap   = unit.Dp(10)
	actionRow  = unit.Dp(72)
	actionTile = unit.Dp(40)
	arrowReach = unit.Dp(5)

	cardKey uint8 = 130
)

type choice struct {
	Value  int
	clicks []widget.Clickable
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

func (intro *Intro) cards(gtx Context, picked *choice, count int, height unit.Dp, content func(gtx Context, index int, lit float32)) Dimensions {
	if len(picked.clicks) != count {
		picked.clicks = make([]widget.Clickable, count)
	}

	ui := intro.app.Kit()
	gap := gtx.Dp(cardGap)
	size := image.Pt((gtx.Constraints.Max.X-gap*(count-1))/count, gtx.Dp(height))

	for index := range picked.clicks {
		click := &picked.clicks[index]

		if click.Clicked(gtx) {
			picked.Value = index
		}

		chosen := ui.Animated(gtx, kit.Key(click, chosenKey), kit.B2F(picked.Value == index), kit.Normal)
		placed := op.Offset(image.Pt(index*(size.X+gap), 0)).Push(gtx.Ops)
		intro.card(gtx, click, size, chosen, func(gtx Context, hover float32) { content(gtx, index, max(chosen, hover)) })
		placed.Pop()
	}

	return Dimensions{Size: image.Pt(gtx.Constraints.Max.X, size.Y)}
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

func (intro *Intro) action(click *widget.Clickable, symbol *icons.Icon, title, text string, done bool) layout.Widget {
	return func(gtx Context) Dimensions {
		ui := intro.app.Kit()
		th := ui.Th
		finished := ui.Animated(gtx, kit.Key(click, chosenKey), kit.B2F(done), kit.Slow)

		return intro.card(gtx, click, image.Pt(gtx.Constraints.Max.X, gtx.Dp(actionRow)), 0, func(gtx Context, hover float32) {
			layout.Inset{Left: cardPad, Right: cardPad}.Layout(gtx, func(gtx Context) Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx Context) Dimensions {
						side := gtx.Dp(actionTile)
						kit.RRect(gtx, image.Rect(0, 0, side, side), gtx.Dp(th.Radius), kit.Lerp(th.Selection, th.Accent, hover))
						gtx.Constraints = layout.Exact(image.Pt(side, side))
						return layout.Center.Layout(gtx, func(gtx Context) Dimensions {
							return symbol.Layout(gtx, 20, kit.Lerp(th.Text, th.OnAccent, hover))
						})
					}),
					layout.Rigid(kit.Gap(cardPad)),
					layout.Flexed(1, func(gtx Context) Dimensions {
						gtx.Constraints.Min.Y = 0
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx Context) Dimensions { return ui.Label(gtx, kit.TextStyle{Weight: font.Medium}, title) }),
							layout.Rigid(kit.Gap(2)),
							layout.Rigid(func(gtx Context) Dimensions { return ui.Small(gtx, text) }),
						)
					}),
					layout.Rigid(func(gtx Context) Dimensions {
						if finished > 0 {
							return kit.Tick(gtx, 20, th.Text, finished)
						}

						defer op.Affine(f32.AffineId().Offset(f32.Pt(float32(gtx.Dp(arrowReach))*(hover-1), 0))).Push(gtx.Ops).Pop()
						return icons.ArrowRight.Layout(gtx, 18, kit.Lerp(th.TextFaint, th.Text, hover))
					}),
				)
			})
		})
	}
}
