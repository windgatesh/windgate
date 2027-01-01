package bridge

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"time"

	"github.com/windgatesh/windgate/internal/core/accountsync"
	"github.com/windgatesh/windgate/internal/core/cloudsync"
	"github.com/windgatesh/windgate/internal/core/signin"
	"github.com/windgatesh/windgate/internal/core/sso"
	"github.com/windgatesh/windgate/internal/core/vault"
)

const (
	syncOff        = "off"
	syncNeedsKey   = "needsKey"
	syncOn         = "on"
	deviceName     = "iPhone"
	hiddenSecret   = "••••••••"
	signInTimeout  = 5 * time.Minute
	networkTimeout = time.Minute
)

var errNoSignIn = errors.New("sign-in isn't open anymore. Try again")

type SyncView struct {
	Status    string         `json:"status"`
	Name      string         `json:"name"`
	Server    string         `json:"server"`
	Address   string         `json:"address"`
	Running   bool           `json:"running"`
	Ended     bool           `json:"ended"`
	Problem   string         `json:"problem,omitempty"`
	LastSync  time.Time      `json:"lastSync,omitzero"`
	Conflicts []ConflictView `json:"conflicts"`
}

type ConflictView struct {
	Key           string       `json:"key"`
	Title         string       `json:"title"`
	Device        string       `json:"device"`
	LocalDeleted  bool         `json:"localDeleted"`
	RemoteDeleted bool         `json:"remoteDeleted"`
	Fields        []ChangeView `json:"fields"`
}

type ChangeView struct {
	Name   string `json:"name"`
	Local  string `json:"local"`
	Remote string `json:"remote"`
}

type attempt struct {
	cancel context.CancelFunc
	done   chan error
}

func (bridge *Bridge) startSync(store *vault.Vault) {
	syncer := accountsync.New(store, bridge.synced)
	syncer.Device = deviceName

	bridge.mu.Lock()
	bridge.syncer = syncer
	bridge.mu.Unlock()

	syncer.Start(context.Background())
}

func (bridge *Bridge) cloud() (*accountsync.Syncer, error) {
	bridge.mu.Lock()
	defer bridge.mu.Unlock()

	if bridge.syncer == nil {
		return nil, errNoVault
	}

	return bridge.syncer, nil
}

func (bridge *Bridge) synced() {
	if store, err := bridge.store(); err == nil && !store.Locked() {
		bridge.refreshHosts()
		return
	}

	bridge.changed()
}

func syncView(state vault.SyncState, status accountsync.Status) SyncView {
	view := SyncView{Status: syncOff, Conflicts: []ConflictView{}}

	if !state.SignedIn() {
		return view
	}

	view.Status, view.Name = syncNeedsKey, state.Account.Name
	view.Server, view.Address = accountsync.StoreName(*state.Account), state.Account.Server

	if !state.Ready() {
		return view
	}

	view.Status, view.LastSync, view.Running = syncOn, state.LastSync, status.Running
	view.Problem, view.Ended = accountsync.Explain(status.Err), errors.Is(status.Err, cloudsync.ErrSignedOut)

	for _, conflict := range status.Conflicts {
		view.Conflicts = append(view.Conflicts, conflictView(conflict))
	}

	return view
}

func conflictView(conflict cloudsync.Conflict) ConflictView {
	view := ConflictView{
		Key:           conflict.Key(),
		Title:         conflict.Title,
		Device:        conflict.Device,
		LocalDeleted:  conflict.LocalDeleted(),
		RemoteDeleted: conflict.RemoteDeleted(),
		Fields:        []ChangeView{},
	}

	for _, field := range conflict.Fields() {
		view.Fields = append(view.Fields, ChangeView{Name: field.Name, Local: shown(field, field.Local), Remote: shown(field, field.Remote)})
	}

	return view
}

func shown(field cloudsync.FieldChange, value string) string {
	if field.Secret && value != "" {
		return hiddenSecret
	}

	return value
}

func (bridge *Bridge) findServer(input json.RawMessage) (any, error) {
	params, err := decode[struct {
		Address string `json:"address"`
	}](input)

	if err != nil {
		return nil, err
	}

	server, err := sso.CleanAddress(params.Address)

	if err != nil {
		return nil, explained(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), networkTimeout)
	defer cancel()
	providers, err := sso.Providers(ctx, server)

	if err != nil {
		return nil, explained(err)
	}

	place := sso.Place(server, providers[0].Mode, providers[0].Company)
	return map[string]any{"server": server, "place": place, "providers": providers}, nil
}

func (bridge *Bridge) beginSignIn(input json.RawMessage) (any, error) {
	params, err := decode[struct {
		Server   string       `json:"server"`
		Provider sso.Provider `json:"provider"`
	}](input)

	if err != nil {
		return nil, err
	}

	return bridge.openSignIn(func(ctx context.Context, syncer *accountsync.Syncer, browser signin.Browser) error {
		return syncer.SignInServer(ctx, params.Server, params.Provider, browser)
	})
}

func (bridge *Bridge) beginSignInAgain(json.RawMessage) (any, error) {
	return bridge.openSignIn(func(ctx context.Context, syncer *accountsync.Syncer, browser signin.Browser) error {
		return syncer.SignInAgain(ctx, browser)
	})
}

func (bridge *Bridge) openSignIn(enter func(ctx context.Context, syncer *accountsync.Syncer, browser signin.Browser) error) (any, error) {
	syncer, err := bridge.cloud()

	if err != nil {
		return nil, err
	}

	bridge.cancelSignIn(nil)
	ctx, cancel := context.WithTimeout(context.Background(), signInTimeout)
	current := &attempt{cancel: cancel, done: make(chan error, 1)}

	bridge.mu.Lock()
	bridge.entering = current
	bridge.mu.Unlock()

	links := make(chan string, 1)
	browser := signin.Browser{Open: func(link string) { links <- link }, Listen: bridge.redirects.Listen}

	go func() {
		defer cancel()
		current.done <- enter(ctx, syncer, browser)
	}()

	select {
	case link := <-links:
		return map[string]string{"link": link}, nil
	case err := <-current.done:
		return nil, explained(err)
	}
}

func (bridge *Bridge) finishSignIn(input json.RawMessage) (any, error) {
	params, err := decode[struct {
		Link string `json:"link"`
	}](input)

	if err != nil {
		return nil, err
	}

	link, err := url.Parse(params.Link)

	if err != nil {
		return nil, errNoSignIn
	}

	bridge.mu.Lock()
	current := bridge.entering
	bridge.mu.Unlock()

	if current == nil || !bridge.redirects.Deliver(link) {
		return nil, errNoSignIn
	}

	err = <-current.done
	bridge.changed()
	return nil, explained(err)
}

func (bridge *Bridge) cancelSignIn(json.RawMessage) (any, error) {
	bridge.mu.Lock()
	current := bridge.entering
	bridge.entering = nil
	bridge.mu.Unlock()

	if current != nil {
		current.cancel()
	}

	return nil, nil
}

func (bridge *Bridge) checkSync(json.RawMessage) (any, error) {
	remote, err := bridge.remoteVault()

	if err != nil {
		return nil, err
	}

	return map[string]bool{"found": remote != nil}, nil
}

func (bridge *Bridge) remoteVault() ([]byte, error) {
	syncer, err := bridge.cloud()

	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), networkTimeout)
	defer cancel()
	remote, err := syncer.Remote(ctx)

	if errors.Is(err, cloudsync.ErrNoFile) {
		return nil, nil
	}

	return remote, explained(err)
}

func (bridge *Bridge) turnOnSync(input json.RawMessage) (any, error) {
	params, err := decode[struct {
		Key    string `json:"key"`
		Repeat string `json:"repeat"`
	}](input)

	if err != nil {
		return nil, err
	}

	remote, err := bridge.remoteVault()

	if err != nil {
		return nil, err
	}

	if remote == nil && params.Key != params.Repeat {
		return nil, explained(accountsync.ErrKeys)
	}

	return bridge.withCloud(func(ctx context.Context, syncer *accountsync.Syncer) error {
		_, err := syncer.TurnOn(ctx, remote, params.Key)
		return err
	})
}

func (bridge *Bridge) syncNow(json.RawMessage) (any, error) {
	return bridge.withCloud(func(ctx context.Context, syncer *accountsync.Syncer) error {
		_, err := syncer.Now(ctx)
		return err
	})
}

func (bridge *Bridge) resolveSync(input json.RawMessage) (any, error) {
	params, err := decode[struct {
		Choices cloudsync.Choices `json:"choices"`
	}](input)

	if err != nil {
		return nil, err
	}

	return bridge.withCloud(func(ctx context.Context, syncer *accountsync.Syncer) error {
		_, err := syncer.Resolve(ctx, params.Choices)
		return err
	})
}

func (bridge *Bridge) signOut(json.RawMessage) (any, error) {
	return bridge.withCloud(func(ctx context.Context, syncer *accountsync.Syncer) error {
		syncer.SignOut(ctx)
		return nil
	})
}

func (bridge *Bridge) withCloud(run func(ctx context.Context, syncer *accountsync.Syncer) error) (any, error) {
	syncer, err := bridge.cloud()

	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), networkTimeout)
	defer cancel()
	err = run(ctx, syncer)
	bridge.changed()
	return nil, explained(err)
}

func explained(err error) error {
	if text := accountsync.Explain(err); text != "" {
		return errors.New(text)
	}

	return nil
}
