package deskview

import (
	"gioui.org/io/key"

	"github.com/windgatesh/windgate/internal/common/keys"
	"github.com/windgatesh/windgate/internal/core/rdpx"
)

const allMods = key.ModCtrl | key.ModShift | key.ModAlt | key.ModSuper | key.ModCommand

var (
	keyCtrl   = rdpx.Scancode{Code: 0x1d}
	keyShift  = rdpx.Scancode{Code: 0x2a}
	keyAlt    = rdpx.Scancode{Code: 0x38}
	keySuper  = rdpx.Scancode{Code: 0x5b, Extended: true}
	keyEscape = rdpx.Scancode{Code: 0x01}
	keyDelete = rdpx.Scancode{Code: 0x53, Extended: true}
)

var modifiers = []struct {
	mod  key.Modifiers
	code rdpx.Scancode
}{
	{key.ModCtrl, keyCtrl},
	{key.ModShift, keyShift},
	{key.ModAlt, keyAlt},
	{key.ModSuper, keySuper},
}

var modifierNames = map[key.Name]struct{}{
	key.NameCtrl:    {},
	key.NameShift:   {},
	key.NameAlt:     {},
	key.NameSuper:   {},
	key.NameCommand: {},
}

const nameInsert key.Name = "Insert"

var specialKeys = map[key.Name]rdpx.Scancode{
	key.NameReturn:         {Code: 0x1c},
	key.NameEnter:          {Code: 0x1c, Extended: true},
	key.NameTab:            {Code: 0x0f},
	key.NameDeleteBackward: {Code: 0x0e},
	key.NameEscape:         keyEscape,
	key.NameUpArrow:        {Code: 0x48, Extended: true},
	key.NameDownArrow:      {Code: 0x50, Extended: true},
	key.NameRightArrow:     {Code: 0x4d, Extended: true},
	key.NameLeftArrow:      {Code: 0x4b, Extended: true},
	key.NameHome:           {Code: 0x47, Extended: true},
	key.NameEnd:            {Code: 0x4f, Extended: true},
	key.NamePageUp:         {Code: 0x49, Extended: true},
	key.NamePageDown:       {Code: 0x51, Extended: true},
	key.NameDeleteForward:  keyDelete,
	nameInsert:             {Code: 0x52, Extended: true},
	key.NameF1:             {Code: 0x3b},
	key.NameF2:             {Code: 0x3c},
	key.NameF3:             {Code: 0x3d},
	key.NameF4:             {Code: 0x3e},
	key.NameF5:             {Code: 0x3f},
	key.NameF6:             {Code: 0x40},
	key.NameF7:             {Code: 0x41},
	key.NameF8:             {Code: 0x42},
	key.NameF9:             {Code: 0x43},
	key.NameF10:            {Code: 0x44},
	key.NameF11:            {Code: 0x57},
	key.NameF12:            {Code: 0x58},
}

var comboKeys = comboScancodes()

func comboScancodes() map[key.Name]rdpx.Scancode {
	codes := map[key.Name]rdpx.Scancode{
		key.NameSpace: {Code: 0x39},
		"+":           {Code: 0x0d},
	}

	rows := map[byte]string{0x02: "1234567890-=", 0x10: "QWERTYUIOP[]", 0x1e: "ASDFGHJKL;'`", 0x2b: `\ZXCVBNM,./`}

	for first, row := range rows {
		for index, letter := range row {
			codes[key.Name(letter)] = rdpx.Scancode{Code: first + byte(index)}
		}
	}

	return codes
}

func normalize(mods key.Modifiers) key.Modifiers {
	if keys.Command != 0 && mods.Contain(keys.Command) {
		mods = mods&^keys.Command | key.ModCtrl
	}

	return mods
}

func (view *View) scancode(name key.Name, mods key.Modifiers) (rdpx.Scancode, bool) {
	if code, ok := specialKeys[name]; ok {
		return code, true
	}

	ctrl, alt := mods.Contain(key.ModCtrl), mods.Contain(key.ModAlt)

	if ctrl == alt && !mods.Contain(key.ModSuper) {
		return rdpx.Scancode{}, false
	}

	if view.Scancode != nil {
		if code, ok := view.Scancode(string(name)); ok {
			return rdpx.Scancode{Code: code}, true
		}
	}

	code, ok := comboKeys[name]
	return code, ok
}

func pastes(name key.Name, mods key.Modifiers) bool {
	return name == "V" && mods == key.ModCtrl || name == nameInsert && mods == key.ModShift
}
