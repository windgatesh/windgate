package plugin

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	waitLimit = 10 * time.Second
	testTheme = `{"name":"Ocean","colors":{"window":"#101820","content":"#0a1016","text":"#e0f0ff"}}`
)

type fakeHost struct {
	mu      sync.Mutex
	locked  bool
	sent    []string
	notices []string
	copied  string
}

func (host *fakeHost) Locked() bool {
	host.mu.Lock()
	defer host.mu.Unlock()
	return host.locked
}

func (host *fakeHost) Version() string { return "1.2.0" }

func (host *fakeHost) Sessions() []Session {
	return []Session{{ID: "one", Kind: KindSSH, State: "connected", Active: true, Title: "web", Address: "10.0.0.1", User: "root", Port: 22, HostID: "h1"}}
}

func (host *fakeHost) Hosts() []SavedHost {
	return []SavedHost{{ID: "h1", Label: "web", Tags: []string{"prod"}}}
}

func (host *fakeHost) Send(id, text string) error {
	host.mu.Lock()
	defer host.mu.Unlock()
	host.sent = append(host.sent, id+":"+text)
	return nil
}

func (host *fakeHost) Run(_ context.Context, _, command string) (RunResult, error) {
	return RunResult{Output: "ran " + command}, nil
}

func (host *fakeHost) Connect(string) error  { return ErrNoHost }
func (host *fakeHost) Theme() string         { return "midnight" }
func (host *fakeHost) SetTheme(string) error { return nil }

func (host *fakeHost) Notify(_, kind, title, message string) {
	host.mu.Lock()
	defer host.mu.Unlock()
	host.notices = append(host.notices, kind+"|"+title+"|"+message)
}

func (host *fakeHost) Copy(text string) {
	host.mu.Lock()
	defer host.mu.Unlock()
	host.copied = text
}

func (host *fakeHost) last() string {
	host.mu.Lock()
	defer host.mu.Unlock()

	if len(host.notices) == 0 {
		return ""
	}

	return host.notices[len(host.notices)-1]
}

func manifestText(id, extra string) string {
	return `{"id":"` + id + `","name":"Test","version":"1.0.0","api":1,"description":"A test","author":"Me"` + extra + `}`
}

func scripted(t *testing.T, permissions, script string) Package {
	t.Helper()
	pack, err := NewPackage(map[string][]byte{
		ManifestFile: []byte(manifestText("test-plugin", `,"main":"main.lua"`+permissions)),
		"main.lua":   []byte(script),
	})

	if err != nil {
		t.Fatal(err)
	}

	return pack
}

func openManager(t *testing.T, host *fakeHost) *Manager {
	t.Helper()
	manager := Open(Options{Root: t.TempDir(), Host: host})
	t.Cleanup(func() {
		runs := manager.running()
		manager.Close()

		for _, run := range runs {
			waitFor(t, "the log to close", func() bool {
				return os.RemoveAll(filepath.Join(manager.dataOf(run.manifest.ID))) == nil
			})
		}
	})
	return manager
}

func installScript(t *testing.T, manager *Manager, permissions, script string) {
	t.Helper()
	pack := scripted(t, permissions, script)

	if err := manager.Install(pack, pack.Manifest.Access(), false); err != nil {
		t.Fatal(err)
	}
}

func waitFor(t *testing.T, what string, ready func() bool) {
	t.Helper()

	for deadline := time.Now().Add(waitLimit); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		if ready() {
			return
		}
	}

	t.Fatalf("timed out waiting for %s", what)
}

func TestCommandReceivesTheSessionAndSelection(t *testing.T) {
	host := &fakeHost{}
	manager := openManager(t, host)
	installScript(t, manager, `,"permissions":["terminal.write","terminal.read","sessions","run"]`, `
		windgate.command{title = "Echo", menu = true, run = function(session, selection)
			session:send("echo " .. selection)
			local result = session:run("uptime")
			windgate.notify(session.title, result.output, "success")
		end}`)
	waitFor(t, "the command", func() bool { return len(manager.Commands()) == 1 })
	manager.Commands()[0].Run(&host.Sessions()[0], "hello")
	waitFor(t, "the notice", func() bool { return host.last() == "success|web|ran uptime" })

	if !slices.Equal(host.sent, []string{"one:echo hello"}) {
		t.Errorf("got %q", host.sent)
	}
}

func TestMissingPermissionsHideDataAndStopCalls(t *testing.T) {
	for name, script := range map[string]string{
		"hosts":    `windgate.hosts()`,
		"sessions": `windgate.sessions()`,
		"copy":     `windgate.copy("x")`,
		"fetch":    `windgate.fetch("https://example.com")`,
		"output":   `windgate.on("output", function() end)`,
	} {
		t.Run(name, func(t *testing.T) {
			manager := openManager(t, &fakeHost{})
			installScript(t, manager, "", script)
			waitFor(t, "the error", func() bool { return strings.Contains(manager.Items()[0].Problem, "permission") })
		})
	}

	host := &fakeHost{}
	manager := openManager(t, host)
	installScript(t, manager, "", `windgate.command{title = "Look", run = function(session, selection)
		windgate.notify(tostring(session.address) .. tostring(selection) .. tostring(pcall(session.send, session, "rm")))
	end}`)
	waitFor(t, "the command", func() bool { return len(manager.Commands()) == 1 })
	manager.Commands()[0].Run(&host.Sessions()[0], "secret")
	waitFor(t, "the notice", func() bool { return host.last() != "" })

	if got := host.last(); got != "info|nilnilfalse|" || len(host.sent) > 0 {
		t.Errorf("got %q and %q", got, host.sent)
	}
}

func TestSandboxHasNoWayOut(t *testing.T) {
	host := &fakeHost{}
	manager := openManager(t, host)
	installScript(t, manager, "", `
		local found = {}
		for _, name in ipairs({"io", "debug", "package", "dofile", "loadfile", "load", "loadstring", "getfenv", "setfenv", "channel", "coroutine"}) do
			if _G[name] ~= nil then table.insert(found, name) end
		end
		for _, name in ipairs({"execute", "getenv", "remove", "rename", "exit", "tmpname"}) do
			if os[name] ~= nil then table.insert(found, "os." .. name) end
		end
		if pcall(string.rep, "x", 1e9) or pcall(("x").rep, "x", 1e9) then table.insert(found, "rep") end
		if pcall(string.format, "%999999999d", 1) then table.insert(found, "format") end
		if pcall(require, "..secrets") then table.insert(found, "require") end
		windgate.notify("found", table.concat(found, ",") .. string.format("%05.1f 20260101", 1.5))`)
	waitFor(t, "the notice", func() bool { return host.last() != "" })

	if got := host.last(); got != "info|found|001.5 20260101" {
		t.Errorf("got %q", got)
	}
}

func TestEndlessLoopIsStopped(t *testing.T) {
	manager := openManager(t, &fakeHost{})
	installScript(t, manager, "", `while true do pcall(function() while true do end end) end`)
	waitFor(t, "the plugin to stop", func() bool {
		item := manager.Items()[0]
		return !item.Running && item.Problem == errTooSlow.Error()
	})
}

func TestLockedWindgateSharesNothing(t *testing.T) {
	host := &fakeHost{locked: true}
	manager := openManager(t, host)
	installScript(t, manager, `,"permissions":["hosts","terminal.read"]`, `
		windgate.on("output", function() windgate.notify("leak") end)
		local hosts, problem = windgate.hosts()
		windgate.notify(tostring(hosts), problem)`)
	waitFor(t, "the notice", func() bool { return host.last() != "" })
	manager.Emit(Event{Name: EventOutput, Line: "password"})
	time.Sleep(50 * time.Millisecond)

	if got := host.last(); got != "info|nil|Windgate is locked" {
		t.Errorf("got %q", got)
	}
}

func TestStorageSurvivesARestart(t *testing.T) {
	host := &fakeHost{}
	manager := openManager(t, host)
	installScript(t, manager, "", `
		local seen = windgate.storage.get("seen") or {count = 0}
		seen.count = seen.count + 1
		windgate.storage.set("seen", seen)
		windgate.notify("seen", tostring(seen.count))`)
	waitFor(t, "the first run", func() bool { return host.last() == "info|seen|1" })
	manager.Reload()
	waitFor(t, "the second run", func() bool { return host.last() == "info|seen|2" })
}

func TestTimersAndModules(t *testing.T) {
	host := &fakeHost{}
	manager := openManager(t, host)
	pack, err := NewPackage(map[string][]byte{
		ManifestFile:     []byte(manifestText("timed", `,"main":"main.lua"`)),
		"main.lua":       []byte(`local text = require("lib.text"); windgate.after(1, function() windgate.notify(text.greet()) end)`),
		"lib/text.lua":   []byte(`return {greet = function() return "hello" end}`),
		"docs/README.md": []byte("read me"),
	})

	if err != nil {
		t.Fatal(err)
	}

	if err := manager.Install(pack, Access{}, false); err != nil {
		t.Fatal(err)
	}

	waitFor(t, "the timer", func() bool { return host.last() == "info|hello|" })
}

func TestInstallNeedsApprovalAndAnUpdateAsksAgain(t *testing.T) {
	manager := openManager(t, &fakeHost{})
	pack := scripted(t, `,"permissions":["hosts"]`, ``)

	if err := manager.Install(pack, Access{}, false); !errors.Is(err, ErrApproval) {
		t.Fatalf("got %v, want %v", err, ErrApproval)
	}

	installScript(t, manager, "", ``)
	wider := manifestText("test-plugin", `,"main":"main.lua","permissions":["run"]`)

	if err := os.WriteFile(filepath.Join(manager.folderOf("test-plugin"), ManifestFile), []byte(wider), filePerm); err != nil {
		t.Fatal(err)
	}

	manager.Reload()

	if item := manager.Items()[0]; item.Running || item.Approved || !item.Enabled {
		t.Errorf("got %+v", item)
	}
}

func TestDisabledAndRemovedPluginsLeaveNoThemes(t *testing.T) {
	manager := openManager(t, &fakeHost{})
	pack, err := ReadPackage("Ocean.json", []byte(testTheme))

	if err != nil {
		t.Fatal(err)
	}

	if err := manager.Install(pack, Access{}, false); err != nil {
		t.Fatal(err)
	}

	if themes := manager.Themes(); len(themes) != 1 || themes[0].ID != "theme-ocean/ocean" {
		t.Fatalf("got %+v", themes)
	}

	if err := manager.Disable("theme-ocean"); err != nil {
		t.Fatal(err)
	}

	if len(manager.Themes()) != 0 {
		t.Error("a disabled plugin still adds its themes")
	}

	if err := manager.Remove("theme-ocean"); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(manager.folderOf("theme-ocean")); !errors.Is(err, os.ErrNotExist) || len(manager.Items()) != 0 {
		t.Errorf("the plugin is still there: %v", err)
	}
}

func TestADamagedStateIsReported(t *testing.T) {
	root := t.TempDir()

	if err := os.WriteFile(filepath.Join(root, stateFile), []byte("{"), filePerm); err != nil {
		t.Fatal(err)
	}

	if manager := Open(Options{Root: root, Host: &fakeHost{}}); manager.Err() == nil {
		t.Error("a damaged file was read as if there were no plugins")
	}
}

func zipped(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var out bytes.Buffer
	writer := zip.NewWriter(&out)

	for name, content := range files {
		entry, err := writer.Create(name)

		if err != nil {
			t.Fatal(err)
		}

		if _, err := entry.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}

	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	return out.Bytes()
}

func TestUnsafeArchivesAreRefused(t *testing.T) {
	manifest := manifestText("bad", `,"themes":["a.json"]`)

	for _, name := range []string{"../evil.lua", "/evil.lua", `..\evil.lua`, "C:/evil.lua", "con.txt", "a.json:stream", "A.JSON", "trailing."} {
		data := zipped(t, map[string]string{ManifestFile: manifest, "a.json": testTheme, name: "x"})

		if _, err := ReadPackage("bad.zip", data); !errors.Is(err, ErrUnsafeFile) {
			t.Errorf("%s: got %v, want %v", name, err, ErrUnsafeFile)
		}
	}

	if _, err := ReadPackage("big.zip", zipped(t, map[string]string{"big": strings.Repeat("0", maxUnpacked+1)})); !errors.Is(err, ErrTooLarge) {
		t.Errorf("got %v, want %v", err, ErrTooLarge)
	}
}

func TestArchiveWithOneRootFolderIsRead(t *testing.T) {
	data := zipped(t, map[string]string{"ocean-main/plugin.json": manifestText("ocean", `,"themes":["a.json"]`), "ocean-main/a.json": testTheme})

	if pack, err := ReadPackage("ocean.zip", data); err != nil || pack.Manifest.ID != "ocean" {
		t.Errorf("got %+v, %v", pack.Manifest, err)
	}
}

func TestVSCodeExtensionBecomesAThemePlugin(t *testing.T) {
	data := zipped(t, map[string]string{
		"extension.vsixmanifest": "<xml/>",
		"extension/package.json": `{"name":"night-shift","publisher":"Some.One","version":"2.1.0","displayName":"%name%","description":"Dark","contributes":{"themes":[
			{"label":"Night Shift","uiTheme":"vs-dark","path":"./themes/night.json"},
			{"label":"Night Shift","uiTheme":"vs-dark","path":"./themes/soft.json"},
			{"label":"Gone","uiTheme":"vs-dark","path":"./themes/gone.json"}]}}`,
		"extension/themes/night.json": `{"colors":{"editor.background":"#101010","editor.foreground":"#eeeeee"}}`,
		"extension/themes/soft.json":  `{"include":"./night.json","colors":{"editor.background":"#202020"}}`,
		"extension/icon.png":          "png",
	})
	pack, err := ReadPackage("night.vsix", data)

	if err != nil {
		t.Fatal(err)
	}

	themes, err := pack.AppThemes()

	if err != nil {
		t.Fatal(err)
	}

	if pack.Manifest.ID != "vscode-some-one-night-shift" || pack.Manifest.Name != "night-shift" || len(themes) != 2 || themes[1].Content != 0x202020 {
		t.Errorf("got %+v and %+v", pack.Manifest, themes)
	}
}

func TestManifestProblemsAreNamed(t *testing.T) {
	for extra, want := range map[string]string{
		``:                                       "main, themes or schemes",
		`,"main":"../x.lua"`:                     "main",
		`,"main":"m.lua","permissions":["root"]`: "unknown permission",
		`,"main":"m.lua","permissions":["network"]`:                                  "go together",
		`,"main":"m.lua","network":["example.com"]`:                                  "go together",
		`,"main":"m.lua","permissions":["network"],"network":["*"]`:                  "sites",
		`,"main":"m.lua","permissions":["network"],"network":["https://a.com/path"]`: "sites",
		`,"themes":["/etc/passwd"]`:                                                  "inside the plugin",
		`,"themes":["a.json"],"homepage":"javascript:alert(1)"`:                      "homepage",
	} {
		if _, err := ParseManifest([]byte(manifestText("test", extra))); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v, want %q", extra, err, want)
		}
	}

	if _, err := ParseManifest([]byte(`{"id":"next","api":2}`)); !errors.Is(err, ErrNewerAPI) {
		t.Errorf("got %v, want %v", err, ErrNewerAPI)
	}
}

func TestNetworkReachesOnlyTheListedSites(t *testing.T) {
	access := Access{Network: []string{"api.example.com"}}

	for link, want := range map[string]bool{
		"https://api.example.com/v1":      true,
		"https://API.example.com:443/v1":  true,
		"http://api.example.com/v1":       false,
		"https://api.example.com:8443/":   false,
		"https://api.example.com.evil.io": false,
		"https://user@api.example.com/":   false,
		"https://127.0.0.1/":              false,
	} {
		parsed, err := url.Parse(link)

		if err != nil {
			t.Fatal(err)
		}

		if got := access.reaches(parsed); got != want {
			t.Errorf("%s: got %v, want %v", link, got, want)
		}
	}
}

func TestMarketDownloadsAreVerified(t *testing.T) {
	pack := scripted(t, `,"permissions":["hosts"]`, `print("hi")`)
	data, archives, err := BuildIndex([]Package{pack}, nil)

	if err != nil {
		t.Fatal(err)
	}

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path == "/"+IndexFile {
			writer.Write(data)
			return
		}

		writer.Write(archives[strings.TrimPrefix(request.URL.Path, "/")])
	}))
	defer server.Close()
	market := NewMarket(server.URL)
	catalog, err := market.List(t.Context())
	listings := catalog.Plugins

	if err != nil || len(listings) != 1 {
		t.Fatalf("got %+v, %v", listings, err)
	}

	if got, err := market.Download(t.Context(), listings[0]); err != nil || got.Manifest.ID != pack.Manifest.ID {
		t.Errorf("got %+v, %v", got.Manifest, err)
	}

	quiet := listings[0]
	quiet.Permissions = nil

	if _, err := market.Download(t.Context(), quiet); !errors.Is(err, ErrChecksum) {
		t.Errorf("a listing that hides a permission: got %v, want %v", err, ErrChecksum)
	}

	archives[listings[0].Archive] = append(archives[listings[0].Archive], 0)

	if _, err := market.Download(t.Context(), listings[0]); !errors.Is(err, ErrChecksum) {
		t.Errorf("got %v, want %v", err, ErrChecksum)
	}
}

func FuzzReadPackage(f *testing.F) {
	f.Add("a.json", []byte(testTheme))
	f.Add("a.zip", []byte("PK"))
	f.Add("a.vsix", []byte("PK"))

	f.Fuzz(func(t *testing.T, name string, data []byte) {
		pack, err := ReadPackage(name, data)

		if err != nil {
			return
		}

		for file := range pack.Files {
			if !filepath.IsLocal(filepath.FromSlash(file)) {
				t.Fatalf("unsafe file %q", file)
			}
		}
	})
}

func FuzzManifest(f *testing.F) {
	f.Add([]byte(manifestText("test", `,"themes":["a.json"]`)))

	f.Fuzz(func(t *testing.T, data []byte) {
		manifest, err := ParseManifest(data)

		if err == nil && !ValidID(manifest.ID) {
			t.Fatalf("accepted id %q", manifest.ID)
		}
	})
}

func FuzzParseIndex(f *testing.F) {
	f.Add([]byte(`{"format":1,"plugins":[],"withdrawn":[{"id":"bad-one","reason":"It sends data away."}]}`))
	f.Fuzz(func(_ *testing.T, data []byte) { ParseIndex(data) })
}
