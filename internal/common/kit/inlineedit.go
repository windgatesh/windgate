package kit

import (
	"image"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/widget"
)

type InlineEdit struct {
	editor  widget.Editor
	focused bool
	had     bool
	inside  bool
	seen    int
	blurred bool
}

type EditResult int

const (
	Editing EditResult = iota
	EditCommit
	EditCancel
)

func (edit *InlineEdit) Start(ui *Kit, text string) {
	*edit = InlineEdit{}
	edit.editor.SingleLine = true
	edit.editor.Submit = true
	edit.editor.SetText(text)
	edit.editor.SetCaret(len([]rune(text)), 0)
	edit.seen = ui.Presses()
}

func (edit *InlineEdit) Text() string { return edit.editor.Text() }

func (edit *InlineEdit) Blurred() bool { return edit.blurred }

func (edit *InlineEdit) Layout(gtx Context, ui *Kit, hint string) (Dimensions, EditResult) {
	for {
		ev, ok := edit.editor.Update(gtx)

		if !ok {
			break
		}

		if _, ok := ev.(widget.SubmitEvent); ok {
			edit.blurred = false
			return Dimensions{}, EditCommit
		}
	}

	for {
		ev, ok := gtx.Event(key.Filter{Focus: &edit.editor, Name: key.NameEscape})

		if !ok {
			break
		}

		if ev, ok := ev.(key.Event); ok && ev.State == key.Press {
			return Dimensions{}, EditCancel
		}
	}

	for {
		if _, ok := gtx.Event(pointer.Filter{Target: &edit.inside, Kinds: pointer.Press}); !ok {
			break
		}

		edit.seen = ui.Presses()
		edit.focused = false
	}

	refocused := !edit.focused

	if refocused {
		gtx.Execute(key.FocusCmd{Tag: &edit.editor})
		edit.focused = true
	}

	focused := gtx.Focused(&edit.editor)

	if edit.had && !focused && !refocused {
		edit.blurred = true
		return Dimensions{}, EditCommit
	}

	edit.had = edit.had || focused
	height := gtx.Dp(24)
	size := image.Pt(gtx.Constraints.Max.X, height)

	if ui.Presses() != edit.seen {
		edit.blurred = true
		return Dimensions{}, EditCommit
	}

	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &edit.inside)
	ui.FieldArea(gtx, &edit.editor, size)

	gtx.Constraints = layout.Exact(size)
	return layout.W.Layout(gtx, func(gtx Context) Dimensions {
		gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, 0)
		return ui.Editor(gtx, &edit.editor, hint, false)
	}), Editing
}

func (edit *InlineEdit) Editor() *widget.Editor {
	return &edit.editor
}
