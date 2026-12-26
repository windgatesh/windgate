package deskview

import (
	"image"
	"io"
	"time"

	"gioui.org/io/clipboard"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/transfer"
	"gioui.org/layout"
	"gioui.org/op"

	"github.com/windgatesh/windgate/internal/core/rdpx"
)

const (
	mimeText  = "application/text"
	scrollMax = 1 << 20
	maxPaste  = 4 << 20
	pasteWait = 300 * time.Millisecond
)

var mouseButtons = []struct {
	local  pointer.Buttons
	remote rdpx.Button
}{
	{pointer.ButtonPrimary, rdpx.ButtonLeft},
	{pointer.ButtonSecondary, rdpx.ButtonRight},
	{pointer.ButtonTertiary, rdpx.ButtonMiddle},
}

func (view *View) handleEvents(gtx layout.Context) {
	for {
		ev, ok := gtx.Event(
			key.FocusFilter{Target: view},
			transfer.TargetFilter{Target: view, Type: mimeText},
			pointer.Filter{
				Target:  view,
				Kinds:   pointer.Press | pointer.Release | pointer.Drag | pointer.Move | pointer.Scroll | pointer.Enter | pointer.Leave | pointer.Cancel,
				ScrollX: pointer.ScrollRange{Min: -scrollMax, Max: scrollMax},
				ScrollY: pointer.ScrollRange{Min: -scrollMax, Max: scrollMax},
			},
			key.Filter{Focus: view, Name: key.NameTab, Optional: allMods},
			key.Filter{Focus: view, Name: "", Optional: allMods},
		)

		if !ok {
			return
		}

		switch value := ev.(type) {
		case key.FocusEvent:
			view.handleFocus(gtx, value.Focus)
		case key.EditEvent:
			view.typeText(value.Text)
		case key.Event:
			view.handleKey(gtx, value)
		case pointer.Event:
			view.handlePointer(gtx, value)
		case transfer.DataEvent:
			view.receive(value)
		}
	}
}

func (view *View) handleFocus(gtx layout.Context, focused bool) {
	view.focused = focused

	if !focused {
		view.releaseKeys()
		return
	}

	if view.OnFocus != nil {
		view.OnFocus()
	}

	view.readClipboard(gtx)
}

func (view *View) readClipboard(gtx layout.Context) {
	if view.ShareClipboard && view.live {
		gtx.Execute(clipboard.ReadCmd{Tag: view})
	}
}

func (view *View) receive(data transfer.DataEvent) {
	reader := data.Open()
	defer reader.Close()
	content, err := io.ReadAll(io.LimitReader(reader, maxPaste+1))
	text := string(content)

	if err != nil || len(content) > maxPaste {
		text = ""
	}

	if paste := view.paste; paste != nil {
		view.paste = nil
		paste(text)
		return
	}

	if view.live && view.ShareClipboard {
		view.conn.OfferClipboard(text)
	}
}

func (view *View) typeText(text string) {
	view.lastInput = time.Now()

	if !view.live {
		return
	}

	view.hold(0)
	view.conn.Type(text)
}

func (view *View) hold(mods key.Modifiers) {
	for _, modifier := range modifiers {
		if want := mods.Contain(modifier.mod); want != view.held.Contain(modifier.mod) {
			view.conn.Key(modifier.code, want)
		}
	}

	view.held = mods
}

func (view *View) releaseKeys() {
	if view.conn == nil {
		return
	}

	for name, code := range view.down {
		view.conn.Key(code, false)
		delete(view.down, name)
	}

	view.hold(0)
}

func (view *View) handleKey(gtx layout.Context, keyEvent key.Event) {
	view.lastInput = gtx.Now

	if !view.live {
		return
	}

	mods := normalize(keyEvent.Modifiers)

	if keyEvent.State == key.Release {
		if code, ok := view.down[keyEvent.Name]; ok {
			view.conn.Key(code, false)
			delete(view.down, keyEvent.Name)
		}

		view.hold(view.held & mods)
		return
	}

	if _, ok := modifierNames[keyEvent.Name]; ok {
		return
	}

	if keyEvent.Name == key.NameEnd && mods == key.ModCtrl|key.ModAlt {
		view.CtrlAltDel()
		return
	}

	code, ok := view.scancode(keyEvent.Name, mods)

	if !ok {
		return
	}

	if view.ShareClipboard && pastes(keyEvent.Name, mods) {
		view.pasteWith(gtx, code, mods)
		return
	}

	view.hold(mods)
	view.conn.Key(code, true)
	view.down[keyEvent.Name] = code
}

func (view *View) pasteWith(gtx layout.Context, code rdpx.Scancode, mods key.Modifiers) {
	conn := view.conn
	modifier := keyCtrl

	if mods == key.ModShift {
		modifier = keyShift
	}

	view.hold(0)
	done := false
	view.paste = func(text string) {
		if done {
			return
		}

		done = true
		conn.OfferThen(text, func() { conn.Chord(modifier, code) })
	}

	view.pasteBy = gtx.Now.Add(pasteWait)
	gtx.Execute(clipboard.ReadCmd{Tag: view})
	gtx.Execute(op.InvalidateCmd{At: view.pasteBy})
}

func (view *View) expirePaste(now time.Time) {
	if view.paste == nil || now.Before(view.pasteBy) {
		return
	}

	paste := view.paste
	view.paste = nil
	paste("")
}

func (view *View) CtrlAltDel() { view.chord(keyCtrl, keyAlt, keyDelete) }

func (view *View) StartMenu() { view.chord(keyCtrl, keyEscape) }

func (view *View) TaskManager() { view.chord(keyCtrl, keyShift, keyEscape) }

func (view *View) chord(codes ...rdpx.Scancode) {
	if !view.live {
		return
	}

	view.releaseKeys()
	view.conn.Chord(codes...)
}

func (view *View) handlePointer(gtx layout.Context, pointerEvent pointer.Event) {
	switch pointerEvent.Kind {
	case pointer.Leave:
		view.inside = false
		return
	case pointer.Cancel:
		view.press(0, view.place.toScreen(view.at))
		return
	case pointer.Enter:
		view.inside = true

		if view.focused {
			view.readClipboard(gtx)
		}
	case pointer.Press:
		view.wantFocus = true
	}

	view.at = pointerEvent.Position
	view.inside = true
	at := view.place.toScreen(view.at)

	if !view.live {
		return
	}

	switch pointerEvent.Kind {
	case pointer.Scroll:
		view.scroll(pointerEvent, at)
	case pointer.Press, pointer.Release:
		view.lastInput = gtx.Now
		view.hold(normalize(pointerEvent.Modifiers) &^ key.ModSuper)
		view.press(pressed(pointerEvent), at)
	default:
		view.conn.Move(at.X, at.Y)
	}
}

func pressed(pointerEvent pointer.Event) pointer.Buttons {
	if pointerEvent.Source != pointer.Touch {
		return pointerEvent.Buttons
	}

	if pointerEvent.Kind == pointer.Press {
		return pointer.ButtonPrimary
	}

	return 0
}

func (view *View) press(buttons pointer.Buttons, at image.Point) {
	if view.conn == nil {
		return
	}

	for _, button := range mouseButtons {
		if down := buttons.Contain(button.local); down != view.buttons.Contain(button.local) {
			view.conn.Press(button.remote, down, at.X, at.Y)
		}
	}

	view.buttons = buttons
}

func (view *View) scroll(pointerEvent pointer.Event, at image.Point) {
	distance := pointerEvent.Scroll.Y

	if pointerEvent.Modifiers.Contain(key.ModShift) && distance == 0 {
		distance = pointerEvent.Scroll.X
	}

	view.wheel -= distance * wheelScale
	amount := int(view.wheel)

	if amount == 0 {
		return
	}

	view.wheel -= float32(amount)
	view.hold(normalize(pointerEvent.Modifiers) &^ key.ModSuper)
	view.conn.Wheel(at.X, at.Y, amount)
}
