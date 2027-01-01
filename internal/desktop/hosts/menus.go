package hosts

import (
	"image"
	"io"
	"strconv"
	"strings"

	"gioui.org/io/clipboard"

	"github.com/windgatesh/windgate/internal/common/icons"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/core/vault"
	"github.com/windgatesh/windgate/internal/desktop/base"
	"github.com/windgatesh/windgate/internal/desktop/dialogs"
)

func (panel *Panel) handleMenus(app base.Host, gtx Context) {
	if index, ok := panel.menu.Chosen(); ok {
		panel.hostAction(app, gtx, index)
	}

	if index, ok := panel.moveMenu.Chosen(); ok && index < len(panel.moveDest) {
		moveTo(app, panel.menuHost.ID, panel.moveDest[index])
	}

	if index, ok := panel.folderMenu.Chosen(); ok {
		panel.folderAction(app, index)
	}
}

func (panel *Panel) hostAction(app base.Host, gtx Context, index int) {
	host := panel.menuHost

	switch index {
	case hostMenuConnect:
		app.Connect(host)
	case hostMenuSplit:
		app.ConnectSplit(host)
	case hostMenuSFTP:
		app.OpenSFTP(host)
	case hostMenuEdit:
		Edit(app, host)
	case hostMenuDuplicate:
		host.ID = ""
		host.Label = host.Title() + " (copy)"

		if _, err := app.Vault().SaveHost(host); err != nil {
			refused(app, "Couldn't duplicate", err)
		}
	case hostMenuMove:
		panel.openMoveMenu(gtx, host)
	case hostMenuCopy:
		cmd := "ssh " + host.Target()

		if host.Port != 22 && host.Port != 0 {
			cmd = "ssh -p " + strconv.Itoa(host.Port) + " " + strings.TrimSuffix(host.Target(), ":"+strconv.Itoa(host.Port))
		}

		gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(cmd))})
		app.Toasts().Info("Copied", cmd)
	case hostMenuDelete:
		message := "“" + host.Title() + "” and its port forwarding rules will be removed."

		if team := app.Vault().Snapshot().TeamName(host.Team); team != "" {
			message = "“" + host.Title() + "” will be removed for everyone in " + team + "."
		}

		app.Open(dialogs.NewConfirm(app.Kit(), "Delete this host?", message, "Delete", func() {
			if err := app.Vault().DeleteHost(host.ID); err != nil {
				refused(app, "Couldn't delete", err)
			}
		}))
	}
}

func (panel *Panel) openMoveMenu(gtx Context, host vault.Host) {
	current := vault.CleanFolder(host.Group)
	data := panel.app.Vault().Snapshot()
	panel.moveDest = append(panel.moveDest[:0], "")
	items := []kit.MenuItem{{Label: "No folder", Icon: icons.HomeOutline, Disabled: current == ""}}

	for _, folder := range panel.folders {
		panel.moveDest = append(panel.moveDest, folder)
		items = append(items, kit.MenuItem{Label: vault.FolderName(folder), Icon: panel.folderGlyph(folder), Disabled: folder == current || !data.CanAddTo(folder), Depth: strings.Count(folder, vault.FolderSep)})
	}

	panel.moveMenu.Width = 240
	panel.moveMenu.Open(items, image.Pt(gtx.Dp(24), gtx.Dp(30)))
}

func (panel *Panel) folderAction(app base.Host, index int) {
	path := panel.menuFolder

	switch index {
	case folderMenuNewHost:
		host := Defaults()
		host.Group = path
		app.OpenDocked(base.Right, NewEditor(app, host))
	case folderMenuNewFolder:
		panel.newFolder(app, path)
	case folderMenuRename:
		panel.renameFolder(app, path)
	case folderMenuDelete:
		dest := "the root"

		if parent := vault.FolderParent(path); parent != "" {
			dest = "“" + vault.FolderName(parent) + "”"
		}

		msg := "“" + vault.FolderName(path) + "” and its subfolders will be removed. Their hosts move to " + dest + "."
		app.Open(dialogs.NewConfirm(app.Kit(), "Delete this folder?", msg, "Delete", func() {
			app.Vault().DeleteFolder(path)
		}))
	}
}
