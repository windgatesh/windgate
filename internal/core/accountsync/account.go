package accountsync

import (
	"context"
	"errors"
	"fmt"
	"net"

	"github.com/windgatesh/windgate/internal/core/cloudsync"
	"github.com/windgatesh/windgate/internal/core/google"
	"github.com/windgatesh/windgate/internal/core/secure"
	"github.com/windgatesh/windgate/internal/core/signin"
	"github.com/windgatesh/windgate/internal/core/sso"
	"github.com/windgatesh/windgate/internal/core/vault"
	"github.com/windgatesh/windgate/internal/core/version"
)

const (
	MinKey      = vault.MinPassword
	googleStore = "Personal · Google Drive"
)

var (
	ErrShortKey = fmt.Errorf("accountsync: the encryption key needs at least %d characters", MinKey)
	ErrKeys     = errors.New("accountsync: the encryption keys don't match")
)

var explained = []struct {
	err  error
	text string
}{
	{secure.ErrDecrypt, "That encryption key doesn't match the one used on your other devices."},
	{signin.ErrDenied, "Sign-in was cancelled."},
	{cloudsync.ErrNewerVersion, "Another device synced with a newer Windgate. Update this one to keep syncing."},
	{cloudsync.ErrSignedOut, "Your session ended. Sign in again to keep syncing."},
	{cloudsync.ErrStale, "Another device is syncing at the same time. Try again in a moment."},
	{ErrShortKey, fmt.Sprintf("The encryption key needs at least %d characters.", MinKey)},
	{ErrKeys, "The encryption keys don't match."},
	{sso.ErrAddress, "Write an address such as sync.example.com."},
	{sso.ErrInsecure, "The address must use https."},
	{sso.ErrNotServer, "There is no Windgate sync server at that address."},
	{sso.ErrNoProvider, "That server has no way to sign in."},
	{sso.ErrNoRefresh, "The provider doesn't let Windgate stay signed in. Allow offline access for this client."},
	{sso.ErrTooLarge, "The vault is too large for your server."},
	{google.ErrNotConfigured, "Google sign-in isn't available in this build."},
	{context.DeadlineExceeded, "It took too long. Try again."},
}

func Explain(err error) string {
	if err == nil || errors.Is(err, context.Canceled) {
		return ""
	}

	for _, known := range explained {
		if errors.Is(err, known.err) {
			return known.text
		}
	}

	if _, offline := errors.AsType[net.Error](err); offline {
		return "The server can't be reached. Check the connection."
	}

	return err.Error()
}

func StoreName(account vault.Account) string {
	if account.Provider == sso.Kind {
		return sso.Place(account.Server, account.Mode, account.Company)
	}

	return googleStore
}

func (syncer *Syncer) SignInGoogle(ctx context.Context, browser signin.Browser) error {
	refresh, err := google.SignIn(ctx, browser)

	if err != nil {
		return err
	}

	account, err := google.FetchAccount(ctx, refresh)

	if err != nil {
		return err
	}

	return syncer.enter(account)
}

func (syncer *Syncer) SignInServer(ctx context.Context, server string, provider sso.Provider, browser signin.Browser) error {
	account, err := sso.SignIn(ctx, server, provider, syncer.device(), browser)

	if err != nil {
		return err
	}

	return syncer.enter(account)
}

func (syncer *Syncer) device() sso.Device {
	return sso.Device{Name: syncer.Device, System: systemName, Version: version.Version}
}

func (syncer *Syncer) SignInAgain(ctx context.Context, browser signin.Browser) error {
	state := syncer.vault.Sync()

	if state.Account == nil {
		return ErrNotReady
	}

	if state.Account.Provider != sso.Kind {
		return syncer.SignInGoogle(ctx, browser)
	}

	return syncer.SignInServer(ctx, state.Account.Server, sso.Provider{Issuer: state.Account.Issuer, ClientID: state.Account.ClientID, Mode: state.Account.Mode, Company: state.Account.Company}, browser)
}

func (syncer *Syncer) TurnOn(ctx context.Context, remote []byte, secret string) (cloudsync.Result, error) {
	if len([]rune(secret)) < MinKey {
		return cloudsync.Result{}, ErrShortKey
	}

	key, err := chooseKey(remote, secret)

	if err != nil {
		return cloudsync.Result{}, err
	}

	state := syncer.vault.Sync()
	state.KDF, state.Secret = key.KDF, key.Secret

	if err := syncer.vault.SetSync(state); err != nil {
		return cloudsync.Result{}, err
	}

	return syncer.Now(ctx)
}

func chooseKey(remote []byte, secret string) (cloudsync.Key, error) {
	if remote != nil {
		return cloudsync.KeyFor(remote, secret)
	}

	return cloudsync.NewKey(secret)
}

func (syncer *Syncer) enter(account vault.Account) error {
	syncer.auth.Lock()
	syncer.bearer = bearer{}
	syncer.auth.Unlock()

	if err := syncer.vault.SignIn(account); err != nil {
		return err
	}

	syncer.Reset()
	syncer.Kick()
	return nil
}
