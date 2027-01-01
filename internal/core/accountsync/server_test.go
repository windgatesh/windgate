package accountsync

import (
	"context"
	"database/sql"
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
	"time"

	"github.com/windgatesh/server/server"
	"github.com/windgatesh/server/server/db"
	"github.com/windgatesh/windgate/internal/core/cloudsync"
	"github.com/windgatesh/windgate/internal/core/signin"
	"github.com/windgatesh/windgate/internal/core/sso"
	"github.com/windgatesh/windgate/internal/core/vault"
	"github.com/windgatesh/windgate/internal/core/version"
)

const (
	envLiveServer   = "WINDGATE_TEST_SYNC_URL"
	envLiveProvider = "WINDGATE_TEST_SYNC_PROVIDER"
	testPassword    = "correct horse battery"
	testLifetime    = 10 * time.Minute
	syncKey         = "only the devices know this"
)

var formAction = regexp.MustCompile(`<form[^>]*\saction="([^"]*)"`)

type person struct{ name string }

func testServer(t *testing.T) (string, sso.Provider) {
	t.Helper()

	address := os.Getenv(envLiveServer)

	if address == "" {
		address, _ = localServer(t)
	}

	providers, err := sso.Providers(t.Context(), address)

	if err != nil {
		t.Fatal(err)
	}

	for _, provider := range providers {
		if name := os.Getenv(envLiveProvider); name == "" || provider.Name == name {
			return address, provider
		}
	}

	t.Fatalf("got %+v, want the provider asked for", providers)
	return "", sso.Provider{}
}

func localServer(t *testing.T) (string, *sql.DB) {
	t.Helper()

	pool, err := db.Open(t.Context(), filepath.Join(t.TempDir(), "sync.db"))

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { pool.Close() })
	listening := httptest.NewUnstartedServer(nil)
	address := "http://" + listening.Listener.Addr().String()
	config := server.Config{Mode: server.Business, Organization: "Acme", URL: address, Accounts: true, TokenLifetime: testLifetime}
	vaults, err := server.New(t.Context(), server.Options{Config: config, Pool: pool, Log: slog.New(slog.DiscardHandler)})

	if err != nil {
		t.Fatal(err)
	}

	accounts := server.NewAccounts(pool, address)

	for _, name := range []string{"ana", "bruno"} {
		if err := accounts.Add(t.Context(), name, testPassword); err != nil {
			t.Fatal(err)
		}
	}

	listening.Config.Handler = vaults.Handler()
	listening.Start()
	t.Cleanup(listening.Close)
	return address, pool
}

func (person person) browser(t *testing.T) signin.Browser {
	return signin.Browser{Listen: signin.Loopback, Open: func(link string) {
		go func() {
			if err := person.signIn(link); err != nil {
				t.Error(err)
			}
		}()
	}}
}

func (person person) signIn(link string) error {
	jar, err := cookiejar.New(nil)

	if err != nil {
		return err
	}

	client := &http.Client{Jar: jar, Timeout: 20 * time.Second}
	response, err := client.Get(link)

	if err != nil {
		return err
	}

	page, err := io.ReadAll(response.Body)
	response.Body.Close()

	if err != nil {
		return err
	}

	target := link

	if found := formAction.FindSubmatch(page); found != nil {
		target = html.UnescapeString(string(found[1]))
	}

	response, err = client.PostForm(target, url.Values{"username": {person.name}, "password": {testPassword}})

	if err != nil {
		return err
	}

	defer response.Body.Close()
	answer, err := io.ReadAll(response.Body)

	if err != nil {
		return err
	}

	if !strings.Contains(string(answer), "Signed in to Windgate") {
		return errors.New("the browser didn't come back to Windgate: " + response.Status)
	}

	return nil
}

func (person person) device(t *testing.T, address string, provider sso.Provider) (*vault.Vault, *Syncer) {
	t.Helper()

	store, err := vault.OpenAt(filepath.Join(t.TempDir(), vault.FileName))

	if err != nil {
		t.Fatal(err)
	}

	syncer := New(store, nil)
	person.signInTo(t, store, address, provider)
	return store, syncer
}

func (person person) signInTo(t *testing.T, store *vault.Vault, address string, provider sso.Provider) {
	t.Helper()

	account, err := sso.SignIn(t.Context(), address, provider, sso.Device{}, person.browser(t))

	if err != nil {
		t.Fatal(err)
	}

	if err := store.SignIn(account); err != nil {
		t.Fatal(err)
	}
}

func turnOn(t *testing.T, store *vault.Vault, syncer *Syncer) {
	t.Helper()

	raw, err := syncer.Remote(t.Context())
	joining := err == nil

	if err != nil && !errors.Is(err, cloudsync.ErrNoFile) {
		t.Fatal(err)
	}

	key, err := cloudsync.NewKey(syncKey)

	if joining {
		key, err = cloudsync.KeyFor(raw, syncKey)
	}

	if err != nil {
		t.Fatal(err)
	}

	state := store.Sync()
	state.KDF, state.Secret = key.KDF, key.Secret

	if err := store.SetSync(state); err != nil {
		t.Fatal(err)
	}
}

func syncNow(t *testing.T, syncer *Syncer) cloudsync.Result {
	t.Helper()

	result, err := syncer.Now(t.Context())

	if err != nil {
		t.Fatal(err)
	}

	return result
}

func addressOf(store *vault.Vault, id string) string {
	host, _ := store.Host(id)
	return host.Address
}

func setAddress(t *testing.T, store *vault.Vault, id, address string) {
	t.Helper()

	host, found := store.Host(id)

	if !found {
		t.Fatalf("host %s is missing", id)
	}

	host.Address = address

	if _, err := store.SaveHost(host); err != nil {
		t.Fatal(err)
	}
}

func TestDevicesSyncThroughTheServer(t *testing.T) {
	address, provider := testServer(t)
	ana := person{"ana"}
	desk, deskSync := ana.device(t, address, provider)
	turnOn(t, desk, deskSync)
	saved, err := desk.SaveHost(vault.Host{Label: "web", Address: "web.old", Port: 22, Password: "hunter2"})

	if err != nil {
		t.Fatal(err)
	}

	syncNow(t, deskSync)
	raw, err := deskSync.Remote(t.Context())

	if err != nil {
		t.Fatal(err)
	}

	for _, secret := range []string{"hunter2", "web.old", "web", desk.Sync().Account.Refresh} {
		if strings.Contains(string(raw), `"`+secret+`"`) {
			t.Errorf("got %q readable on the server, want it sealed", secret)
		}
	}

	laptop, laptopSync := ana.device(t, address, provider)
	turnOn(t, laptop, laptopSync)
	syncNow(t, laptopSync)

	if host, _ := laptop.Host(saved.ID); host.Address != "web.old" || host.Password != "hunter2" {
		t.Fatalf("got %+v on the second device, want the host of the first", host)
	}

	setAddress(t, desk, saved.ID, "web.desk")
	setAddress(t, laptop, saved.ID, "web.laptop")
	syncNow(t, deskSync)
	result := syncNow(t, laptopSync)

	if len(result.Conflicts) != 1 {
		t.Fatalf("got %d conflicts, want 1", len(result.Conflicts))
	}

	if _, err := laptopSync.Resolve(t.Context(), cloudsync.Choices{result.Conflicts[0].Key(): false}); err != nil {
		t.Fatal(err)
	}

	syncNow(t, deskSync)

	if got := addressOf(desk, saved.ID); got != "web.laptop" {
		t.Fatalf("got %q after the conflict, want the version chosen on the laptop", got)
	}

	ended := *laptop.Sync().Account

	if err := laptopSync.SignOut(t.Context()); err != nil {
		t.Fatal(err)
	}

	if laptop.Sync().SignedIn() || addressOf(laptop, saved.ID) != "web.laptop" {
		t.Fatal("want the laptop signed out with its hosts still there")
	}

	if _, err := sso.Refresh(t.Context(), ended); !errors.Is(sessionError(err), cloudsync.ErrSignedOut) {
		t.Fatalf("got %v from a closed session, want it refused", err)
	}

	syncNow(t, deskSync)
}

func TestPeopleAreKeptApart(t *testing.T) {
	address, provider := testServer(t)
	bruno, brunoSync := person{"bruno"}.device(t, address, provider)
	turnOn(t, bruno, brunoSync)

	if _, err := bruno.SaveHost(vault.Host{Address: "bruno.example", Port: 22}); err != nil {
		t.Fatal(err)
	}

	syncNow(t, brunoSync)
	kept, err := brunoSync.Remote(t.Context())

	if err != nil {
		t.Fatal(err)
	}

	_, anaSync := person{"ana"}.device(t, address, provider)
	seen, err := anaSync.Remote(t.Context())

	if err != nil && !errors.Is(err, cloudsync.ErrNoFile) {
		t.Fatal(err)
	}

	if string(seen) == string(kept) {
		t.Fatal("got the vault of another person")
	}

	if _, err := cloudsync.KeyFor(kept, "not the key at all"); err == nil {
		t.Fatal("got the vault open with a wrong key")
	}
}

func TestExpiredTokensRenewAlone(t *testing.T) {
	address, provider := testServer(t)
	store, syncer := person{"ana"}.device(t, address, provider)

	if _, err := syncer.token(t.Context(), false); err != nil {
		t.Fatal(err)
	}

	first := syncer.bearer.token

	if os.Getenv(envLiveServer) != "" {
		time.Sleep(time.Until(first.Expires) + 2*time.Second)
		old := sso.NewStore(address, func(context.Context, bool) (string, error) { return first.ID, nil })

		if _, err := old.Load(t.Context()); !errors.Is(err, cloudsync.ErrSignedOut) {
			t.Fatalf("got %v with an expired token, want it refused", err)
		}
	}

	if os.Getenv(envLiveServer) == "" {
		syncer.bearer.token.Expires = time.Now()
	}

	if _, err := syncer.Remote(t.Context()); err != nil && !errors.Is(err, cloudsync.ErrNoFile) {
		t.Fatal(err)
	}

	if syncer.bearer.token.ID == first.ID || store.Sync().Account.Refresh != syncer.bearer.token.Refresh {
		t.Fatal("want a new token, with its refresh token saved in the vault")
	}
}

func TestRejectedTokenIsRenewedOnce(t *testing.T) {
	address, provider := testServer(t)
	_, syncer := person{"ana"}.device(t, address, provider)

	if _, err := syncer.token(t.Context(), false); err != nil {
		t.Fatal(err)
	}

	syncer.bearer.token.ID += "x"

	if _, err := syncer.Remote(t.Context()); err != nil && !errors.Is(err, cloudsync.ErrNoFile) {
		t.Fatalf("got %v, want the broken token replaced", err)
	}
}

func TestSigningInAgainKeepsTheKey(t *testing.T) {
	address, provider := testServer(t)
	ana := person{"ana"}
	store, syncer := ana.device(t, address, provider)
	turnOn(t, store, syncer)
	syncNow(t, syncer)

	if err := sso.Revoke(context.Background(), *store.Sync().Account); err != nil {
		t.Fatal(err)
	}

	syncer.bearer = bearer{}

	if _, err := syncer.Now(t.Context()); !errors.Is(err, cloudsync.ErrSignedOut) {
		t.Fatalf("got %v, want the session ended", err)
	}

	ana.signInTo(t, store, address, provider)

	if !store.Sync().Ready() {
		t.Fatal("want the key kept after signing in again")
	}

	syncNow(t, syncer)
}

func TestAccountsSayWhoseServerTheyUse(t *testing.T) {
	if os.Getenv(envLiveServer) != "" {
		t.Skip("the live server has its own name")
	}

	address, provider := testServer(t)
	store, _ := person{"ana"}.device(t, address, provider)

	if got := StoreName(*store.Sync().Account); got != "Company · Acme" {
		t.Fatalf("got %q, want the company", got)
	}
}

func TestTheServerKnowsTheDevice(t *testing.T) {
	address, pool := localServer(t)
	providers, err := sso.Providers(t.Context(), address)

	if err != nil {
		t.Fatal(err)
	}

	store, err := vault.OpenAt(filepath.Join(t.TempDir(), vault.FileName))

	if err != nil {
		t.Fatal(err)
	}

	syncer := New(store, nil)
	syncer.Device = "Ana's laptop"

	if err := syncer.SignInServer(t.Context(), address, providers[0], person{"ana"}.browser(t)); err != nil {
		t.Fatal(err)
	}

	var got sso.Device

	if err := pool.QueryRowContext(t.Context(), "SELECT device, system, version FROM sessions").Scan(&got.Name, &got.System, &got.Version); err != nil {
		t.Fatal(err)
	}

	if want := (sso.Device{Name: "Ana's laptop", System: systemName, Version: version.Version}); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}
