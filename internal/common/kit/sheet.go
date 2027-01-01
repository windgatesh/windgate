package kit

import (
	"image"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
)

const (
	sheetWidth  = unit.Dp(560)
	sheetTight  = unit.Dp(320)
	sheetGap    = unit.Dp(20)
	sheetMargin = unit.Dp(16)
)

type SheetOpts struct {
	Title   string
	Message string
	Lines   int
	Buttons []Widget
}

func Pressed(gtx Context, name key.Name) (pressed bool) {
	for {
		received, ok := gtx.Event(key.Filter{Name: name})

		if !ok {
			return pressed
		}

		if typed, ok := received.(key.Event); ok && typed.State == key.Press {
			pressed = true
		}
	}
}

func (dialog *Dialog) leftOutside(gtx Context) (left bool) {
	for {
		received, ok := gtx.Event(pointer.Filter{Target: dialog, Kinds: pointer.Press})

		if !ok {
			return left
		}

		if press, ok := received.(pointer.Event); ok && press.Buttons.Contain(pointer.ButtonPrimary) {
			left = true
		}
	}
}

func (ui *Kit) dialogBehind(gtx Context, dialog *Dialog, spare image.Rectangle) float32 {
	if !dialog.appear.init {
		dialog.appear.Set(0)
	}

	progress := dialog.appear.Animate(gtx, 1, dialogIn)

	if ui.Exit > 0 {
		progress = 1 - EaseIn(1-ui.Exit)
	}

	size := gtx.Constraints.Max
	around := clip.Outline{Path: Around(gtx, size, []image.Rectangle{spare})}.Op().Push(gtx.Ops)
	Rect(gtx, image.Rectangle{Max: size}, Fade(ui.Th.Scrim, progress))
	around.Pop()
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	event.Op(gtx.Ops, dialog)
	area.Pop()
	return progress
}

func (ui *Kit) Sheet(gtx Context, dialog *Dialog, sheet SheetOpts) bool {
	closed := Pressed(gtx, key.NameEscape)
	closed = dialog.leftOutside(gtx) || closed
	progress := ui.dialogBehind(gtx, dialog, ui.Floor.Area)
	window := gtx.Constraints.Max
	margin := gtx.Dp(sheetMargin)
	width := ui.DropWidth(gtx, sheetWidth)
	gtx.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, max(ui.Floor.Area.Min.Y-margin, 0))}

	macro := op.Record(gtx.Ops)
	dims := layout.Inset{Left: 20, Right: 14, Top: 12, Bottom: 12}.Layout(gtx, func(gtx Context) Dimensions { return ui.sheetContent(gtx, sheet) })
	content := macro.Stop()

	height := int(float32(dims.Size.Y) * progress)
	macro = op.Record(gtx.Ops)
	area := clip.Rect{Max: image.Pt(width, height)}.Push(gtx.Ops)
	event.Op(gtx.Ops, &dialog.card)
	area.Pop()
	shown := clip.Rect{Max: image.Pt(width, height)}.Push(gtx.Ops)
	opacity := paint.PushOpacity(gtx.Ops, progress*progress)
	content.Add(gtx.Ops)
	opacity.Pop()
	shown.Pop()
	gtx.Constraints.Max = window
	ui.Drop(gtx, image.Pt(width, height), progress, macro.Stop())
	return closed
}

func (ui *Kit) sheetContent(gtx Context, sheet SheetOpts) Dimensions {
	words := func(gtx Context) Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx Context) Dimensions {
				return ui.Label(gtx, TextStyle{Weight: font.SemiBold, MaxLines: 2}, sheet.Title)
			}),
			layout.Rigid(func(gtx Context) Dimensions {
				if sheet.Message == "" {
					return Dimensions{}
				}

				return layout.Inset{Top: 2}.Layout(gtx, func(gtx Context) Dimensions {
					return ui.Label(gtx, TextStyle{Color: ui.Th.TextMuted, Size: ui.Th.TextSizeSmall, MaxLines: sheet.Lines}, sheet.Message)
				})
			}),
		)
	}
	buttons := func(gtx Context) Dimensions {
		gtx.Constraints.Min = image.Point{}
		return Buttons(sheet.Buttons...)(gtx)
	}

	if gtx.Constraints.Max.X < gtx.Dp(sheetTight) {
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.End}.Layout(gtx,
			layout.Flexed(1, func(gtx Context) Dimensions {
				gtx.Constraints.Min.Y = 0
				return words(gtx)
			}),
			layout.Rigid(Gap(12)),
			layout.Rigid(buttons),
		)
	}

	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, words),
		layout.Rigid(Gap(sheetGap)),
		layout.Rigid(buttons),
	)
}
