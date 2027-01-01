package sftp

import (
	"fmt"
	"path"

	"gioui.org/io/event"
	"gioui.org/io/key"

	"github.com/windgatesh/windgate/internal/core/sshx"
	"github.com/windgatesh/windgate/internal/desktop/base"
	"github.com/windgatesh/windgate/internal/desktop/dialogs"
)

func (panel *Panel) keys(app base.Host, gtx Context, conn *sftpConn, cwd string, entries []sshx.Entry) {
	names := []key.Name{key.NameF2, key.NameDeleteForward, key.NameReturn, key.NameEnter, key.NameDeleteBackward, key.NameUpArrow, key.NameDownArrow, key.NameEscape, key.NameF5}
	filters := make([]event.Filter, len(names))

	for index, name := range names {
		filter := key.Filter{Focus: panel, Name: name}

		switch name {
		case key.NameReturn, key.NameEnter:
			filter.Optional = key.ModAlt
		case key.NameUpArrow, key.NameDownArrow:
			filter.Optional = key.ModShift
		}

		filters[index] = filter
	}

	filters = append(filters,
		key.Filter{Focus: panel, Name: "A", Required: key.ModShortcut},
		key.Filter{Focus: panel, Name: "F", Required: key.ModShortcut},
		key.Filter{Focus: panel, Name: "L", Required: key.ModShortcut},
	)

	for {
		ev, ok := gtx.Event(filters...)

		if !ok {
			break
		}

		keyEvent, ok := ev.(key.Event)

		if !ok || keyEvent.State != key.Press {
			continue
		}

		sel := -1

		for index, en := range entries {
			if en.Name == panel.sel.lead {
				sel = index
			}
		}

		switch keyEvent.Name {
		case key.NameUpArrow, key.NameDownArrow:
			if len(entries) == 0 {
				continue
			}

			step := 1

			if keyEvent.Name == key.NameUpArrow {
				step = -1
			}

			next := min(max(sel+step, 0), len(entries)-1)

			if sel < 0 {
				next = 0
			}

			name := entries[next].Name

			if keyEvent.Modifiers.Contain(key.ModShift) {
				panel.sel.extend(entries, name)
			} else {
				panel.sel.only(name)
			}

			panel.list.Reveal(next)
		case "A":
			panel.sel.all(entries)
		case "L":
			panel.editPath(gtx, cwd)
		case "F":
			panel.openFilter(gtx)
		case key.NameEscape:
			panel.sel = selection{}
			panel.closeFilter()
		case key.NameF5:
			panel.load(app, conn, cwd)
		case key.NameDeleteBackward:
			panel.load(app, conn, path.Dir(cwd))
		case key.NameDeleteForward:
			panel.remove(app, conn, cwd, panel.sel.of(entries))
		}

		if sel < 0 {
			continue
		}

		en := entries[sel]

		switch keyEvent.Name {
		case key.NameF2:
			panel.startRename(app, conn, cwd, en)
		case key.NameReturn, key.NameEnter:
			if keyEvent.Modifiers.Contain(key.ModAlt) {
				panel.properties(app, conn, cwd, en)
				continue
			}

			if en.Folder() {
				panel.load(app, conn, path.Join(cwd, en.Name))
			} else {
				go panel.downloadFile(app, conn, path.Join(cwd, en.Name))
			}
		}
	}
}

func (panel *Panel) remove(app base.Host, conn *sftpConn, cwd string, picked []sshx.Entry) {
	if len(picked) == 0 {
		return
	}

	what := "“" + picked[0].Name + "”"

	if len(picked) > 1 {
		what = fmt.Sprintf("These %d items", len(picked))
	}

	app.Open(dialogs.NewConfirm(app.Kit(), "Delete from the server?", what+" will be permanently deleted. This can't be undone.", "Delete", func() {
		go func() {
			for _, entry := range picked {
				if err := conn.sftp().RemoveAll(path.Join(cwd, entry.Name)); err != nil {
					app.Toasts().Error("Couldn't delete "+entry.Name, err.Error())
				}
			}

			panel.refresh(app, conn, cwd)
		}()
	}))
}
