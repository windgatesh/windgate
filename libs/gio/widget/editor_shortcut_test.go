package widget

import (
	"image"
	"testing"

	"gioui.org/font"
	"gioui.org/font/gofont"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
)

func TestShortcutDeletesWord(t *testing.T) {
	for _, test := range []struct {
		name  key.Name
		caret int
		want  string
	}{
		{key.NameDeleteBackward, 11, "hello "},
		{key.NameDeleteForward, 0, " world"},
	} {
		editor, router := new(Editor), new(input.Router)
		gtx := layout.Context{Ops: new(op.Ops), Constraints: layout.Exact(image.Pt(200, 100)), Source: router.Source(), Locale: english}
		shaper := text.NewShaper(text.NoSystemFonts(), text.WithCollection(gofont.Collection()))
		frame := func() {
			gtx.Reset()
			editor.Layout(gtx, shaper, font.Font{}, unit.Sp(10), op.CallOp{}, op.CallOp{})
			router.Frame(gtx.Ops)
		}
		editor.SetText("hello world")
		editor.SetCaret(test.caret, test.caret)
		gtx.Execute(key.FocusCmd{Tag: editor})
		frame()
		router.Queue(key.Event{Name: test.name, Modifiers: key.ModShortcutAlt, State: key.Press})
		frame()

		if got := editor.Text(); got != test.want {
			t.Errorf("%s: got %q, want %q", test.name, got, test.want)
		}
	}
}
