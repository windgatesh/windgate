package ui

import (
	"image"
	"image/color"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/windgatesh/windgate/internal/common/icons"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/mobile/nav"
)

const (
	EntryHeight     = unit.Dp(52)
	entryAreaHeight = unit.Dp(112)
	entryRadius     = unit.Dp(14)
	entryGap        = unit.Dp(10)
	formSide        = unit.Dp(20)
	entryFill       = 0.05
	chosenFill      = 0.14
	quarterTurn     = 1.5707964
)

type Form interface {
	nav.Screen
	Submit() Submit
}

type Submit struct {
	Label string
	Click *widget.Clickable
	Do    func()
}

type FormSheet struct {
	form    Form
	close   widget.Clickable
	appear  kit.Anim
	closing bool
}

func NewFormSheet(form Form) *FormSheet {
	sheet := &FormSheet{form: form}
	sheet.appear.Set(0)
	return sheet
}

func (sheet *FormSheet) Dismiss()      { sheet.closing = true }
func (sheet *FormSheet) Closing() bool { return sheet.closing }

func (sheet *FormSheet) Layout(gtx Context, ui *kit.Kit) bool {
	submit := sheet.form.Submit()

	if sheet.close.Clicked(gtx) {
		sheet.closing = true
	}

	if submit.Click.Clicked(gtx) && !sheet.closing {
		submit.Do()
	}

	progress := sheet.appear.Animate(gtx, kit.B2F(!sheet.closing), kit.Normal)

	if sheet.closing && progress == 0 {
		return true
	}

	size := gtx.Constraints.Max
	scrim(gtx, ui, size, progress, nil)
	rec := op.Record(gtx.Ops)
	nested := gtx
	nested.Constraints = layout.Constraints{Min: image.Pt(size.X, 0), Max: image.Pt(size.X, size.Y-gtx.Dp(overlayGap))}

	if sheet.closing {
		nested = nested.Disabled()
	}

	dims := layout.Flex{Axis: layout.Vertical}.Layout(nested,
		layout.Rigid(func(gtx Context) Dimensions { return sheet.head(gtx, ui) }),
		layout.Flexed(1, func(gtx Context) Dimensions {
			gtx.Constraints.Min.Y = 0
			return sheet.form.Layout(gtx)
		}),
		layout.Rigid(func(gtx Context) Dimensions {
			return layout.Inset{Left: formSide, Right: formSide, Top: 16, Bottom: 20}.Layout(gtx, func(gtx Context) Dimensions {
				return Button(gtx, ui, submit.Click, Primary, nil, submit.Label, true)
			})
		}),
	)
	call := rec.Stop()

	y := size.Y - int(float32(dims.Size.Y)*easeOut(progress))
	defer op.Offset(image.Pt(0, y)).Push(gtx.Ops).Pop()
	radius := gtx.Dp(26)
	area := image.Rectangle{Max: image.Pt(size.X, dims.Size.Y+radius)}
	paint.FillShape(gtx.Ops, ui.Th.Popup, clip.RRect{Rect: area, NE: radius, NW: radius}.Op(gtx.Ops))
	block(gtx, sheet, area.Max)
	call.Add(gtx.Ops)
	return false
}

func (sheet *FormSheet) head(gtx Context, ui *kit.Kit) Dimensions {
	return layout.Inset{Left: formSide, Right: 8, Top: 12, Bottom: 8}.Layout(gtx, func(gtx Context) Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx Context) Dimensions {
				return ui.Label(gtx, kit.TextStyle{Size: TextLarge - 3, Weight: font.SemiBold, MaxLines: 1}, sheet.form.Title())
			}),
			layout.Rigid(func(gtx Context) Dimensions {
				return IconButton(gtx, ui, &sheet.close, icons.Close, "Close", ui.Th.TextMuted)
			}),
		)
	})
}

func Entries(gtx Context, list *widget.List, children ...Widget) Dimensions {
	list.Axis = layout.Vertical

	return list.Layout(gtx, len(children), func(gtx Context, index int) Dimensions {
		in := layout.Inset{Left: formSide, Right: formSide}

		if index > 0 {
			in.Top = entryGap
		}

		return in.Layout(gtx, children[index])
	})
}

func Entry(gtx Context, ui *kit.Kit, ed *widget.Editor, options FormOpts) Dimensions {
	minimum := gtx.Dp(EntryHeight)

	if !ed.SingleLine {
		minimum = gtx.Dp(entryAreaHeight)
	}

	width := gtx.Constraints.Max.X
	gtx.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, max(gtx.Constraints.Max.Y, minimum))}
	rec := op.Record(gtx.Ops)
	dims := layout.Inset{Left: Gutter, Right: 4}.Layout(gtx, func(gtx Context) Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx Context) Dimensions {
				return layout.Inset{Top: 14, Bottom: 14, Right: 8}.Layout(gtx, func(gtx Context) Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return editor(gtx, ui, ed, options.Hint, options.Mono, ui.Th.TextMuted)
				})
			}),
			layout.Rigid(func(gtx Context) Dimensions {
				if options.Trailing == nil {
					return Dimensions{}
				}

				return options.Trailing(gtx)
			}),
		)
	})
	call := rec.Stop()
	size := image.Pt(width, max(dims.Size.Y, minimum))
	shift := 0

	if ed.SingleLine {
		shift = (size.Y - dims.Size.Y) / 2
	}

	entryBox(gtx, ui, size, options.Invalid)
	ui.FieldArea(gtx, ed, size)
	defer op.Offset(image.Pt(0, shift)).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
	return Dimensions{Size: size}
}

func entryTone(ui *kit.Kit) color.NRGBA {
	return kit.Lerp(ui.Th.Popup, ui.Th.Text, entryFill)
}

func entryBox(gtx Context, ui *kit.Kit, size image.Point, invalid bool) {
	area := image.Rectangle{Max: size}
	kit.RRect(gtx, area, gtx.Dp(entryRadius), entryTone(ui))

	if invalid {
		kit.Border(gtx, area, gtx.Dp(entryRadius), 1, ui.Th.Danger)
	}
}

func Pick(gtx Context, ui *kit.Kit, clk *widget.Clickable, label, value string, invalid bool) Dimensions {
	return clk.Layout(gtx, func(gtx Context) Dimensions {
		Named(gtx, "")
		size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(EntryHeight))
		gtx.Constraints = layout.Exact(size)
		entryBox(gtx, ui, size, invalid)

		return layout.Inset{Left: Gutter, Right: 12}.Layout(gtx, func(gtx Context) Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx Context) Dimensions {
					return ui.Label(gtx, kit.TextStyle{Size: TextBody, MaxLines: 1}, label)
				}),
				layout.Flexed(1, func(gtx Context) Dimensions {
					return layout.Inset{Left: 16, Right: 6}.Layout(gtx, func(gtx Context) Dimensions {
						return layout.E.Layout(gtx, func(gtx Context) Dimensions {
							gtx.Constraints.Min = image.Point{}
							return ui.Label(gtx, kit.TextStyle{Size: TextBody, Color: ui.Th.TextMuted, MaxLines: 1}, value)
						})
					})
				}),
				layout.Rigid(func(gtx Context) Dimensions { return icons.ChevronRight.Layout(gtx, 16, ui.Th.TextFaint) }),
			)
		})
	})
}

type Disclosure struct {
	Open bool
	clk  widget.Clickable
}

func (disclosure *Disclosure) Layout(gtx Context, ui *kit.Kit, label string, content Widget) Dimensions {
	if disclosure.clk.Clicked(gtx) {
		disclosure.Open = !disclosure.Open
	}

	progress := ui.Animated(gtx, kit.Key(disclosure, 0xe3), kit.B2F(disclosure.Open), kit.Normal)

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx Context) Dimensions {
			return disclosure.clk.Layout(gtx, func(gtx Context) Dimensions { return disclosureHead(gtx, ui, label, progress) })
		}),
		layout.Rigid(func(gtx Context) Dimensions { return reveal(gtx, progress, content) }),
	)
}

func disclosureHead(gtx Context, ui *kit.Kit, label string, progress float32) Dimensions {
	Named(gtx, "")
	gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, gtx.Dp(MinTouch)))

	return layout.Inset{Left: 4, Right: 12}.Layout(gtx, func(gtx Context) Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx Context) Dimensions {
				return ui.Label(gtx, kit.TextStyle{Size: TextBody, Color: ui.Th.TextMuted, MaxLines: 1}, label)
			}),
			layout.Rigid(func(gtx Context) Dimensions {
				side := float32(gtx.Dp(16)) / 2
				turn := f32.AffineId().Rotate(f32.Pt(side, side), quarterTurn*progress)
				defer op.Affine(turn).Push(gtx.Ops).Pop()
				return icons.ChevronRight.Layout(gtx, 16, ui.Th.TextFaint)
			}),
		)
	})
}

func reveal(gtx Context, progress float32, content Widget) Dimensions {
	if progress == 0 {
		return Dimensions{}
	}

	rec := op.Record(gtx.Ops)
	dims := content(gtx)
	call := rec.Stop()
	size := image.Pt(dims.Size.X, int(float32(dims.Size.Y)*progress))
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	defer paint.PushOpacity(gtx.Ops, progress).Pop()
	call.Add(gtx.Ops)
	return Dimensions{Size: size}
}

func Problem(gtx Context, ui *kit.Kit, text string) Dimensions {
	return layout.Inset{Left: 4}.Layout(gtx, func(gtx Context) Dimensions {
		return ui.Label(gtx, kit.TextStyle{Size: TextCaption, Color: ui.Th.Danger, MaxLines: 4}, text)
	})
}
