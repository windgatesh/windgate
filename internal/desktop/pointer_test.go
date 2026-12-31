package desktop

import (
	"fmt"
	"image"
	"path/filepath"
	"slices"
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
	"github.com/windgatesh/windgate/internal/common/theme"
	"github.com/windgatesh/windgate/internal/core/vault"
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
	app.settingsTab = pageTab{}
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
	screen.app.stepRecolor(gtx)
	screen.app.syncVault()
	screen.app.kit.ReadPointer(gtx)
	screen.app.underModal(gtx)
	screen.app.kit.TrackPointer(gtx)
	screen.router.Frame(gtx.Ops)
}

func (screen *screen) modalFrame() {
	screen.ops.Reset()
	screen.now = screen.now.Add(16 * time.Millisecond)
	gtx := layout.Context{Ops: &screen.ops, Now: screen.now, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Source: screen.router.Source(), Constraints: layout.Exact(image.Pt(1100, 700))}
	screen.app.underModal(gtx.Disabled())
	screen.app.layoutModal(gtx)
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

func (screen *screen) drag(from, to f32.Point) {
	for _, step := range []pointer.Event{
		{Kind: pointer.Move, Position: from},
		{Kind: pointer.Press, Buttons: pointer.ButtonPrimary, Position: from},
		{Kind: pointer.Move, Buttons: pointer.ButtonPrimary, Position: from.Sub(f32.Pt(0, 10))},
		{Kind: pointer.Move, Buttons: pointer.ButtonPrimary, Position: to},
		{Kind: pointer.Release, Position: to},
	} {
		step.Source, step.Time = pointer.Mouse, time.Duration(screen.now.UnixNano())
		screen.router.Queue(step)
		screen.frame()

		for range 5 {
			screen.frame()
		}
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

func TestDraggingAHostMovesItToTheFolder(t *testing.T) {
	screen := newScreen(t, "Clients")

	if _, err := screen.app.vault.SaveHost(vault.Host{Address: "10.20.30.40", Username: "root"}); err != nil {
		t.Fatal(err)
	}

	screen.settle()
	hostRow := firstRow.Add(f32.Pt(0, float32(screen.app.kit.Th.RowHeight)))

	screen.drag(hostRow, firstRow)

	if got := screen.app.vault.Snapshot().Hosts[0].Group; got != "Clients" {
		t.Fatalf("got the host in %q, want Clients", got)
	}
}

func TestDraggingAHostReordersTheList(t *testing.T) {
	screen := newScreen(t)

	for _, name := range []string{"alpha", "beta", "gamma"} {
		if _, err := screen.app.vault.SaveHost(vault.Host{Label: name, Address: "10.20.30.40", Username: "root"}); err != nil {
			t.Fatal(err)
		}
	}

	screen.settle()
	row := func(index int) f32.Point {
		return firstRow.Add(f32.Pt(0, float32(index)*float32(screen.app.kit.Th.RowHeight)))
	}

	check := func(want ...string) {
		t.Helper()
		hosts := screen.app.vault.Snapshot().Hosts
		vault.SortHosts(hosts)
		var got []string

		for _, host := range hosts {
			got = append(got, host.Label)
		}

		if !slices.Equal(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	}

	screen.drag(row(1), row(0).Sub(f32.Pt(0, 8)))
	check("beta", "alpha", "gamma")
	screen.drag(row(0), row(5))
	check("alpha", "gamma", "beta")
	screen.drag(row(2), row(0).Sub(f32.Pt(0, 8)))
	check("beta", "alpha", "gamma")
}

func TestLosingThePointerPutsTheHostBack(t *testing.T) {
	const mouse = pointer.ID(1)
	screen := newScreen(t)

	for _, name := range []string{"alpha", "beta"} {
		if _, err := screen.app.vault.SaveHost(vault.Host{Label: name, Address: "10.20.30.40", Username: "root"}); err != nil {
			t.Fatal(err)
		}
	}

	screen.settle()
	second := firstRow.Add(f32.Pt(0, float32(screen.app.kit.Th.RowHeight)))
	above := firstRow.Sub(f32.Pt(0, 8))
	send := func(kind pointer.Kind, buttons pointer.Buttons, at f32.Point) {
		screen.router.Queue(pointer.Event{Kind: kind, Buttons: buttons, Position: at, PointerID: mouse, Source: pointer.Mouse, Time: time.Duration(screen.now.UnixNano())})
		screen.settle()
	}

	lift := func() {
		send(pointer.Move, 0, second)
		send(pointer.Press, pointer.ButtonPrimary, second)
		send(pointer.Move, pointer.ButtonPrimary, second.Sub(f32.Pt(0, 10)))
		send(pointer.Move, pointer.ButtonPrimary, above)
	}

	lift()
	screen.router.Queue(pointer.Event{Kind: pointer.Cancel})
	screen.settle()

	if screen.app.tools.hosts.Carrying() {
		t.Fatal("the host is still in the air")
	}

	if data := screen.app.vault.Snapshot(); data.IsArranged() {
		t.Fatal("the host was placed without letting go")
	}

	lift()
	send(pointer.Release, 0, above)

	if data := screen.app.vault.Snapshot(); !data.IsArranged() {
		t.Fatal("the next drag did nothing")
	}
}

func TestDraggingAFolderMovesItIntoTheOther(t *testing.T) {
	screen := newScreen(t, "Clients", "Work", "Work/Acme")
	screen.drag(firstRow.Add(f32.Pt(0, float32(screen.app.kit.Th.RowHeight))), firstRow)

	if got := screen.app.vault.Snapshot().AllFolders(); !slices.Contains(got, "Clients/Work/Acme") {
		t.Fatalf("got %v, want Work and its folder inside Clients", got)
	}
}

func TestDraggingToTheEdgeScrollsTheList(t *testing.T) {
	screen := newScreen(t)

	for index := range 60 {
		if _, err := screen.app.vault.SaveHost(vault.Host{Label: fmt.Sprintf("host-%02d", index), Address: "10.20.30.40", Username: "root"}); err != nil {
			t.Fatal(err)
		}
	}

	screen.settle()
	bottom := f32.Pt(firstRow.X, 690)
	move := func(kind pointer.Kind, buttons pointer.Buttons, at f32.Point) {
		screen.router.Queue(pointer.Event{Kind: kind, Buttons: buttons, Position: at, Source: pointer.Mouse, Time: time.Duration(screen.now.UnixNano())})
		screen.frame()
	}

	move(pointer.Move, 0, firstRow)
	move(pointer.Press, pointer.ButtonPrimary, firstRow)
	move(pointer.Move, pointer.ButtonPrimary, firstRow.Add(f32.Pt(0, 10)))
	move(pointer.Move, pointer.ButtonPrimary, bottom)

	for range 5 {
		screen.settle()
	}

	move(pointer.Release, 0, bottom)
	screen.settle()
	hosts := screen.app.vault.Snapshot().Hosts
	vault.SortHosts(hosts)

	if got := slices.IndexFunc(hosts, func(host vault.Host) bool { return host.Label == "host-00" }); got < 55 {
		t.Fatalf("got the first host in place %d, want it near the end", got)
	}
}

func TestDraggingAFolderReordersTheList(t *testing.T) {
	screen := newScreen(t, "Alpha", "Beta", "Gamma/Inner")
	tall := float32(screen.app.kit.Th.RowHeight)
	edge := f32.Pt(0, tall/2-3)
	row := func(index int) f32.Point { return firstRow.Add(f32.Pt(0, float32(index)*tall)) }

	check := func(want ...string) {
		t.Helper()

		if got := screen.app.vault.Snapshot().AllFolders(); !slices.Equal(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	}

	screen.drag(row(1), row(0).Sub(edge))
	check("Beta", "Alpha", "Gamma", "Gamma/Inner")
	screen.drag(row(2), row(0).Sub(edge))
	check("Gamma", "Gamma/Inner", "Beta", "Alpha")
	screen.drag(row(1), row(2).Sub(edge))
	check("Gamma", "Beta", "Inner", "Alpha")
}

func TestSettingsRecolorTheWindowLittleByLittle(t *testing.T) {
	screen := newScreen(t)
	before := screen.app.th().Window
	changed := screen.app.Settings()
	changed.Theme = theme.Paper
	screen.app.UpdateSettings(changed)
	screen.frame()
	screen.frame()
	during := screen.app.th().Window
	screen.settle()
	after := screen.app.th().Window

	if during == before || during == after || after != screen.app.buildTheme().Window {
		t.Fatalf("got %v, %v, %v, want a step between the two themes", before, during, after)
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
