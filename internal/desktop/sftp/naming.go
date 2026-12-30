package sftp

import (
	"path"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"

	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/core/sshx"
	"github.com/windgatesh/windgate/internal/desktop/base"
)

type naming struct {
	active bool
	conn   *sftpConn
	cwd    string
	entry  string
	row    kit.Row
	field  kit.InlineEdit
}

func (naming *naming) creating() bool {
	return naming.active && naming.entry == ""
}

func (naming *naming) renames(name string) bool {
	return naming.active && naming.entry == name
}

func (panel *Panel) startFolder(app base.Host, conn *sftpConn, cwd string) {
	panel.closeFilter()
	panel.sel = selection{}
	panel.naming = naming{active: true, conn: conn, cwd: cwd}
	panel.naming.field.Start(app.Kit(), "")
	panel.list.Reveal(0)
}

func (panel *Panel) startRename(app base.Host, conn *sftpConn, cwd string, entry sshx.Entry) {
	panel.naming = naming{active: true, conn: conn, cwd: cwd, entry: entry.Name}
	panel.naming.field.Start(app.Kit(), entry.Name)

	if stem := strings.TrimSuffix(entry.Name, path.Ext(entry.Name)); stem != "" && !entry.Folder() {
		panel.naming.field.Editor().SetCaret(len([]rune(stem)), 0)
	}
}

func (panel *Panel) nameField(app base.Host, gtx Context) Dimensions {
	dims, result := panel.naming.field.Layout(gtx, app.Kit(), "Folder name")

	if result == kit.Editing {
		return dims
	}

	panel.naming.active = false

	if result == kit.EditCommit {
		panel.commitName(app)
	}

	if !panel.naming.active && !panel.naming.field.Blurred() {
		gtx.Execute(key.FocusCmd{Tag: panel})
	}

	return dims
}

func (panel *Panel) commitName(app base.Host) {
	conn, cwd, from := panel.naming.conn, panel.naming.cwd, panel.naming.entry
	text := panel.naming.field.Text()
	name := strings.TrimSpace(text)

	if name == "" || name == from {
		return
	}

	_, entries, _, _ := conn.snapshot()

	if problem := nameProblem(name, entries); problem != "" {
		app.Toasts().Error("Choose another name", problem)

		if !panel.naming.field.Blurred() {
			panel.naming.active = true
			panel.naming.field.Start(app.Kit(), text)
		}

		return
	}

	failure := "Couldn't create the folder"
	apply := func() error { return conn.sftp().Mkdir(path.Join(cwd, name)) }

	if from != "" {
		failure = "Couldn't rename"
		apply = func() error { return conn.sftp().Rename(path.Join(cwd, from), path.Join(cwd, name)) }
	}

	go func() {
		if err := apply(); err != nil {
			app.Toasts().Error(failure, err.Error())
			return
		}

		conn.mu.Lock()
		conn.fresh = name
		conn.mu.Unlock()
		panel.refresh(app, conn, cwd)
	}()
}

func nameProblem(name string, all []sshx.Entry) string {
	switch {
	case name == "." || name == ".." || strings.Contains(name, "/"):
		return "A name can't be “.” or “..”, or contain “/”."
	case indexOf(all, name) >= 0:
		return "“" + name + "” already exists in this folder."
	}

	return ""
}

func (panel *Panel) newFolderRow(app base.Host, gtx Context) Dimensions {
	ui := app.Kit()
	icon, tint := entryStyle(ui.Th, sshx.Entry{IsDir: true})
	return ui.Row(gtx, &panel.naming.row, kit.RowOpts{Selected: true, Focused: true}, func(gtx Context) Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx Context) Dimensions { return icon.Layout(gtx, 16, tint) }),
			layout.Rigid(kit.Gap(10)),
			layout.Flexed(1, func(gtx Context) Dimensions { return panel.nameField(app, gtx) }),
		)
	})
}

func (panel *Panel) selectFresh(conn *sftpConn, entries []sshx.Entry) {
	conn.mu.Lock()
	defer conn.mu.Unlock()

	if conn.fresh == "" || conn.loading {
		return
	}

	if index := indexOf(entries, conn.fresh); index >= 0 {
		panel.sel.only(conn.fresh)
		panel.list.Reveal(index)
	}

	conn.fresh = ""
}
