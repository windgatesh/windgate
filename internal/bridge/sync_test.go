package bridge

import (
	"errors"
	"html"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/windgatesh/windgate/internal/core/signin"
	"github.com/windgatesh/windgate/internal/syncserver"
	"github.com/windgatesh/windgate/internal/syncserver/db"
)

const (
	envLiveServer   = "WINDGATE_TEST_SYNC_URL"
	envLiveProvider = "WINDGATE_TEST_SYNC_PROVIDER"
	syncKey         = "only the devices know this"
)

var (
	formAction  = regexp.MustCompile(`<form[^>]*\saction="([^"]*)"`)
	errRedirect = errors.New("back to the app")
)

func syncServer(t *testing.T) string {
	t.Helper()

	if live := os.Getenv(envLiveServer); live != "" {
		return live
	}

	pool, err := db.Open(t.Context(), filepath.Join(t.TempDir(), "sync.db"))

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { pool.Close() })
	listening := httptest.NewUnstartedServer(nil)
	address := "http://" + listening.Listener.Addr().String()
	config := syncserver.Config{URL: address, Accounts: true, TokenLifetime: testTimeout * 60}
	server, err := syncserver.New(t.Context(), syncserver.Options{Config: config, Pool: pool, Log: slog.New(slog.DiscardHandler)})

	if err != nil {
		t.Fatal(err)
	}

	if err := syncserver.NewAccounts(pool, address).Add(t.Context(), "ana", testPassword); err != nil {
		t.Fatal(err)
	}

	listening.Config.Handler = server.Handler()
	listening.Start()
	t.Cleanup(listening.Close)
	return address
}

func browse(t *testing.T, link string) string {
	t.Helper()
	jar, err := cookiejar.New(nil)

	if err != nil {
		t.Fatal(err)
	}

	back := ""
	client := &http.Client{Jar: jar, CheckRedirect: func(request *http.Request, _ []*http.Request) error {
		if request.URL.Scheme == signin.AppScheme {
			back = request.URL.String()
			return errRedirect
		}

		return nil
	}}
	response, err := client.Get(link)

	if err != nil {
		t.Fatal(err)
	}

	page, err := io.ReadAll(response.Body)
	response.Body.Close()

	if err != nil {
		t.Fatal(err)
	}

	if found := formAction.FindSubmatch(page); found != nil {
		link = html.UnescapeString(string(found[1]))
	}

	response, err = client.PostForm(link, url.Values{"username": {"ana"}, "password": {testPassword}})

	if err == nil {
		response.Body.Close()
	}

	if back == "" {
		t.Fatalf("the browser never came back to the app: %v", err)
	}

	return back
}

func (test *harness) signIn(address string) {
	test.t.Helper()
	found := test.run("sync.find", map[string]string{"address": address})

	for _, provider := range found["providers"].([]any) {
		if name := os.Getenv(envLiveProvider); name != "" && provider.(map[string]any)["name"] != name {
			continue
		}

		opened := test.run("sync.begin", map[string]any{"server": found["server"], "provider": provider})
		test.run("sync.finish", map[string]any{"link": browse(test.t, opened["link"].(string))})
		return
	}

	test.t.Fatalf("no way to sign in: %v", found)
}

func (test *harness) sync() map[string]any {
	test.t.Helper()
	return test.run("state", nil)["sync"].(map[string]any)
}

func (test *harness) hostNamed(label string) map[string]any {
	test.t.Helper()

	for _, host := range test.run("state", nil)["hosts"].([]any) {
		if found := host.(map[string]any); found["label"] == label {
			return found
		}
	}

	test.t.Fatalf("host %s is missing", label)
	return nil
}

func (test *harness) setUser(label, username, password string) {
	test.t.Helper()
	host := test.hostNamed(label)
	host["username"], host["password"] = username, password
	test.run("host.save", host)
}

func TestTwoPhonesSyncThroughTheServer(t *testing.T) {
	address := syncServer(t)
	label := "web " + t.Name()
	first := newHarness(t)
	first.signIn(address)

	if status := first.sync()["status"]; status != syncNeedsKey {
		t.Fatalf("got %v after signing in, want the key to be asked", status)
	}

	first.run("host.save", map[string]any{"label": label, "address": "10.0.0.1", "username": "root", "auth": "password", "password": "one"})
	first.run("sync.turnOn", map[string]string{"key": syncKey, "repeat": syncKey})

	second := newHarness(t)
	second.signIn(address)

	if found := second.run("sync.check", nil)["found"]; found != true {
		t.Fatal("the second phone must find the vault of the first")
	}

	if problem := second.try("sync.turnOn", map[string]string{"key": "another key entirely"})["error"]; problem == nil {
		t.Fatal("a wrong key must be refused")
	}

	second.run("sync.turnOn", map[string]string{"key": syncKey})
	second.setUser(label, "second", "two")
	second.run("sync.now", nil)
	first.setUser(label, "first", "three")
	first.run("sync.now", nil)

	conflicts := first.sync()["conflicts"].([]any)

	if len(conflicts) != 1 {
		t.Fatalf("got %v, want one conflict", conflicts)
	}

	if text := string(first.Call("state", []byte("{}"))); strings.Contains(text, `"two"`) || strings.Contains(text, `"three"`) {
		t.Fatal("a conflict must not show passwords")
	}

	key := conflicts[0].(map[string]any)["key"].(string)
	first.run("sync.resolve", map[string]any{"choices": map[string]bool{key: true}})

	if got := first.hostNamed(label)["username"]; got != "second" {
		t.Fatalf("got %v, want the version of the other phone", got)
	}

	first.run("sync.signOut", nil)

	if status := first.sync()["status"]; status != syncOff {
		t.Fatalf("got %v after signing out", status)
	}

	first.hostNamed(label)
}

func TestCancelledSignInIgnoresTheLateAnswer(t *testing.T) {
	address := syncServer(t)
	test := newHarness(t)
	found := test.run("sync.find", map[string]string{"address": address})
	opened := test.run("sync.begin", map[string]any{"server": found["server"], "provider": found["providers"].([]any)[0]})
	back := browse(t, opened["link"].(string))
	test.run("sync.cancel", nil)

	if problem := test.try("sync.finish", map[string]string{"link": back})["error"]; problem == nil {
		t.Fatal("an answer after cancelling must be refused")
	}

	if status := test.sync()["status"]; status != syncOff {
		t.Fatalf("got %v, want signed out", status)
	}
}
