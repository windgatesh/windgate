package hosts

import (
	"image"
	"image/color"
	"io"
	"math"
	"strings"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/windgatesh/windgate/internal/common/icons"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/core/vault"
	"github.com/windgatesh/windgate/internal/desktop/base"
)

func (panel *Panel) item(app base.Host, gtx Context, it hostItem) Dimensions {
	if !panel.inHeldFolder(it) {
		return panel.spaced(gtx, it, func(gtx Context) Dimensions { return panel.foldingItem(app, gtx, it) })
	}

	return kit.Unfold(gtx, 1-panel.heldLift, func(gtx Context) Dimensions { return panel.foldingItem(app, gtx, it) })
}

func (panel *Panel) foldingItem(app base.Host, gtx Context, it hostItem) Dimensions {
	shown, folding := panel.foldShown[it.fold]

	if !folding || shown >= 1 {
		return panel.itemRow(app, gtx, it)
	}

	tall := float32(gtx.Dp(app.Kit().Th.RowHeight))
	height := int(min(tall*(shown*float32(panel.foldRows[it.fold])-float32(it.place)), tall))

	if height <= 0 {
		return Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 0)}
	}

	macro := op.Record(gtx.Ops)
	dims := panel.itemRow(app, gtx, it)
	call := macro.Stop()
	defer clip.Rect{Max: image.Pt(dims.Size.X, height)}.Push(gtx.Ops).Pop()
	defer paint.PushOpacity(gtx.Ops, float32(height)/tall).Pop()
	call.Add(gtx.Ops)
	return Dimensions{Size: image.Pt(dims.Size.X, height)}
}

func (item hostItem) key() string {
	switch {
	case item.newDir:
		return newFolderKey
	case item.host != nil:
		return item.host.ID
	}

	return folderKey(item.folder)
}

func chevron(gtx Context, openness float32, fg color.NRGBA) Dimensions {
	size := float32(gtx.Dp(16))
	center := f32.Pt(size/2, size/2)
	defer op.Affine(f32.Affine2D{}.Rotate(center, openness*math.Pi/2)).Push(gtx.Ops).Pop()
	return icons.ChevronRight.Layout(gtx, 16, fg)
}

func (panel *Panel) itemRow(app base.Host, gtx Context, it hostItem) Dimensions {
	if it.newDir {
		return panel.newFolderRow(app, gtx, it.depth)
	}

	if it.host == nil {
		return panel.groupHeader(app, gtx, it)
	}

	return panel.hostRow(app, gtx, it.host, it.depth)
}

func (panel *Panel) groupHeader(app base.Host, gtx Context, it hostItem) Dimensions {
	ui := app.Kit()
	th := app.Kit().Th

	group := panel.groups[it.folder]

	if group == nil {
		group = &groupRow{drag: widget.Draggable{Type: folderMime}}
		panel.groups[it.folder] = group
	}

	ev := group.row.Update(gtx)

	editing := panel.edit.active && panel.edit.path == it.folder
	team, isTeam := panel.teams[it.folder]

	if ev.Click && !editing {
		panel.toggleFolder(it.folder)
	}

	if ev.Context && !editing {
		panel.menuFolder = it.folder
		panel.folderMenu.Width = 230
		panel.folderMenu.Open([]kit.MenuItem{
			folderMenuNewHost:   {Label: "New host here", Icon: icons.PlusOutline, Disabled: !panel.shared.CanAddTo(it.folder)},
			folderMenuNewFolder: {Label: "New subfolder…", Icon: icons.NewFolderOutline, Disabled: !panel.shared.CanAddTo(it.folder)},
			folderMenuRename:    {Label: "Rename…", Icon: icons.Edit, Disabled: !panel.shared.CanEditFolder(it.folder)},
			folderMenuSep:       kit.Separator(),
			folderMenuDelete:    {Label: "Delete folder", Icon: icons.Delete, Danger: true, Disabled: !panel.shared.CanEditFolder(it.folder)},
		}, ev.At.Add(image.Pt(0, gtx.Dp(4))))
	}

	if mime, ok := group.drag.Update(gtx); ok {
		group.drag.Offer(gtx, mime, io.NopCloser(strings.NewReader(it.folder)))
	}

	panel.acceptDrop(app, gtx, &group.drop, it.folder, group)

	hv := ui.Hover(gtx, kit.Key(group, 9), group.row.Hovered())
	fg := kit.Lerp(th.TextMuted, th.Text, hv)
	indent := panel.indent(gtx, group, unit.Dp(it.depth*folderIndent))
	row := func(gtx Context) Dimensions {
		return ui.Row(gtx, &group.row, kit.RowOpts{Selected: editing || panel.receiving(&group.drop), Focused: true, Indent: indent}, func(gtx Context) Dimensions {
			openness := kit.B2F(!panel.collapsed[it.folder])

			if shown, folding := panel.foldShown[it.folder]; folding {
				openness = shown
			}

			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx Context) Dimensions { return chevron(gtx, openness, th.TextFaint) }),
				layout.Rigid(kit.Gap(6)),
				layout.Rigid(func(gtx Context) Dimensions {
					if isTeam {
						return icons.LucideUsers.Layout(gtx, 18, fg)
					}

					return folderIcon(gtx, it.full, openness, fg)
				}),
				layout.Rigid(kit.Gap(10)),
				layout.Flexed(1, func(gtx Context) Dimensions {
					if editing {
						return panel.editField(app, gtx)
					}

					return ui.Label(gtx, kit.TextStyle{Color: fg}, vault.FolderName(it.folder))
				}),
				layout.Rigid(func(gtx Context) Dimensions {
					if !isTeam || team.Ready() {
						return Dimensions{}
					}

					return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextFaint}, "Waiting")
				}),
			)
		})
	}

	if editing {
		return row(gtx)
	}

	dims := panel.draggable(gtx, &group.drag, row, ghost{key: it.key(), label: vault.FolderName(it.folder), icon: panel.folderGlyph(it.folder), tint: th.TextMuted, indent: indent + folderIconAt})
	panel.dropArea(app, gtx, &group.drop, image.Rectangle{Max: dims.Size}, panel.receiving(&group.drop))
	panel.land(gtx, group, image.Pt(gtx.Dp(rowInset+indent+folderIconAt), dims.Size.Y/2))

	if panel.menuFolder == it.folder {
		ui.Menu(gtx, &panel.folderMenu)
	}

	return dims
}

func (panel *Panel) hostRow(app base.Host, gtx Context, host *vault.Host, depth int) Dimensions {
	ui := app.Kit()
	th := app.Kit().Th

	line := panel.rows[host.ID]

	if line == nil {
		line = &kit.Row{}
		panel.rows[host.ID] = line
	}

	conn := panel.connect[host.ID]

	if conn == nil {
		conn = &widget.Clickable{}
		panel.connect[host.ID] = conn
	}

	drag := panel.drags[host.ID]

	if drag == nil {
		drag = &widget.Draggable{Type: hostMime}
		panel.drags[host.ID] = drag
	}

	if conn.Clicked(gtx) {
		app.Connect(*host)
	}

	ev := line.Update(gtx)

	if ev.Click {
		panel.selected = host.ID
	}

	if ev.DoubleClick {
		app.Connect(*host)
	}

	if ev.Context {
		panel.selected = host.ID
		panel.menuHost = *host
		panel.menu.Width = 250
		locked := !panel.shared.CanEdit(*host)
		panel.menu.Open([]kit.MenuItem{
			hostMenuConnect:   {Label: "Connect", Icon: icons.Play, Shortcut: "Double-click"},
			hostMenuSplit:     {Label: "Connect in split pane", Icon: icons.SplitRight},
			hostMenuSFTP:      {Label: "Open SFTP", Icon: icons.FolderOutline},
			hostMenuSep1:      kit.Separator(),
			hostMenuEdit:      {Label: "Edit…", Icon: icons.Edit, Disabled: locked},
			hostMenuDuplicate: {Label: "Duplicate", Icon: icons.Copy, Disabled: locked},
			hostMenuMove:      {Label: "Move to folder…", Icon: icons.FolderOutline, Disabled: locked},
			hostMenuCopy:      {Label: "Copy ssh command", Icon: icons.Terminal},
			hostMenuSep2:      kit.Separator(),
			hostMenuDelete:    {Label: "Delete", Icon: icons.Delete, Danger: true, Disabled: locked},
		}, ev.At.Add(image.Pt(0, gtx.Dp(4))))
	}

	if mime, ok := drag.Update(gtx); ok {
		drag.Offer(gtx, mime, io.NopCloser(strings.NewReader(host.ID)))
	}

	selected := panel.selected == host.ID
	ic, tint := base.HostIcon(app.Settings(), host.OS)
	indent := panel.indent(gtx, line, panel.hostIndent(depth))
	row := func(gtx Context) Dimensions {
		hv := ui.Hover(gtx, kit.Key(line, 9), line.Hovered())
		fg := kit.Lerp(kit.Lerp(th.TextMuted, th.Text, hv), th.Text, kit.B2F(selected))
		return ui.Row(gtx, line, kit.RowOpts{Selected: selected, Focused: true, Indent: indent}, func(gtx Context) Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx Context) Dimensions {
					return ic.Layout(gtx, 16, ui.IconTint(tint, kit.Lerp(th.TextMuted, fg, hv)))
				}),
				layout.Rigid(kit.Gap(10)),
				layout.Flexed(1, func(gtx Context) Dimensions { return ui.Label(gtx, kit.TextStyle{Color: fg}, host.Title()) }),
				layout.Rigid(func(gtx Context) Dimensions {
					if !line.Hovered() && !conn.Hovered() {
						return Dimensions{}
					}

					return ui.IconButtonSized(gtx, conn, icons.Play, false, 24, 16, th.TextMuted)
				}),
			)
		})
	}

	dims := panel.draggable(gtx, drag, row, ghost{key: host.ID, label: host.Title(), icon: ic, tint: ui.IconTint(tint, th.TextMuted), indent: indent})

	if panel.menuHost.ID == host.ID {
		ui.Menu(gtx, &panel.menu)
		ui.Menu(gtx, &panel.moveMenu)
	}

	return dims
}

func (panel *Panel) receiving(tag *bool) bool {
	return panel.dragging && panel.over[tag] && panel.target.row == ""
}

func (panel *Panel) isHeldNested() bool {
	if panel.carried == nil {
		return false
	}

	key := panel.carried.ghost.key

	if folder, ok := strings.CutPrefix(key, folderKeyPrefix); ok {
		return vault.FolderParent(folder) != ""
	}

	host, ok := panel.app.Vault().Host(key)
	return ok && vault.CleanFolder(host.Group) != ""
}
