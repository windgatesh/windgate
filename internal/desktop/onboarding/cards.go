package onboarding

import (
	"image"
	"image/color"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/windgatesh/windgate/internal/common/icons"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/core/sshconfig"
)

const (
	cardGap     = unit.Dp(10)
	mostColumns = 4
	cardPress   = 0.03
	cardRing    = 1.5
	cardPad     = unit.Dp(16)
	labelGap    = unit.Dp(10)
	actionRow   = unit.Dp(72)
	entryRow    = unit.Dp(34)
	entryRoom   = unit.Dp(12)
	entries     = 4
	actionTile  = unit.Dp(40)
	arrowReach  = unit.Dp(5)

	cardKey uint8 = 130
)

type choice struct {
	Value    int
	optional bool
	clicks   []widget.Clickable
}

func (picked *choice) pick(index int) {
	if picked.optional && picked.Value == index {
		index = nothing
	}

	picked.Value = index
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

func (intro *Intro) cards(gtx Context, picked *choice, count int, height unit.Dp, content func(gtx Context, index int, lit float32)) Dimensions {
	if len(picked.clicks) != count {
		picked.clicks = make([]widget.Clickable, count)
	}

	ui := intro.app.Kit()
	gap, columns := gtx.Dp(cardGap), columnsFor(count)
	size := image.Pt((gtx.Constraints.Max.X-gap*(columns-1))/columns, gtx.Dp(height))

	for index := range picked.clicks {
		click := &picked.clicks[index]

		if click.Clicked(gtx) {
			picked.pick(index)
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

func (intro *Intro) importCard(gtx Context) Dimensions {
	ui := intro.app.Kit()
	th := ui.Th
	click := &intro.importSSH
	listed := intro.found[:min(len(intro.found), entries)]
	head, row := gtx.Dp(actionRow), gtx.Dp(entryRow)
	size := image.Pt(gtx.Constraints.Max.X, head+row*len(listed)+gtx.Dp(entryRoom))
	pad := gtx.Dp(cardPad)

	return intro.card(gtx, click, size, 0, func(gtx Context, hover float32) {
		hover = max(hover, ui.Animated(gtx, kit.Key(click, chosenKey), kit.B2F(intro.imported), kit.Normal))
		gtx.Constraints = layout.Exact(image.Pt(size.X, head))
		intro.importHead(gtx, hover)
		kit.Rect(gtx, image.Rect(pad, head, size.X-pad, head+1), th.Divider)

		for index, entry := range listed {
			placed := op.Offset(image.Pt(0, head+gtx.Dp(entryRoom)/2+index*row)).Push(gtx.Ops)
			gtx.Constraints = layout.Exact(image.Pt(size.X, row))
			intro.importRow(gtx, entry, index)
			placed.Pop()
		}
	})
}

func (intro *Intro) importHead(gtx Context, hover float32) {
	ui := intro.app.Kit()
	th := ui.Th

	layout.Inset{Left: cardPad, Right: cardPad}.Layout(gtx, func(gtx Context) Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx Context) Dimensions {
				side := gtx.Dp(actionTile)
				kit.RRect(gtx, image.Rect(0, 0, side, side), gtx.Dp(th.Radius), kit.Lerp(th.Selection, th.Accent, hover))
				gtx.Constraints = layout.Exact(image.Pt(side, side))
				return layout.Center.Layout(gtx, func(gtx Context) Dimensions {
					return icons.DownloadOutline.Layout(gtx, 20, kit.Lerp(th.Text, th.OnAccent, hover))
				})
			}),
			layout.Rigid(kit.Gap(cardPad)),
			layout.Flexed(1, func(gtx Context) Dimensions {
				gtx.Constraints.Min.Y = 0
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx Context) Dimensions {
						return ui.Label(gtx, kit.TextStyle{Weight: font.Medium}, "Import ~/.ssh/config")
					}),
					layout.Rigid(kit.Gap(2)),
					layout.Rigid(func(gtx Context) Dimensions { return ui.Small(gtx, found(intro.sshHosts)) }),
				)
			}),
			layout.Rigid(func(gtx Context) Dimensions {
				if intro.imported {
					return kit.Tick(gtx, 20, th.Text, hover)
				}

				defer op.Affine(f32.AffineId().Offset(f32.Pt(float32(gtx.Dp(arrowReach))*(hover-1), 0))).Push(gtx.Ops).Pop()
				return icons.ArrowRight.Layout(gtx, 18, kit.Lerp(th.TextFaint, th.Text, hover))
			}),
		)
	})
}

func (intro *Intro) importRow(gtx Context, entry sshconfig.Entry, index int) {
	ui := intro.app.Kit()
	th := ui.Th
	arrived := intro.arrived(gtx, index, stepHosts)
	address := entry.HostName

	if entry.User != "" && address != "" {
		address = entry.User + "@" + address
	}

	layout.Inset{Left: cardPad, Right: cardPad}.Layout(gtx, func(gtx Context) Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx Context) Dimensions {
				return layout.Inset{Left: 11, Right: 27}.Layout(gtx, func(gtx Context) Dimensions {
					return icons.Server.Layout(gtx, 18, kit.Lerp(th.TextFaint, th.Text, arrived))
				})
			}),
			layout.Rigid(func(gtx Context) Dimensions {
				gtx.Constraints.Min.Y = 0
				return ui.Label(gtx, kit.TextStyle{Color: kit.Lerp(th.TextMuted, th.Text, arrived)}, entry.Alias)
			}),
			layout.Rigid(kit.Gap(cardPad)),
			layout.Flexed(1, func(gtx Context) Dimensions {
				gtx.Constraints.Min.Y = 0
				return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextFaint, Align: text.End}, address)
			}),
		)
	})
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
