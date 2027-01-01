package accountsync

import (
	"context"
	"errors"
	"os"
	"sync"
	"time"

	"golang.org/x/oauth2"

	"github.com/windgatesh/windgate/internal/core/cloudsync"
	"github.com/windgatesh/windgate/internal/core/google"
	"github.com/windgatesh/windgate/internal/core/sso"
	"github.com/windgatesh/windgate/internal/core/teamsync"
	"github.com/windgatesh/windgate/internal/core/vault"
)

const (
	checkInterval  = 10 * time.Second
	changeDebounce = 5 * time.Second
	pullInterval   = 5 * time.Minute
	runTimeout     = 90 * time.Second
	unknownDevice  = "another device"
	tokenLeeway    = 30 * time.Second
	staleRetries   = 3
	invalidGrant   = "invalid_grant"
)

var ErrNotReady = errors.New("accountsync: sign in and set an encryption key first")

type Status struct {
	Running   bool
	Err       error
	Conflicts []cloudsync.Conflict
}

type Syncer struct {
	Device   string
	vault    *vault.Vault
	onChange func()
	connect  func(ctx context.Context) (cloudsync.Store, error)
	kick     chan struct{}
	run      sync.Mutex
	mu       sync.Mutex
	status   Status
	syncedAt uint64
	changed  time.Time
	seenRev  uint64
	pulled   time.Time
	locked   bool
	pictured bool

	auth   sync.Mutex
	bearer bearer
}

type bearer struct {
	account vault.Account
	token   sso.Token
}

func New(store *vault.Vault, onChange func()) *Syncer {
	syncer := &Syncer{Device: DeviceName(), vault: store, onChange: onChange, kick: make(chan struct{}, 1)}
	syncer.connect = syncer.openStore
	return syncer
}

func DeviceName() string {
	name, err := os.Hostname()

	if err != nil || name == "" {
		return unknownDevice
	}

	return name
}

func (syncer *Syncer) Status() Status {
	syncer.mu.Lock()
	defer syncer.mu.Unlock()

	return syncer.status
}

func (syncer *Syncer) Kick() {
	select {
	case syncer.kick <- struct{}{}:
	default:
	}
}

func (syncer *Syncer) Start(ctx context.Context) {
	go syncer.loop(ctx)
	syncer.Kick()
}

func (syncer *Syncer) loop(ctx context.Context) {
	ticker := time.NewTicker(checkInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-syncer.kick:
			syncer.runIfReady(ctx)
		case <-ticker.C:
			if syncer.due() {
				syncer.runIfReady(ctx)
			}
		}
	}
}

func (syncer *Syncer) due() bool {
	wasLocked := syncer.locked
	syncer.locked = syncer.vault.Locked()

	if wasLocked && !syncer.locked {
		return true
	}

	revision := syncer.vault.Revision()

	if revision != syncer.seenRev {
		syncer.seenRev, syncer.changed = revision, time.Now()
	}

	syncer.mu.Lock()
	defer syncer.mu.Unlock()

	pending := revision != syncer.syncedAt && time.Since(syncer.changed) >= changeDebounce
	return pending || time.Since(syncer.pulled) >= pullInterval
}

func (syncer *Syncer) runIfReady(ctx context.Context) {
	if syncer.vault.Locked() {
		return
	}

	syncer.refreshPicture(ctx)

	if !syncer.vault.Sync().Ready() {
		return
	}

	syncer.Now(ctx)
}

func (syncer *Syncer) Now(ctx context.Context) (cloudsync.Result, error) {
	return syncer.Resolve(ctx, nil)
}

func (syncer *Syncer) Resolve(ctx context.Context, choices cloudsync.Choices) (cloudsync.Result, error) {
	syncer.run.Lock()
	defer syncer.run.Unlock()

	syncer.setStatus(func(status *Status) { status.Running = true })
	ctx, cancel := context.WithTimeout(ctx, runTimeout)
	defer cancel()

	result, err := syncer.once(ctx, choices)

	for range staleRetries {
		if !errors.Is(err, cloudsync.ErrStale) {
			break
		}

		result, err = syncer.once(ctx, nil)
	}

	retry := errors.Is(err, vault.ErrChangedDuringSync)

	if retry {
		err = nil
	}

	revision := syncer.vault.Revision()

	syncer.setStatus(func(status *Status) {
		status.Running, status.Err = false, err
		syncer.pulled = time.Now()

		if err == nil && !retry {
			syncer.syncedAt = revision
		}

		if err == nil {
			status.Conflicts = result.Conflicts
		}
	})

	return result, err
}

func (syncer *Syncer) once(ctx context.Context, choices cloudsync.Choices) (cloudsync.Result, error) {
	if !syncer.vault.Sync().Ready() {
		return cloudsync.Result{}, ErrNotReady
	}

	store, err := syncer.connect(ctx)

	if err != nil {
		return cloudsync.Result{}, sessionError(err)
	}

	state := syncer.vault.Sync()

	if !state.Ready() {
		return cloudsync.Result{}, ErrNotReady
	}

	revision := syncer.vault.Revision()
	result, err := cloudsync.Run(ctx, store, cloudsync.KeyOf(state), syncer.Device, syncer.vault.Snapshot().Personal(), state, choices)

	if err != nil {
		return cloudsync.Result{}, sessionError(err)
	}

	if len(result.Conflicts) == 0 {
		merged := result.Merged
		state.Base, state.LastSync = &merged, time.Now()
	}

	if err := syncer.vault.ApplySynced(result.Merged, state, revision); err != nil {
		return result, err
	}

	conflicts, err := syncer.teams(ctx, store, choices)
	result.Conflicts = append(result.Conflicts, conflicts...)
	return result, err
}

func (syncer *Syncer) teams(ctx context.Context, store cloudsync.Store, choices cloudsync.Choices) ([]cloudsync.Conflict, error) {
	server, shares := store.(teamsync.Server)

	if !shares {
		return nil, nil
	}

	revision, state := syncer.vault.Revision(), syncer.vault.Sync()

	if !state.Ready() {
		return nil, ErrNotReady
	}

	local := syncer.vault.Snapshot()
	result, failed := teamsync.Run(ctx, server, state, local, choices)

	if errors.Is(failed, teamsync.ErrNoTeams) && result.Teams == nil {
		return nil, nil
	}

	if failed != nil && result.Teams == nil {
		return nil, sessionError(failed)
	}

	if len(result.Teams) == 0 && len(local.Teams) == 0 {
		return nil, nil
	}

	if err := syncer.vault.ApplyTeams(result.Teams, revision); err != nil {
		return result.Conflicts, err
	}

	return result.Conflicts, sessionError(failed)
}

func (syncer *Syncer) Reset() {
	syncer.setStatus(func(status *Status) { *status = Status{} })
}

func (syncer *Syncer) setStatus(change func(*Status)) {
	syncer.mu.Lock()
	change(&syncer.status)
	syncer.mu.Unlock()

	if syncer.onChange != nil {
		syncer.onChange()
	}
}

func (syncer *Syncer) Remote(ctx context.Context) ([]byte, error) {
	store, err := syncer.connect(ctx)

	if err != nil {
		return nil, sessionError(err)
	}

	raw, err := store.Load(ctx)
	return raw, sessionError(err)
}

func (syncer *Syncer) SignOut(ctx context.Context) error {
	state := syncer.vault.Sync()

	if err := syncer.vault.SignOut(); err != nil {
		return err
	}

	syncer.Reset()

	if state.Account == nil || state.Account.Provider != sso.Kind {
		return nil
	}

	syncer.auth.Lock()
	defer syncer.auth.Unlock()

	return sso.Revoke(ctx, *state.Account)
}

func (syncer *Syncer) openStore(ctx context.Context) (cloudsync.Store, error) {
	state := syncer.vault.Sync()

	if !state.SignedIn() {
		return nil, ErrNotReady
	}

	if state.Account.Provider != sso.Kind {
		return google.NewDrive(ctx, state.Account.Refresh), nil
	}

	if _, err := syncer.token(ctx, false); err != nil {
		return nil, err
	}

	return sso.NewStore(state.Account.Server, syncer.token), nil
}

func (syncer *Syncer) token(ctx context.Context, renew bool) (string, error) {
	syncer.auth.Lock()
	defer syncer.auth.Unlock()

	if syncer.vault.Locked() {
		return "", vault.ErrLocked
	}

	state := syncer.vault.Sync()

	if !state.SignedIn() {
		return "", ErrNotReady
	}

	account := *state.Account
	fresh := time.Until(syncer.bearer.token.Expires) > tokenLeeway && syncer.bearer.account.SamePerson(account)

	if fresh && !renew {
		return syncer.bearer.token.ID, nil
	}

	token, err := sso.Refresh(ctx, account)

	if err != nil {
		return "", err
	}

	if token.Refresh != account.Refresh {
		if err := syncer.vault.RenewRefresh(account.Refresh, token.Refresh); err != nil {
			return "", err
		}
	}

	syncer.bearer = bearer{account: account, token: token}
	return token.ID, nil
}

func sessionError(err error) error {
	if answer, ok := errors.AsType[*oauth2.RetrieveError](err); ok && answer.ErrorCode == invalidGrant {
		return cloudsync.ErrSignedOut
	}

	return err
}

func (syncer *Syncer) refreshPicture(ctx context.Context) {
	state := syncer.vault.Sync()

	if syncer.pictured || !state.SignedIn() || state.Account.Provider != google.Provider || len(state.Account.Picture) > 0 {
		return
	}

	syncer.pictured = true
	ctx, cancel := context.WithTimeout(ctx, runTimeout)
	defer cancel()
	account, err := google.FetchAccount(ctx, state.Account.Refresh)

	if err != nil || len(account.Picture) == 0 {
		return
	}

	current := syncer.vault.Sync()

	if !current.SignedIn() || current.Account.Refresh != account.Refresh {
		return
	}

	current.Account = &account

	if err := syncer.vault.SetSync(current); err == nil && syncer.onChange != nil {
		syncer.onChange()
	}
}
