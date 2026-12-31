package desktop

import (
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"

	"github.com/windgatesh/windgate/internal/desktop/settings"
	"github.com/windgatesh/windgate/internal/platform/shell"
)

const (
	tabRow      = 34
	screenWidth = 1100
)

func stripScreen(t *testing.T, servers ...string) *screen {
	t.Helper()
	screen := newScreen(t)
	app := screen.app

	for _, name := range servers {
		pane := app.newLocalPane(shell.Profile{ID: missingShell, Name: name, Command: []string{missingShell}})
		app.ws.addTab(pane)
		app.ws.current().name = name
	}

	screen.settle()
	return screen
}

func (screen *screen) names() string {
	names := []string{}

	for _, chip := range screen.app.chrome.strip.order {
		switch {
		case chip.page == &screen.app.settingsTab:
			names = append(names, "settings")
		case chip.page == &screen.app.pluginTab:
			names = append(names, "plugin")
		default:
			names = append(names, chip.tab.name)
		}
	}

	return strings.Join(names, " ")
}

func (screen *screen) chipCenter(index int) f32.Point {
	x := screenWidth - screen.app.chrome.sheetSize.X + screen.app.chrome.stripX

	for _, chip := range screen.app.chrome.strip.order[:index] {
		x += chip.width
	}

	return f32.Pt(float32(x+screen.app.chrome.strip.order[index].width/2), tabRow)
}

func (screen *screen) send(kind pointer.Kind, buttons pointer.Buttons, at f32.Point) {
	screen.router.Queue(pointer.Event{Kind: kind, Buttons: buttons, Position: at, Source: pointer.Mouse, Time: time.Duration(screen.now.UnixNano())})
	screen.frame()
}

func (screen *screen) carry(from int, distance float32) f32.Point {
	at := screen.chipCenter(from)
	screen.send(pointer.Move, 0, at)
	screen.send(pointer.Press, pointer.ButtonPrimary, at)
	const steps = 12

	for step := 1; step <= steps; step++ {
		screen.send(pointer.Move, pointer.ButtonPrimary, at.Add(f32.Pt(distance*float32(step)/steps, 0)))
	}

	return at.Add(f32.Pt(distance, 0))
}

func TestEveryTabCanBeDraggedPastAnyOther(t *testing.T) {
	cases := map[string]struct {
		from  int
		share float32
		want  string
	}{
		"settings past the plugin":        {2, 0.6, "a b plugin settings"},
		"plugin past settings":            {3, -0.6, "a b plugin settings"},
		"settings to the front":           {2, -5, "settings a b plugin"},
		"server past both pages":          {1, 5, "a settings plugin b"},
		"server past a server":            {0, 0.6, "b a settings plugin"},
		"less than half does not move it": {0, 0.4, "a b settings plugin"},
	}

	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			screen := stripScreen(t, "a", "b")
			screen.app.OpenSettings()
			screen.app.OpenPlugin(settings.New(screen.app))
			screen.settle()
			held := screen.app.chrome.strip.order[test.from]
			at := screen.carry(test.from, test.share*float32(held.width))
			screen.send(pointer.Release, 0, at)
			screen.settle()

			if got := screen.names(); got != test.want {
				t.Fatalf("got %q, want %q", got, test.want)
			}

			if held.page != nil && screen.app.shownPage() != held.page || held.tab != nil && (screen.app.shownPage() != nil || screen.app.ws.current() != held.tab) {
				t.Fatal("the dragged tab should be in front")
			}
		})
	}
}

func TestADraggedTabStaysUnderThePointer(t *testing.T) {
	screen := stripScreen(t, "a", "b", "c")
	screen.app.OpenSettings()
	screen.settle()
	track := &screen.app.settingsTab.track
	start := track.placedX
	screen.carry(3, -170)

	if got := track.placedX; got != start-170 {
		t.Fatalf("got the tab at %d, want %d", got, start-170)
	}
}

func TestATabIsLetGoWhenTheReleaseIsLost(t *testing.T) {
	screen := stripScreen(t, "a", "b")
	at := screen.carry(0, 60)
	screen.send(pointer.Move, 0, at)

	if track := screen.app.ws.current().track; track.down || track.dragging {
		t.Fatal("the tab is still held")
	}
}

func TestClosingATabKeepsThePageInItsPlace(t *testing.T) {
	screen := stripScreen(t, "a", "b", "c")
	screen.app.OpenSettings()
	screen.settle()
	at := screen.carry(3, -0.6*float32(screen.app.settingsTab.width))
	screen.send(pointer.Release, 0, at)
	screen.settle()
	first := screen.app.ws.tabs[0]
	first.closing, first.vanished = true, true
	screen.app.ws.sweep()
	screen.settle()

	if got := screen.names(); got != "b settings c" {
		t.Fatalf("got %q, want settings between b and c", got)
	}
}
