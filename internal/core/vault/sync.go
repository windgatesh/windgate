package vault

import (
	"errors"
	"slices"
	"time"

	"github.com/windgatesh/windgate/internal/core/secure"
)

type Account struct {
	Provider string `json:"provider"`
	Name     string `json:"name,omitempty"`
	Email    string `json:"email,omitempty"`
	Picture  []byte `json:"picture,omitempty"`
	Refresh  string `json:"refresh"`
	Server   string `json:"server,omitempty"`
	Issuer   string `json:"issuer,omitempty"`
	ClientID string `json:"clientId,omitempty"`
	Subject  string `json:"subject,omitempty"`
	Mode     string `json:"mode,omitempty"`
	Company  string `json:"company,omitempty"`
}

type SyncState struct {
	Account  *Account   `json:"account,omitempty"`
	KDF      secure.KDF `json:"kdf,omitzero"`
	Secret   []byte     `json:"secret,omitempty"`
	Base     *Data      `json:"base,omitempty"`
	LastSync time.Time  `json:"lastSync,omitzero"`
}

func (account Account) SamePerson(other Account) bool {
	return account.Provider == other.Provider && account.Server == other.Server && account.Issuer == other.Issuer &&
		account.Subject == other.Subject && (account.Subject != "" || account.Email == other.Email)
}

func (syncState SyncState) SignedIn() bool {
	return syncState.Account != nil && syncState.Account.Refresh != ""
}

func (syncState SyncState) Ready() bool {
	return syncState.SignedIn() && len(syncState.Secret) > 0
}

func (vault *Vault) Sync() SyncState {
	vault.mu.RLock()
	defer vault.mu.RUnlock()

	state := vault.data.Sync
	state.Secret = slices.Clone(state.Secret)

	if state.Account != nil {
		account := *state.Account
		state.Account = &account
	}

	return state
}

func (vault *Vault) SyncAccount() (Account, bool) {
	vault.mu.RLock()
	defer vault.mu.RUnlock()

	if vault.data.Sync.Account == nil {
		return Account{}, false
	}

	return *vault.data.Sync.Account, true
}

func (vault *Vault) SetSync(state SyncState) error {
	return vault.update(func(data *Data) {
		data.Sync = state
	})
}

func (vault *Vault) SignIn(account Account) error {
	return vault.update(func(data *Data) {
		if data.Sync.Account != nil && data.Sync.Account.SamePerson(account) {
			data.Sync.Account = &account
			return
		}

		data.Sync = SyncState{Account: &account}
	})
}

func (vault *Vault) RenewRefresh(used, next string) error {
	return vault.update(func(data *Data) {
		if data.Sync.Account == nil || data.Sync.Account.Refresh != used {
			return
		}

		account := *data.Sync.Account
		account.Refresh = next
		data.Sync.Account = &account
	})
}

var ErrChangedDuringSync = errors.New("vault: changed while syncing")

func (vault *Vault) ApplySynced(merged Data, state SyncState, revision uint64) error {
	vault.mu.RLock()
	changed := vault.rev != revision
	vault.mu.RUnlock()

	if changed {
		return ErrChangedDuringSync
	}

	return vault.update(func(data *Data) {
		data.Hosts = slices.Clone(merged.Hosts)
		data.Keys = slices.Clone(merged.Keys)
		data.Forwards = slices.Clone(merged.Forwards)
		data.Snippets = slices.Clone(merged.Snippets)
		data.Triggers = slices.Clone(merged.Triggers)
		data.KnownHosts = slices.Clone(merged.KnownHosts)
		data.Folders = slices.Clone(merged.Folders)
		data.Arranged = slices.Clone(merged.Arranged)
		data.Sync = state
	})
}
