package keychain

import (
	"github.com/windgatesh/windgate/internal/core/vault"
	"github.com/windgatesh/windgate/internal/desktop/base"
	"github.com/windgatesh/windgate/internal/desktop/dialogs"
)

func save(app base.Host, key vault.Key) bool {
	_, err := app.Vault().SaveKey(key)

	if err != nil {
		app.Toasts().Error("Couldn't save", err.Error())
	}

	return err == nil
}

func removeCertificate(app base.Host, key vault.Key) {
	key.Certificate = ""

	if save(app, key) {
		app.Toasts().Info("Certificate removed", key.Label)
	}
}

func confirmDelete(app base.Host, key vault.Key) {
	from := "the vault"

	if team := app.Vault().Snapshot().TeamName(key.Team); team != "" {
		from = team + ", for everyone"
	}

	app.Open(dialogs.NewConfirm(app.Kit(), "Delete this key?", "“"+key.Label+"” will be removed from "+from+". Hosts that use it will sign in with the agent instead.", "Delete", func() {
		if err := app.Vault().DeleteKey(key.ID); err != nil {
			app.Toasts().Error("Couldn't delete", err.Error())
		}
	}))
}
