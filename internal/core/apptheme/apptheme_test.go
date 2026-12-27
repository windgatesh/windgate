package apptheme

import (
	"encoding/json"
	"errors"
	"testing"
)

const nativeTheme = `{
	"name": "Ocean",
	"type": "dark",
	"colors": {"window": "#101820", "content": "#0a1016", "text": "#e0f0ff", "accent": "#4fc3f7"},
	"terminal": {"red": "#ff0000"}
}`

const vscodeTheme = `{
	// A comment with "quotes"
	"name": "Night // Shift",
	"type": "dark",
	"colors": {
		"editor.background": "#101010",
		"editor.foreground": "#eeeeee",
		"sideBar.background": "#181818",
		"button.background": "#111111",
		"focusBorder": "#80aaff80", /* half transparent */
		"terminal.ansiBrightRed": "#ff5555",
		"badge.background": null,
	},
	"tokenColors": [{"settings": {}},],
}`

func TestNativeThemeFillsWhatIsMissing(t *testing.T) {
	theme, err := Parse("", []byte(nativeTheme))

	if err != nil {
		t.Fatal(err)
	}

	if !theme.Dark || theme.Name != "Ocean" || theme.Window != 0x101820 || theme.Accent != 0x4fc3f7 {
		t.Fatalf("got %+v", theme)
	}

	if theme.ANSI[1] != 0xff0000 || theme.ANSI[2] != DarkANSI[2] {
		t.Errorf("got terminal %x", theme.ANSI)
	}

	if theme.Muted == 0 || theme.Faint == 0 || theme.Danger != DarkANSI[slotRed] {
		t.Errorf("derived colors are missing: %+v", theme)
	}
}

func TestThemeSurvivesARoundTrip(t *testing.T) {
	want, err := Parse("", []byte(vscodeTheme))

	if err != nil {
		t.Fatal(err)
	}

	data, err := json.Marshal(want)

	if err != nil {
		t.Fatal(err)
	}

	var got Theme

	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}

	if got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestVSCodeThemeSkipsAnInvisibleAccentAndBlendsTransparency(t *testing.T) {
	theme, err := Parse("", []byte(vscodeTheme))

	if err != nil {
		t.Fatal(err)
	}

	if theme.Name != "Night // Shift" || theme.Window != 0x181818 || theme.Content != 0x101010 || theme.Text != 0xeeeeee {
		t.Fatalf("got %+v", theme)
	}

	if theme.Accent != 0x485d88 {
		t.Errorf("got accent %06x, want 485d88", theme.Accent)
	}

	if theme.ANSI[slotRed] != 0xff5555 {
		t.Errorf("got bright red %06x", theme.ANSI[slotRed])
	}
}

func TestVSCodeThemeReadsItsInclude(t *testing.T) {
	child := `{"name": "Child", "include": "./base.json", "colors": {"editor.foreground": "#222222"}}`
	base := `{"colors": {"editor.background": "#ffffff", "editor.foreground": "#000000"}}`
	theme, err := ParseWith("", []byte(child), func(string) ([]byte, error) { return []byte(base), nil })

	if err != nil {
		t.Fatal(err)
	}

	if theme.Dark || theme.Content != 0xffffff || theme.Text != 0x222222 {
		t.Errorf("got %+v", theme)
	}
}

func TestIncludeLoopEnds(t *testing.T) {
	loop := []byte(`{"name": "Loop", "include": "loop.json", "colors": {}}`)

	if _, err := ParseWith("", loop, func(string) ([]byte, error) { return loop, nil }); !errors.Is(err, ErrFormat) {
		t.Errorf("got %v, want %v", err, ErrFormat)
	}
}

func TestBadThemesAreRefused(t *testing.T) {
	for text, want := range map[string]error{
		`nope`:         ErrFormat,
		`{"name":"x"}`: ErrFormat,
		`{"colors":{"window":"#000","content":"#000","text":"#fff"}}`:               ErrName,
		`{"name":"x","colors":{"window":"red","content":"#000","text":"#fff"}}`:     ErrColor,
		`{"name":"x","colors":{"window":"#000","content":"#000"}}`:                  ErrColor,
		`{"name":"x","colors":{"editor.background":"#zzz","foreground":"#ffffff"}}`: ErrColor,
	} {
		if _, err := Parse("", []byte(text)); !errors.Is(err, want) {
			t.Errorf("%s: got %v, want %v", text, err, want)
		}
	}
}

func FuzzParse(f *testing.F) {
	f.Add([]byte(nativeTheme))
	f.Add([]byte(vscodeTheme))
	f.Add([]byte(`{"a":"\`))

	f.Fuzz(func(t *testing.T, data []byte) {
		theme, err := Parse("Fuzz", data)

		if err != nil {
			return
		}

		encoded, err := json.Marshal(theme)

		if err != nil {
			t.Fatal(err)
		}

		if _, err := Parse("", encoded); err != nil {
			t.Fatalf("a parsed theme can't be read back: %v", err)
		}
	})
}
