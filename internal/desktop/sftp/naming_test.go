package sftp

import (
	"image"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/windgatesh/windgate/internal/common/fonts"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/common/theme"
	"github.com/windgatesh/windgate/internal/core/sshx"
)

type drawnHost struct {
	*fakeHost
	ui *kit.Kit
}

func (host drawnHost) Kit() *kit.Kit { return host.ui }

func nameEntry(t *testing.T, panel *Panel, host drawnHost, name string) {
	t.Helper()
	router := new(input.Router)
	frame := func() {
		gtx := layout.Context{Ops: new(op.Ops), Now: time.Now(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Source: router.Source(), Constraints: layout.Exact(image.Pt(300, 40))}

		if panel.naming.active {
			panel.newFolderRow(host, gtx)
		}

		router.Frame(gtx.Ops)
	}
	frame()
	frame()
	panel.naming.field.Editor().SetText(name)
	router.Queue(key.Event{Name: key.NameReturn, State: key.Press})
	frame()
}

func listed(t *testing.T, conn *sftpConn, name string) bool {
	t.Helper()

	for range 100 {
		if _, entries, loading, _ := conn.snapshot(); !loading && indexOf(entries, name) >= 0 {
			return true
		}

		time.Sleep(10 * time.Millisecond)
	}

	return false
}

func TestNamingCreatesAndRenamesInPlace(t *testing.T) {
	panel, fake, conn := remote(t)
	shaper, _ := fonts.Load()
	host := drawnHost{fake, kit.New(theme.Build("midnight", theme.Options{}), shaper)}
	conn.cwd, conn.target = "/", "/"

	panel.startFolder(host, conn, "/")
	nameEntry(t, panel, host, "site")

	if !listed(t, conn, "site") {
		t.Fatal("the new folder is not listed")
	}

	_, entries, _, _ := conn.snapshot()
	panel.selectFresh(conn, entries)

	if !panel.sel.has("site") {
		t.Fatal("the new folder is not selected")
	}

	panel.startRename(host, conn, "/", sshx.Entry{Name: "site", IsDir: true})
	nameEntry(t, panel, host, "web")

	if !listed(t, conn, "web") {
		t.Fatal("the renamed folder is not listed")
	}

	panel.startFolder(host, conn, "/")
	nameEntry(t, panel, host, "web")

	if !panel.naming.active {
		t.Fatal("a taken name should keep the field open")
	}
}

func TestNameProblem(t *testing.T) {
	entries := []sshx.Entry{{Name: "web"}}

	for name, want := range map[string]bool{"site": false, ".env": false, "Web": false, "web": true, "a/b": true, ".": true, "..": true} {
		if got := nameProblem(name, entries) != ""; got != want {
			t.Errorf("%q: got rejected %v, want %v", name, got, want)
		}
	}
}
