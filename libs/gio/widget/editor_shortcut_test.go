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

func TestWordsStopAtSeparators(t *testing.T) {
	for _, test := range []struct {
		value string
		mask  rune
		want  []string
	}{
		{"root@shop.io", 0, []string{"root@shop.", "root@", ""}},
		{"10.0.0.5", 0, []string{"10.0.0.", "10.0.", "10.", ""}},
		{"pi:22", 0, []string{"pi:", ""}},
		{"https://a", 0, []string{"https://", "https", ""}},
		{"horse@battery. x", '*', []string{""}},
	} {
		editor := &Editor{Mask: test.mask}
		editor.SetText(test.value)
		editor.Update(layout.Context{Ops: new(op.Ops), Constraints: layout.Exact(image.Pt(200, 100)), Locale: english})
		editor.SetCaret(editor.Len(), editor.Len())

		for _, want := range test.want {
			editor.deleteWord(-1)

			if got := editor.Text(); got != want {
				t.Errorf("%q: got %q, want %q", test.value, got, want)
			}
		}
	}

	editor := new(Editor)
	editor.SetText("root@shop.io")
	editor.Update(layout.Context{Ops: new(op.Ops), Constraints: layout.Exact(image.Pt(200, 100)), Locale: english})
	editor.SetCaret(12, 12)

	for _, want := range []int{10, 5, 0} {
		editor.text.MoveWord(-1, selectionClear)

		if got, _ := editor.Selection(); got != want {
			t.Errorf("caret at %d, want %d", got, want)
		}
	}
}
