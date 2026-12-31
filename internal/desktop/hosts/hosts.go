package hosts

import (
	"image"
	"image/color"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/io/transfer"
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
	"github.com/windgatesh/windgate/internal/desktop/dialogs"
)

const (
	hostMime   = "application/x-windgate-host"
	folderMime = "application/x-windgate-folder"
)

const folderIndent = 16

const (
	actionButton  = 26
	actionButtons = 3
	moreMenuWidth = 240
	headerGap     = 18
	headerPad     = 4
)

const (
	hostMenuConnect = iota
	hostMenuSplit
	hostMenuSFTP
	hostMenuSep1
	hostMenuEdit
	hostMenuDuplicate
	hostMenuMove
	hostMenuCopy
	hostMenuSep2
	hostMenuDelete
)

const (
	folderMenuNewHost = iota
	folderMenuNewFolder
	folderMenuRename
	folderMenuSep
	folderMenuDelete
)

const (
	moreNewHost = iota
	moreNewFolder
	moreSort
	moreImport
	moreImportBitvise
	moreQuick
)

type Panel struct {
	app base.Host

	sideList   kit.ScrollList
	sideMoving kit.Rows
	add        widget.Clickable
	listHeight int
	addFolder  widget.Clickable
	more       widget.Clickable
	moreMenu   kit.Menu
	list       kit.ScrollList
	moving     kit.Rows

	hosts    []vault.Host
	folders  []string
	arranged bool
	carried  *grab
	scrolled int
	scrollAt time.Time
	scrollBy float32

	rows      map[string]*kit.Row
	drags     map[string]*widget.Draggable
	groups    map[string]*groupRow
	connect   map[string]*widget.Clickable
	collapsed map[string]bool
	folding   map[string]*kit.Anim
	foldShown map[string]float32
	foldRows  map[string]int

	heldFolder string
	heldLift   float32
	folds      int
	selected   string

	menu       kit.Menu
	menuHost   vault.Host
	moveMenu   kit.Menu
	moveDest   []string
	folderMenu kit.Menu
	menuFolder string

	rootDrop  bool
	dragging  bool
	dragNow   bool
	over      map[*bool]bool
	moved     bool
	grabs     map[*widget.Draggable]*grab
	live      *kit.Rows
	space     slot
	target    slot
	aiming    bool
	gaps      map[slot]*kit.Anim
	opened    map[gapAt]opening
	slotShown float32
	edit      folderEdit
	revealed  string
	reveal    bool

	gen      int
	itemsKey itemsKey
	itemsOK  bool
	cached   []hostItem
}

type groupRow struct {
	row  kit.Row
	drag widget.Draggable
	drop bool

	enteredAt f32.Point
	landing   landing
}

type itemsKey struct {
	gen    int
	edit   bool
	parent string
	path   string
	folds  int
}

type hostItem struct {
	folder string
	depth  int
	newDir bool
	full   bool
	fold   string
	place  int
	host   *vault.Host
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

func (panel *Panel) Title() string     { return "Hosts" }
func (panel *Panel) Icon() *icons.Icon { return icons.FolderOutline }
func (panel *Panel) Side() base.Side   { return base.Left }
func (panel *Panel) Shortcut() string  { return "Alt+1" }

func (panel *Panel) Refresh() {
	app := panel.app
	data := app.Vault().Snapshot()
	panel.hosts = data.Hosts
	panel.folders = data.AllFolders()
	panel.collapsed = map[string]bool{}

	for _, folder := range data.Collapsed {
		panel.collapsed[folder] = true
	}

	panel.gen++
	panel.arranged = data.IsArranged()
	vault.SortHosts(panel.hosts)
}

func (panel *Panel) ensure() {
	if panel.rows != nil {
		return
	}

	panel.rows = map[string]*kit.Row{}
	panel.drags = map[string]*widget.Draggable{}
	panel.groups = map[string]*groupRow{}
	panel.connect = map[string]*widget.Clickable{}
	panel.folding = map[string]*kit.Anim{}
	panel.foldShown = map[string]float32{}
	panel.over = map[*bool]bool{}
	panel.grabs = map[*widget.Draggable]*grab{}
	panel.gaps = map[slot]*kit.Anim{}
	panel.opened = map[gapAt]opening{}
}

func (panel *Panel) Actions(gtx Context) Dimensions {
	app := panel.app
	ui := app.Kit()
	th := app.Kit().Th

	if panel.add.Clicked(gtx) {
		app.OpenDocked(base.Right, NewEditor(app, Defaults()))
	}

	if panel.addFolder.Clicked(gtx) {
		panel.newFolder(app, "")
	}

	if panel.more.Clicked(gtx) {
		panel.moreMenu.Width = moreMenuWidth
		panel.moreMenu.Open([]kit.MenuItem{
			moreNewHost:       {Label: "New host", Icon: icons.PlusOutline, Shortcut: "Ctrl+Shift+N"},
			moreNewFolder:     {Label: "New folder…", Icon: icons.FolderOutline},
			moreSort:          {Label: "Sort by name", Icon: icons.ArrowsOutline, Disabled: !panel.arranged},
			moreImport:        {Label: "Import ~/.ssh/config", Icon: icons.DownloadOutline},
			moreImportBitvise: {Label: "Import Bitvise profiles…", Icon: icons.DownloadOutline},
			moreQuick:         {Label: "Quick connect…", Icon: icons.ArrowRight},
		}, image.Pt(gtx.Dp(actionButton*actionButtons-moreMenuWidth), gtx.Dp(actionButton+4)))
	}

	if index, ok := panel.moreMenu.Chosen(); ok {
		switch index {
		case moreNewHost:
			app.OpenDocked(base.Right, NewEditor(app, Defaults()))
		case moreNewFolder:
			panel.newFolder(app, "")
		case moreSort:
			app.Vault().SortByName()
		case moreImport:
			app.ImportSSHConfig()
		case moreImportBitvise:
			app.ImportBitvise()
		case moreQuick:
			app.ShowPalette()
		}
	}

	btn := func(clk *widget.Clickable, ic *icons.Icon) layout.FlexChild {
		return layout.Rigid(func(gtx Context) Dimensions {
			return ui.IconButtonSized(gtx, clk, ic, false, actionButton, 16, th.TextMuted)
		})
	}
	dims := layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		btn(&panel.addFolder, icons.NewFolderOutline),
		btn(&panel.add, icons.PlusOutline),
		btn(&panel.more, icons.MoreH),
	)
	ui.Menu(gtx, &panel.moreMenu)
	return dims
}

func (panel *Panel) items() []hostItem {
	key := itemsKey{panel.gen, panel.edit.active, panel.edit.parent, panel.edit.path, panel.folds}

	if panel.itemsOK && key == panel.itemsKey {
		return panel.cached
	}

	panel.cached, panel.itemsKey, panel.itemsOK = panel.buildItems(), key, true
	return panel.cached
}

func (panel *Panel) buildItems() []hostItem {
	children := map[string][]string{}

	for _, folder := range panel.folders {
		parent := vault.FolderParent(folder)
		children[parent] = append(children[parent], folder)
	}

	hostsIn := map[string][]*vault.Host{}

	for index := range panel.hosts {
		folder := vault.CleanFolder(panel.hosts[index].Group)
		hostsIn[folder] = append(hostsIn[folder], &panel.hosts[index])
	}

	var out []hostItem
	var walk func(folder string, depth int, fold string)
	walk = func(folder string, depth int, fold string) {
		if panel.edit.active && panel.edit.path == "" && panel.edit.parent == folder {
			out = append(out, hostItem{depth: depth, newDir: true})
		}

		for _, file := range children[folder] {
			out = append(out, hostItem{folder: file, depth: depth, full: len(children[file]) > 0 || len(hostsIn[file]) > 0, fold: fold})
			inner := fold
			_, folding := panel.foldShown[file]

			if inner == "" && folding {
				inner = file
			}

			if !panel.collapsed[file] || inner == file {
				walk(file, depth+1, inner)
			}
		}

		for _, host := range hostsIn[folder] {
			out = append(out, hostItem{depth: depth, host: host, fold: fold})
		}
	}
	walk("", 0, "")
	panel.foldRows = map[string]int{}

	for index := range out {
		out[index].place = panel.foldRows[out[index].fold]
		panel.foldRows[out[index].fold]++
	}

	return out
}

func (panel *Panel) Body(gtx Context) Dimensions {
	app := panel.app
	panel.ensure()
	panel.live = &panel.moving
	panel.handleMenus(app, gtx)
	panel.stepFolds(gtx)
	panel.stepGaps(gtx)

	items := panel.items()
	keys := make([]string, len(items))

	for index, item := range items {
		keys[index] = item.key()
	}

	panel.showFolder(&panel.list, items, 0)
	panel.moving.Instant = panel.foldedKeys(items)
	dims := panel.rowList(gtx, &panel.list, keys, func(gtx Context, index int) Dimensions {
		return panel.item(app, gtx, items[index])
	})
	panel.invalidateIfStale(gtx)
	return dims
}

func (panel *Panel) invalidateIfStale(gtx Context) {
	if (itemsKey{panel.gen, panel.edit.active, panel.edit.parent, panel.edit.path, panel.folds}) != panel.itemsKey {
		gtx.Execute(op.InvalidateCmd{})
	}
}

func (panel *Panel) stepFolds(gtx Context) {
	clear(panel.foldShown)

	for folder, anim := range panel.folding {
		shown := anim.Animate(gtx, kit.B2F(!panel.collapsed[folder]), kit.Slow)

		if !anim.Running(gtx.Now) {
			delete(panel.folding, folder)
			continue
		}

		panel.foldShown[folder] = shown
	}

	panel.folds = len(panel.foldShown)
	panel.stepHeld(gtx)
}

func (panel *Panel) foldedKeys(items []hostItem) map[string]struct{} {
	if len(panel.foldShown) == 0 {
		return nil
	}

	folded := map[string]struct{}{}

	for _, item := range items {
		if item.fold != "" {
			folded[item.key()] = struct{}{}
		}
	}

	return folded
}

func (panel *Panel) toggleFolder(folder string) {
	if _, ok := panel.folding[folder]; !ok {
		anim := &kit.Anim{}
		anim.Set(kit.B2F(!panel.collapsed[folder]))
		panel.folding[folder] = anim
	}

	panel.collapsed[folder] = !panel.collapsed[folder]
	panel.gen++
	panel.app.Vault().CollapseFolder(folder, panel.collapsed[folder])
}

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

	if ev.Click && !editing {
		panel.toggleFolder(it.folder)
	}

	if ev.Context && !editing {
		panel.menuFolder = it.folder
		panel.folderMenu.Width = 230
		panel.folderMenu.Open([]kit.MenuItem{
			folderMenuNewHost:   {Label: "New host here", Icon: icons.PlusOutline},
			folderMenuNewFolder: {Label: "New subfolder…", Icon: icons.NewFolderOutline},
			folderMenuRename:    {Label: "Rename…", Icon: icons.Edit},
			folderMenuSep:       kit.Separator(),
			folderMenuDelete:    {Label: "Delete folder", Icon: icons.Delete, Danger: true},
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
				layout.Rigid(func(gtx Context) Dimensions { return folderIcon(gtx, it.full, openness, fg) }),
				layout.Rigid(kit.Gap(10)),
				layout.Flexed(1, func(gtx Context) Dimensions {
					if editing {
						return panel.editField(app, gtx)
					}

					return ui.Label(gtx, kit.TextStyle{Color: fg}, vault.FolderName(it.folder))
				}),
			)
		})
	}

	if editing {
		return row(gtx)
	}

	dims := panel.draggable(gtx, &group.drag, row, ghost{key: it.key(), label: vault.FolderName(it.folder), icon: icons.FolderOutline, tint: th.TextMuted, indent: indent + folderIconAt})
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
		panel.menu.Open([]kit.MenuItem{
			hostMenuConnect:   {Label: "Connect", Icon: icons.Play, Shortcut: "Double-click"},
			hostMenuSplit:     {Label: "Connect in split pane", Icon: icons.SplitRight},
			hostMenuSFTP:      {Label: "Open SFTP", Icon: icons.FolderOutline},
			hostMenuSep1:      kit.Separator(),
			hostMenuEdit:      {Label: "Edit…", Icon: icons.Edit},
			hostMenuDuplicate: {Label: "Duplicate", Icon: icons.Copy},
			hostMenuMove:      {Label: "Move to folder…", Icon: icons.FolderOutline},
			hostMenuCopy:      {Label: "Copy ssh command", Icon: icons.Terminal},
			hostMenuSep2:      kit.Separator(),
			hostMenuDelete:    {Label: "Delete", Icon: icons.Delete, Danger: true},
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
		app.Vault().MoveHost(value, folder)
		return true
	case folderMime:
		if folder == value || vault.InFolder(folder, value) || vault.FolderParent(value) == folder {
			return false
		}

		to := vault.CleanFolder(folder + vault.FolderSep + vault.FolderName(value))

		if slices.Contains(panel.folders, to) {
			app.Toasts().Error("Folder already exists", "A folder named “"+vault.FolderName(to)+"” already exists there.")
			return false
		}

		panel.renamed(value, to)
		app.Vault().RenameFolder(value, to)
		return true
	}

	return false
}

func (panel *Panel) handleMenus(app base.Host, gtx Context) {
	if index, ok := panel.menu.Chosen(); ok {
		panel.hostAction(app, gtx, index)
	}

	if index, ok := panel.moveMenu.Chosen(); ok && index < len(panel.moveDest) {
		app.Vault().MoveHost(panel.menuHost.ID, panel.moveDest[index])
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
		app.OpenDocked(base.Right, NewEditor(app, host))
	case hostMenuDuplicate:
		host.ID = ""
		host.Label = host.Title() + " (copy)"
		app.Vault().SaveHost(host)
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
		app.Open(dialogs.NewConfirm(app.Kit(), "Delete this host?", "“"+host.Title()+"” and its port forwarding rules will be removed.", "Delete", func() {
			app.Vault().DeleteHost(host.ID)
		}))
	}
}

func (panel *Panel) openMoveMenu(gtx Context, host vault.Host) {
	current := vault.CleanFolder(host.Group)
	panel.moveDest = append(panel.moveDest[:0], "")
	items := []kit.MenuItem{{Label: "No folder", Icon: icons.HomeOutline, Disabled: current == ""}}

	for _, folder := range panel.folders {
		panel.moveDest = append(panel.moveDest, folder)
		items = append(items, kit.MenuItem{Label: vault.FolderName(folder), Icon: icons.FolderOutline, Disabled: folder == current, Depth: strings.Count(folder, vault.FolderSep)})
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

func (panel *Panel) beginFrame() {
	panel.dragging = panel.dragNow
	panel.dragNow = false
}

type sideItem struct {
	header string
	host   hostItem
	empty  bool
}

func (panel *Panel) Sidebar(gtx Context) Dimensions {
	app := panel.app
	panel.ensure()
	panel.beginFrame()
	panel.live = &panel.sideMoving
	panel.handleMenus(app, gtx)
	panel.stepFolds(gtx)
	panel.stepGaps(gtx)

	var items []sideItem
	items = append(items, sideItem{header: "Hosts"})
	hosts := panel.items()

	for _, it := range hosts {
		items = append(items, sideItem{host: it})
	}

	if len(hosts) == 0 {
		items = append(items, sideItem{empty: true})
	}
	panel.listHeight = gtx.Constraints.Max.Y
	keys := make([]string, len(items))

	for index, item := range items {
		keys[index] = "header " + item.header

		if item.empty {
			keys[index] = "empty"
		}

		if item.header == "" && !item.empty {
			keys[index] = item.host.key()
		}
	}

	panel.showFolder(&panel.sideList, hosts, 1)
	panel.sideMoving.Instant = panel.foldedKeys(hosts)
	dims := layout.Inset{Left: 8, Right: 8}.Layout(gtx, func(gtx Context) Dimensions {
		return panel.rowList(gtx, &panel.sideList, keys, func(gtx Context, index int) Dimensions {
			it := items[index]

			switch {
			case it.header != "":
				return panel.sectionHeader(app, gtx, it.header, it.header == "Hosts")
			case it.empty:
				return panel.hostsEmpty(app, gtx)
			default:
				return panel.item(app, gtx, it.host)
			}
		})
	})
	panel.invalidateIfStale(gtx)
	return dims
}

func (panel *Panel) sectionHeader(app base.Host, gtx Context, title string, hosts bool) Dimensions {
	ui := app.Kit()

	if hosts {
		panel.acceptDrop(app, gtx, &panel.rootDrop, "", nil)
	}

	dims := layout.Inset{Left: 12, Right: 4, Top: headerGap, Bottom: headerPad}.Layout(gtx, func(gtx Context) Dimensions {
		gtx.Constraints.Min.Y = gtx.Dp(26)
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx Context) Dimensions {
				return ui.PanelTitle(gtx, title)
			}),
			layout.Rigid(func(gtx Context) Dimensions {
				if !hosts {
					return Dimensions{}
				}

				return panel.Actions(gtx)
			}),
		)
	})

	if hosts {
		row := image.Rectangle{Min: image.Pt(0, gtx.Dp(headerGap-headerPad)), Max: dims.Size}
		panel.dropArea(app, gtx, &panel.rootDrop, row, panel.receiving(&panel.rootDrop) && panel.isHeldNested())
	}

	return dims
}

func (panel *Panel) hostsEmpty(app base.Host, gtx Context) Dimensions {
	ui := app.Kit()
	th := app.Kit().Th

	return layout.Inset{Left: 12, Top: 4, Bottom: 8}.Layout(gtx, func(gtx Context) Dimensions {
		return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextFaint}, "No hosts yet")
	})
}

func New(app base.Host) *Panel {
	return &Panel{app: app}
}

type (
	Context    = base.Context
	Dimensions = base.Dimensions
)
