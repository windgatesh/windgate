package desktop

import (
	"image"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/windgatesh/windgate/internal/common/fonts"
	"github.com/windgatesh/windgate/internal/desktop/hosts"
	"github.com/windgatesh/windgate/internal/desktop/palette"
	"github.com/windgatesh/windgate/internal/desktop/welcome"
	"github.com/windgatesh/windgate/internal/platform/shell"
	"github.com/windgatesh/windgate/internal/platform/titlebar"
)

const (
	settledFrames = 60
	missingShell  = "windgate-test-no-shell"
)

type screen struct {
	app    *App
	router input.Router
	now    time.Time
	ops    op.Ops
}

func newScreen(t *testing.T, folders ...string) *screen {
	t.Helper()
	app := settingsOverTabs(t)
	app.settingsTab = settingsTab{}
	app.ws.tabs = nil
	app.settings.SidebarWidth = 280
	app.settings.FontSize, app.settings.LineHeight = 13, 1.2
	app.glyphs, _ = fonts.Glyphs("")

	for _, folder := range folders {
		app.vault.CreateFolder(folder)
	}

	app.tunnels = app.newTunnels()
	app.tools.init(app)
	app.welcome = welcome.New(app)
	app.palette = palette.New(app.kit, app.paletteEntries, app.paletteQuick, app.ws.focusActive)
	screen := &screen{app: app, now: time.Now()}
	screen.settle()
	return screen
}

func (screen *screen) frame() {
	screen.ops.Reset()
	screen.now = screen.now.Add(16 * time.Millisecond)
	gtx := layout.Context{Ops: &screen.ops, Now: screen.now, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Source: screen.router.Source(), Constraints: layout.Exact(image.Pt(1100, 700))}
	screen.app.syncVault()
	screen.app.kit.ReadPointer(gtx)
	screen.app.underModal(gtx)
	screen.app.kit.TrackPointer(gtx)
	screen.router.Frame(gtx.Ops)
}

func (screen *screen) settle() {
	for range settledFrames {
		screen.frame()
	}
}

func (screen *screen) click(at f32.Point, button pointer.Buttons) {
	for _, step := range []pointer.Event{{Kind: pointer.Move}, {Kind: pointer.Press, Buttons: button}, {Kind: pointer.Release}} {
		step.Source, step.Position = pointer.Mouse, at
		step.Time = time.Duration(screen.now.UnixNano())
		screen.router.Queue(step)
		screen.frame()
	}

	screen.settle()
}

var (
	settingsClose = f32.Pt(534, 34)
	settingsChip  = f32.Pt(430, 34)
	addFolder     = inSidebar(263, 125)
	firstRow      = inSidebar(200, 156)
)

func inSidebar(x, y float32) f32.Point {
	if titlebar.Native {
		y += float32(macLogoHeight)
	}

	return f32.Pt(x, y)
}

func TestSettingsTabClosesWithThePointer(t *testing.T) {
	cases := map[string]struct {
		at     f32.Point
		button pointer.Buttons
	}{
		"close button": {settingsClose, pointer.ButtonPrimary},
		"middle click": {settingsChip, pointer.ButtonTertiary},
	}

	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			screen := newScreen(t)
			screen.app.OpenSettings()
			screen.settle()
			screen.click(test.at, test.button)

			if screen.app.settingsTab.page != nil {
				t.Fatal("settings are still open")
			}
		})
	}
}

func TestFoldersOpenTheWayTheyWereLeft(t *testing.T) {
	screen := newScreen(t, "Clients", "Clients/Acme", "Work")
	open := screen.app.tools.hosts.ItemCount()
	screen.click(firstRow, pointer.ButtonPrimary)

	if got := screen.app.tools.hosts.ItemCount(); got != open-1 {
		t.Fatalf("got %d rows after closing a folder, want %d", got, open-1)
	}

	reopened := hosts.New(screen.app)
	reopened.Refresh()

	if !reopened.Collapsed("Clients") || reopened.Collapsed("Work") {
		t.Fatal("the folders did not open the way they were left")
	}
}

func TestClickingTheNameKeepsEditingIt(t *testing.T) {
	screen := newScreen(t, "Clients")
	screen.click(addFolder, pointer.ButtonPrimary)
	screen.click(firstRow, pointer.ButtonPrimary)

	if !screen.app.tools.hosts.EditingFolder() {
		t.Fatal("clicking the name closed it")
	}

	screen.router.Queue(key.EditEvent{Text: "New"})
	screen.router.Queue(key.Event{Name: key.NameReturn, State: key.Press})
	screen.settle()

	if got := screen.app.vault.Snapshot().AllFolders(); len(got) != 2 || got[1] != "New" {
		t.Fatalf("got %v, want the new folder", got)
	}
}

func TestSplitTabsRestoreTheFocusedPane(t *testing.T) {
	screen := newScreen(t)
	app := screen.app
	app.settings.RestoreTabs = true
	left := app.newLocalPane(shell.Profile{Name: "left", Command: []string{missingShell}})
	right := app.newLocalPane(shell.Profile{Name: "right", Command: []string{missingShell}})
	app.ws.tabs = []*Tab{{root: &node{vertical: true, ratio: 0.5, first: &node{pane: left}, second: &node{pane: right}}, active: right}}
	path := filepath.Join(t.TempDir(), sessionFile)
	app.saveTabsTo(path)
	app.ws.closeAll()
	app.restoreTabsFrom(path)
	t.Cleanup(app.ws.closeAll)

	if got := app.ws.tabs[0].active.origin.Title; got != "right" {
		t.Fatalf("got %q focused, want right", got)
	}
}
