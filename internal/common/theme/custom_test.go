package theme

import (
	"testing"

	"github.com/windgatesh/windgate/internal/core/apptheme"
)

func TestPluginThemesJoinTheChoicesAndLeaveWithTheirPlugin(t *testing.T) {
	look := apptheme.Theme{Name: "Ocean", Dark: true, Window: 0x101820, Content: 0x0a1016, Text: 0xe0f0ff, ANSI: apptheme.DarkANSI}
	t.Cleanup(func() { SetPluginThemes(nil) })

	if !SetPluginThemes([]Custom{{ID: "sea/ocean", Theme: look}}) || SetPluginThemes([]Custom{{ID: "sea/ocean", Theme: look}}) {
		t.Fatal("only a different list counts as a change")
	}

	if got := Choices()[len(Names)]; got != (Choice{Name: "sea/ocean", Label: "Ocean"}) {
		t.Errorf("got %+v", got)
	}

	if built := New("sea/ocean"); built.Name != "sea/ocean" || built.Window != hex(look.Window) || built.Editor != hex(look.Content) {
		t.Errorf("got %q with %v and %v", built.Name, built.Window, built.Editor)
	}

	SetPluginThemes(nil)

	if built := New("sea/ocean"); built.Name != Midnight {
		t.Errorf("got %q for a missing theme, want %q", built.Name, Midnight)
	}
}

func TestLightPluginThemesKeepWindowAndContentApart(t *testing.T) {
	look := apptheme.Theme{Name: "Paper", Window: 0xeeeeee, Content: 0xffffff, Text: 0x111111, ANSI: apptheme.LightANSI}

	if built := Preview(look); built.Window != hex(look.Window) || built.Background != hex(look.Content) {
		t.Errorf("got %v and %v", built.Window, built.Background)
	}
}
