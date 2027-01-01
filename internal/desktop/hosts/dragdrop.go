package hosts

import (
	"image"
	"io"
	"slices"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/io/transfer"
	"gioui.org/op/clip"

	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/core/vault"
	"github.com/windgatesh/windgate/internal/desktop/base"
)

func (panel *Panel) dropArea(app base.Host, gtx Context, tag *bool, row image.Rectangle, lit bool) {
	if lit {
		th := app.Kit().Th
		area := image.Rect(gtx.Dp(6), row.Min.Y+1, row.Max.X-gtx.Dp(6), row.Max.Y-1)
		kit.Border(gtx, area, gtx.Dp(th.RadiusSmall), 1, th.FieldLine)
	}

	defer pointer.PassOp{}.Push(gtx.Ops).Pop()
	defer clip.Rect(row).Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, tag)
}

func (panel *Panel) acceptDrop(app base.Host, gtx Context, tag *bool, folder string, group *groupRow) {
	for {
		ev, ok := gtx.Event(
			transfer.TargetFilter{Target: tag, Type: hostMime},
			transfer.TargetFilter{Target: tag, Type: folderMime},
			pointer.Filter{Target: tag, Kinds: pointer.Enter | pointer.Leave | pointer.Cancel},
		)

		if !ok {
			return
		}

		switch value := ev.(type) {
		case pointer.Event:
			panel.over[tag] = value.Kind == pointer.Enter && !panel.isHeld(group)

			if group != nil {
				group.enteredAt = value.Position
			}
		case transfer.CancelEvent:
			panel.over[tag] = false
		case transfer.DataEvent:
			panel.over[tag] = false
			rc := value.Open()
			data, _ := io.ReadAll(rc)
			rc.Close()

			if panel.moved {
				panel.moved = false
				dropped := panel.dropped(value.Type, string(data))

				if panel.drop(app, value.Type, string(data), folder) && group != nil && panel.collapsed[folder] {
					group.landing = landing{ghost: dropped, from: group.enteredAt}
					group.landing.left.Set(1)
				}
			}
		}
	}
}

func (panel *Panel) drop(app base.Host, mime, value, folder string) bool {
	switch mime {
	case hostMime:
		return moveTo(app, value, folder)
	case folderMime:
		if folder == value || vault.InFolder(folder, value) || vault.FolderParent(value) == folder {
			return false
		}

		to := vault.CleanFolder(folder + vault.FolderSep + vault.FolderName(value))

		if slices.Contains(panel.folders, to) {
			app.Toasts().Error("Folder already exists", "A folder named “"+vault.FolderName(to)+"” already exists there.")
			return false
		}

		if err := app.Vault().RenameFolder(value, to); err != nil {
			refused(app, "Couldn't move", err)
			return false
		}

		panel.renamed(value, to)
		return true
	}

	return false
}
