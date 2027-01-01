package hosts

import (
	"errors"
	"unicode"
	"unicode/utf8"

	"github.com/windgatesh/windgate/internal/common/icons"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/core/sharing"
	"github.com/windgatesh/windgate/internal/core/vault"
	"github.com/windgatesh/windgate/internal/desktop/base"
	"github.com/windgatesh/windgate/internal/desktop/dialogs"
)

func Edit(app base.Host, host vault.Host) {
	if !app.Vault().Snapshot().CanEdit(host) {
		refused(app, "Couldn't edit", vault.ErrTeamReadOnly)
		return
	}

	app.OpenDocked(base.Right, NewEditor(app, host))
}

func (panel *Panel) folderGlyph(folder string) *icons.Icon {
	if _, isTeam := panel.teams[folder]; isTeam {
		return icons.LucideUsers
	}

	return icons.FolderOutline
}

func refused(app base.Host, title string, err error) {
	text := err.Error()
	first, size := utf8.DecodeRuneInString(text)
	app.Toasts().Error(title, string(unicode.ToUpper(first))+text[size:])
}

func asks(err error) bool {
	return errors.Is(err, vault.ErrSharing) || errors.Is(err, vault.ErrUnsharing)
}

func moveTo(app base.Host, id, folder string) bool {
	err := app.Vault().MoveHost(id, folder)

	if err != nil {
		settle(app, id, folder, err)
	}

	return err == nil
}

func settle(app base.Host, id, folder string, err error) {
	host, known := app.Vault().Host(id)

	if !known || !asks(err) {
		refused(app, "Couldn't move", err)
		return
	}

	host.Group = folder
	ask(app, host, err, func(vault.Host) {})
}

func ask(app base.Host, host vault.Host, reason error, done func(saved vault.Host)) {
	question, _ := sharing.Ask(app.Vault().Snapshot(), host, reason)

	confirm := dialogs.NewConfirm(app.Kit(), question.Title, question.Message, question.Action, func() {
		saved, err := app.Vault().ShareHost(host)

		if err != nil {
			refused(app, "Couldn't save", err)
			return
		}

		done(saved)
	})

	if !question.Danger {
		confirm.Kind = kit.Primary
	}

	app.Open(confirm)
}
