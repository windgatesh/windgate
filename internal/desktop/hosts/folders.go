package hosts

import (
	"slices"
	"strings"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/windgatesh/windgate/internal/common/icons"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/core/vault"
	"github.com/windgatesh/windgate/internal/desktop/base"
)

type folderEdit struct {
	active bool
	parent string
	path   string
	row    kit.Row
	field  kit.InlineEdit
}

func (panel *Panel) newFolder(app base.Host, parent string) {
	panel.startEdit(app, parent, "", "")

	if panel.collapsed[parent] {
		panel.toggleFolder(parent)
	}

	panel.gen++
}

func (panel *Panel) renameFolder(app base.Host, path string) {
	panel.startEdit(app, vault.FolderParent(path), path, vault.FolderName(path))
}

func (panel *Panel) startEdit(app base.Host, parent, path, name string) {
	app.CloseDocked(base.Left)
	app.ShowTool(panel)

	panel.edit = folderEdit{active: true, parent: parent, path: path}
	panel.edit.field.Start(app.Kit(), name)
	panel.revealed, panel.reveal = path, true
}

func (panel *Panel) showFolder(list *kit.ScrollList, items []hostItem, above int) {
	if !panel.reveal {
		return
	}

	index := slices.IndexFunc(items, func(item hostItem) bool {
		if panel.revealed == "" {
			return item.newDir
		}

		return item.host == nil && item.folder == panel.revealed
	})

	if index < 0 {
		return
	}

	list.Reveal(index + above)
	panel.reveal = false
}

func (panel *Panel) commitEdit(app base.Host) {
	folderEdit := &panel.edit
	name := vault.CleanFolder(folderEdit.field.Text())
	folderEdit.active = false

	if name == "" {
		return
	}

	if folderEdit.path != "" && strings.Contains(name, vault.FolderSep) {
		app.Toasts().Error("Couldn't rename", "Folder names can't contain “"+vault.FolderSep+"”.")
		return
	}

	to := name

	if folderEdit.parent != "" {
		to = folderEdit.parent + vault.FolderSep + name
	}

	if to != folderEdit.path && slices.Contains(panel.folders, to) {
		if folderEdit.field.Blurred() {
			return
		}

		app.Toasts().Error("Folder already exists", "A folder named “"+vault.FolderName(to)+"” already exists here.")
		folderEdit.active = true
		folderEdit.field.Start(app.Kit(), folderEdit.field.Text())
		return
	}

	if folderEdit.path == "" {
		panel.renameRows(func(key string) string {
			if key == newFolderKey {
				return folderKey(to)
			}

			return key
		})
		app.Vault().CreateFolder(to)
		panel.revealed, panel.reveal = to, true
		return
	}

	if to != folderEdit.path {
		panel.renamed(folderEdit.path, to)
		app.Vault().RenameFolder(folderEdit.path, to)
	}
}

func (panel *Panel) editField(app base.Host, gtx Context) Dimensions {
	dims, res := panel.edit.field.Layout(gtx, app.Kit(), "Folder name")

	switch res {
	case kit.EditCommit:
		panel.commitEdit(app)
	case kit.EditCancel:
		panel.edit.active = false
	}

	return dims
}

func (panel *Panel) newFolderRow(app base.Host, gtx Context, depth int) Dimensions {
	th := app.Kit().Th
	row := kit.RowOpts{Selected: true, Focused: true, Indent: unit.Dp(depth*folderIndent + 22)}
	return app.Kit().Row(gtx, &panel.edit.row, row, func(gtx Context) Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx Context) Dimensions { return icons.FolderOutline.Layout(gtx, 18, th.Text) }),
			layout.Rigid(kit.Gap(10)),
			layout.Flexed(1, func(gtx Context) Dimensions { return panel.editField(app, gtx) }),
		)
	})
}
