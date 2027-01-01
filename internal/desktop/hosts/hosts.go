package hosts

import (
	"image"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/windgatesh/windgate/internal/common/icons"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/core/vault"
	"github.com/windgatesh/windgate/internal/desktop/base"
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
	shared   vault.Data
	teams    map[string]vault.Team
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

func (panel *Panel) Title() string { return "Hosts" }

func (panel *Panel) Icon() *icons.Icon { return icons.FolderOutline }

func (panel *Panel) Side() base.Side { return base.Left }

func (panel *Panel) Shortcut() string { return "Alt+1" }

func (panel *Panel) Refresh() {
	app := panel.app
	data := app.Vault().Snapshot()
	panel.hosts = data.Hosts
	panel.folders = data.AllFolders()
	panel.shared = vault.Data{Teams: data.Teams}
	panel.teams = map[string]vault.Team{}

	for _, team := range data.Teams {
		panel.teams[team.Folder] = team
	}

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
