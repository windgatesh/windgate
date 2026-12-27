package settings

import (
	"context"
	"image"
	"image/color"
	"io"
	"os"
	"strings"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/windgatesh/windgate/internal/common/icons"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/common/theme"
	"github.com/windgatesh/windgate/internal/common/themegrid"
	"github.com/windgatesh/windgate/internal/core/apptheme"
	"github.com/windgatesh/windgate/internal/core/plugin"
	"github.com/windgatesh/windgate/internal/desktop/base"
	"github.com/windgatesh/windgate/internal/desktop/dialogs"
	"github.com/windgatesh/windgate/internal/platform/open"
)

const (
	pluginResults    = 16
	pluginFolderPerm = 0o700
	pluginArtWidth   = unit.Dp(84)
	pluginArtHeight  = unit.Dp(54)
	pluginArtGap     = unit.Dp(14)
	pluginIconSize   = unit.Dp(22)
	pluginTileLift   = 0.06
	permissionBullet = "•  "
	errorPrefix      = "plugin: "
)

const (
	tabInstalled = iota
	tabMarket
)

var permissionTexts = map[string]string{
	plugin.PermissionRun:       "Run commands on the servers you are connected to",
	plugin.PermissionWrite:     "Type in your terminals",
	plugin.PermissionRead:      "Read what your terminals print and the text you select",
	plugin.PermissionHosts:     "See your saved hosts, without passwords or keys, and connect to them",
	plugin.PermissionSessions:  "See the name, address and user of open sessions",
	plugin.PermissionClipboard: "Put text in your clipboard",
}

const networkText = "Exchange data with "

type pluginRow struct {
	enabled widget.Bool
	remove  widget.Clickable
	update  widget.Clickable
	install widget.Clickable
	page    widget.Clickable
	art     *theme.Theme
	look    apptheme.Theme
}

type pluginsPage struct {
	tab     kit.Segmented
	search  widget.Editor
	rows    map[string]*pluginRow
	file    widget.Clickable
	folder  widget.Clickable
	reload  widget.Clickable
	retry   widget.Clickable
	publish widget.Clickable
	market  *plugin.Market
	results chan func()

	listings []plugin.Listing
	asked    bool
	loading  bool
	problem  string
	busy     map[string]struct{}
}

func (section *pluginsPage) row(id string) *pluginRow {
	if section.rows == nil {
		section.rows = map[string]*pluginRow{}
	}

	row := section.rows[id]

	if row == nil {
		row = &pluginRow{}
		section.rows[id] = row
	}

	return row
}

func (row *pluginRow) preview(look apptheme.Theme) *theme.Theme {
	if row.art == nil || row.look != look {
		row.art, row.look = theme.Preview(look), look
	}

	return row.art
}

func (section *pluginsPage) background(app base.Host, work func() func()) {
	go func() {
		section.results <- work()
		app.Invalidate()
	}()
}

func (section *pluginsPage) load(app base.Host) {
	section.asked, section.loading, section.problem = true, true, ""

	section.background(app, func() func() {
		listings, err := section.market.List(context.Background())

		return func() {
			section.loading = false

			if err != nil {
				section.problem = "Couldn't reach the marketplace."
				return
			}

			section.listings = listings
		}
	})
}

func (section *pluginsPage) update(app base.Host, gtx Context) {
	if section.results == nil {
		section.results = make(chan func(), pluginResults)
		section.busy = map[string]struct{}{}
		section.market = plugin.NewMarket(plugin.MarketURL)
		dialogs.SingleLine(&section.search)
	}

	for pending := true; pending; {
		select {
		case finish := <-section.results:
			finish()
		default:
			pending = false
		}
	}

	if !section.asked || section.retry.Clicked(gtx) && !section.loading {
		section.load(app)
	}

	section.tab.Update(gtx)

	if section.file.Clicked(gtx) {
		section.chooseFile(app)
	}

	if section.folder.Clicked(gtx) {
		openPluginsFolder(app)
	}

	if section.reload.Clicked(gtx) {
		section.background(app, func() func() {
			app.Plugins().Reload()
			return func() {}
		})
	}

	if section.publish.Clicked(gtx) {
		app.OpenURL(plugin.MarketRepo)
	}

	section.updateInstalled(app, gtx)
	section.updateMarket(app, gtx)
}

func (section *pluginsPage) updateInstalled(app base.Host, gtx Context) {
	for _, item := range app.Plugins().Items() {
		row := section.row(item.Manifest.ID)

		if row.enabled.Update(gtx) {
			section.toggle(app, item, row.enabled.Value)
		}

		row.enabled.Value = item.Enabled && item.Approved

		if row.remove.Clicked(gtx) {
			section.confirmRemoval(app, item)
		}
	}
}

func (section *pluginsPage) updateMarket(app base.Host, gtx Context) {
	for _, listing := range section.listings {
		row := section.row(listing.ID)

		if row.page.Clicked(gtx) {
			app.OpenURL(listing.Homepage)
		}

		if !row.install.Clicked(gtx) && !row.update.Clicked(gtx) {
			continue
		}

		section.download(app, listing)
	}
}

func (section *pluginsPage) toggle(app base.Host, item plugin.Item, on bool) {
	if !on {
		section.apply(app, item.Manifest.ID, func() error { return app.Plugins().Disable(item.Manifest.ID) }, nil)
		return
	}

	enable := func() {
		section.apply(app, item.Manifest.ID, func() error { return app.Plugins().Enable(item.Manifest.ID, item.Manifest.Access()) }, nil)
	}

	if item.Approved {
		enable()
		return
	}

	askAccess(app, item.Manifest, "Turn on", enable)
}

func (section *pluginsPage) apply(app base.Host, id string, change func() error, after func()) {
	if section.working(id) {
		return
	}

	section.busy[id] = struct{}{}

	section.background(app, func() func() {
		err := change()

		return func() {
			delete(section.busy, id)

			if err != nil {
				app.Toasts().Error("Couldn't change the plugin", plainError(err.Error()))
				return
			}

			if after != nil {
				after()
			}
		}
	})
}

func (section *pluginsPage) working(id string) bool {
	_, busy := section.busy[id]
	return busy
}

func (section *pluginsPage) confirmRemoval(app base.Host, item plugin.Item) {
	app.Open(dialogs.NewConfirm(app.Kit(), "Remove "+item.Manifest.Name+"?", "Its files and everything it saved are deleted.", "Remove", func() {
		section.apply(app, item.Manifest.ID, func() error { return app.Plugins().Remove(item.Manifest.ID) }, nil)
	}))
}

func (section *pluginsPage) chooseFile(app base.Host) {
	section.background(app, func() func() {
		file, err := app.Explorer().ChooseFile(plugin.Extensions...)

		if err != nil {
			return func() {}
		}

		defer file.Close()
		name := importedName + plugin.Extensions[0]

		if named, ok := file.(interface{ Name() string }); ok {
			name = named.Name()
		}

		data, err := io.ReadAll(io.LimitReader(file, plugin.MaxArchive+1))

		if err != nil {
			return func() { app.Toasts().Error("Couldn't read the file", plainError(err.Error())) }
		}

		pack, err := plugin.ReadPackage(name, data)

		if err != nil {
			return func() { app.Toasts().Error("Couldn't install the plugin", plainError(err.Error())) }
		}

		return func() { section.offer(app, pack, false) }
	})
}

func (section *pluginsPage) download(app base.Host, listing plugin.Listing) {
	if section.working(listing.ID) {
		return
	}

	section.busy[listing.ID] = struct{}{}

	section.background(app, func() func() {
		pack, err := section.market.Download(context.Background(), listing)

		return func() {
			delete(section.busy, listing.ID)

			if err != nil {
				app.Toasts().Error("Couldn't download "+listing.Name, plainError(err.Error()))
				return
			}

			section.offer(app, pack, true)
		}
	})
}

func (section *pluginsPage) offer(app base.Host, pack plugin.Package, market bool) {
	manifest := pack.Manifest

	install := func() {
		section.apply(app, manifest.ID, func() error { return app.Plugins().Install(pack, manifest.Access(), market) }, func() { announce(app, manifest) })
	}

	if len(manifest.Permissions) == 0 || allowed(app, manifest) {
		install()
		return
	}

	askAccess(app, manifest, "Install", install)
}

func allowed(app base.Host, manifest plugin.Manifest) bool {
	for _, item := range app.Plugins().Items() {
		if item.Manifest.ID == manifest.ID {
			return item.Enabled && item.Approved && item.Manifest.Access().Covers(manifest.Access())
		}
	}

	return false
}

func announce(app base.Host, manifest plugin.Manifest) {
	for _, item := range app.Plugins().Items() {
		if item.Manifest.ID != manifest.ID || len(item.Themes) == 0 {
			continue
		}

		name := item.Themes[0].ID
		app.Toasts().SuccessAction(manifest.Name+" installed", "Its themes are in Appearance.", "Use "+item.Themes[0].Name, func() { app.UseTheme(name) })
		return
	}

	app.Toasts().Success(manifest.Name+" installed", "Version "+manifest.Version+".")
}

func askAccess(app base.Host, manifest plugin.Manifest, action string, accept func()) {
	message := "By " + manifest.Author + ". It will be able to:\n" + strings.Join(accessLines(manifest.Access()), "\n")
	confirm := dialogs.NewConfirm(app.Kit(), "Allow "+manifest.Name+"?", message, action, accept)
	confirm.Lines = len(manifest.Permissions)*2 + 2
	app.Open(confirm)
}

func accessLines(access plugin.Access) []string {
	var lines []string

	for _, permission := range plugin.Permissions {
		if !access.Covers(plugin.Access{Permissions: []string{permission}}) {
			continue
		}

		text := permissionTexts[permission]

		if permission == plugin.PermissionNetwork {
			text = networkText + strings.Join(access.Network, ", ")
		}

		lines = append(lines, permissionBullet+text)
	}

	return lines
}

func plainError(text string) string {
	return strings.TrimPrefix(text, errorPrefix)
}

func openPluginsFolder(app base.Host) {
	folder := app.Plugins().Folder()
	err := os.MkdirAll(folder, pluginFolderPerm)

	if err == nil {
		err = open.File(folder)
	}

	if err != nil {
		app.Toasts().Error("Couldn't open the plugins folder", plainError(err.Error()))
	}
}

func (dialog *Dialog) pluginsPage(app base.Host, page page) []layout.FlexChild {
	section := &dialog.plugins
	ui := page.ui

	children := []layout.FlexChild{
		page.header(settingsPages[pagePlugins].title),
		layout.Rigid(func(gtx Context) Dimensions {
			return layout.Inset{Bottom: groupGap}.Layout(gtx, func(gtx Context) Dimensions {
				return ui.Segmented(gtx, &section.tab, []string{"Installed", "Marketplace"})
			})
		}),
	}

	if section.tab.Value == tabMarket {
		return append(children, section.marketView(app, page)...)
	}

	return append(children, section.installedView(app, page)...)
}

func (section *pluginsPage) installedView(app base.Host, page page) []layout.FlexChild {
	ui := page.ui
	items := app.Plugins().Items()
	rows := make([]layout.Widget, 0, len(items))

	for _, item := range items {
		rows = append(rows, section.installedRow(page, item))
	}

	if len(rows) == 0 {
		rows = append(rows, page.note("No plugins yet.", ui.Th.TextMuted))
	}

	button := func(click *widget.Clickable, kind kit.ButtonKind, icon *icons.Icon, label string) layout.Widget {
		return func(gtx Context) Dimensions { return ui.Button(gtx, click, kind, icon, label) }
	}

	return []layout.FlexChild{
		page.group("", rows...),
		page.group("Add your own",
			page.item("From a file", "A plugin in .zip, or a VS Code theme in .vsix or .json.", button(&section.file, kit.Secondary, icons.Download, "Choose…")),
			page.item("Plugins folder", "Reload after you change a plugin by hand.", func(gtx Context) Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(button(&section.folder, kit.Ghost, nil, "Open")),
					layout.Rigid(kit.Gap(8)),
					layout.Rigid(button(&section.reload, kit.Secondary, icons.Refresh, "Reload")),
				)
			}),
		),
	}
}

func (section *pluginsPage) newer(item plugin.Item) bool {
	for _, listing := range section.listings {
		if listing.Updates(item) {
			return true
		}
	}

	return false
}

func (section *pluginsPage) installedRow(page page, item plugin.Item) layout.Widget {
	ui := page.ui
	th := ui.Th
	row := section.row(item.Manifest.ID)
	detail, tint := item.Manifest.Description, th.TextMuted

	switch {
	case item.Problem != "":
		detail, tint = plainError(item.Problem), th.Danger
	case item.Enabled && !item.Approved:
		detail, tint = "It asks for new permissions. Turn it on to see them.", th.Warning
	}

	var look *apptheme.Theme

	if len(item.Themes) > 0 {
		look = &item.Themes[0].Theme
	}

	return section.entry(page, entryView{
		row: row, look: look, title: item.Manifest.Name, meta: item.Manifest.Version, detail: detail, tint: tint,
		control: func(gtx Context) Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx Context) Dimensions {
					if !section.newer(item) {
						return Dimensions{}
					}

					return layout.Inset{Right: 8}.Layout(gtx, func(gtx Context) Dimensions {
						return section.busyButton(ui, gtx, item.Manifest.ID, &row.update, "Update")
					})
				}),
				layout.Rigid(func(gtx Context) Dimensions {
					return ui.IconButtonSized(gtx, &row.remove, icons.Delete, false, 30, 16, th.TextMuted)
				}),
				layout.Rigid(kit.Gap(10)),
				layout.Rigid(func(gtx Context) Dimensions { return ui.Toggle(gtx, &row.enabled) }),
			)
		},
	})
}

type entryView struct {
	row     *pluginRow
	look    *apptheme.Theme
	title   string
	meta    string
	detail  string
	tint    color.NRGBA
	control layout.Widget
}

func (section *pluginsPage) entry(page page, view entryView) layout.Widget {
	ui := page.ui
	th := ui.Th

	return page.block(func(gtx Context) Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx Context) Dimensions { return pluginArt(ui, gtx, view) }),
			layout.Rigid(kit.Gap(pluginArtGap)),
			layout.Flexed(1, func(gtx Context) Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx Context) Dimensions {
						return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
							layout.Rigid(func(gtx Context) Dimensions { return ui.Label(gtx, kit.TextStyle{Weight: font.Medium}, view.title) }),
							layout.Rigid(kit.Gap(8)),
							layout.Rigid(func(gtx Context) Dimensions {
								return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextFaint}, view.meta)
							}),
						)
					}),
					layout.Rigid(kit.Gap(3)),
					layout.Rigid(func(gtx Context) Dimensions {
						return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: view.tint, MaxLines: 2}, view.detail)
					}),
				)
			}),
			layout.Rigid(kit.Gap(controlGap)),
			layout.Rigid(view.control),
		)
	})
}

func pluginArt(ui *kit.Kit, gtx Context, view entryView) Dimensions {
	th := ui.Th
	size := image.Pt(gtx.Dp(pluginArtWidth), gtx.Dp(pluginArtHeight))
	box, radius := image.Rectangle{Max: size}, gtx.Dp(th.Radius)

	if view.look != nil {
		themegrid.Thumbnail(gtx, view.row.preview(*view.look), size, radius)
		kit.Border(gtx, box, radius, 1, th.Border)
		return Dimensions{Size: size}
	}

	kit.RRect(gtx, box, radius, kit.Fade(th.Text, pluginTileLift))
	icon := gtx.Dp(pluginIconSize)
	defer op.Offset(size.Sub(image.Pt(icon, icon)).Div(2)).Push(gtx.Ops).Pop()
	icons.Plugin.Layout(gtx, pluginIconSize, th.TextMuted)
	return Dimensions{Size: size}
}

func (section *pluginsPage) busyButton(ui *kit.Kit, gtx Context, id string, click *widget.Clickable, label string) Dimensions {
	if section.working(id) {
		return ui.Label(gtx, kit.TextStyle{Size: ui.Th.TextSizeSmall, Color: ui.Th.TextMuted}, "Working…")
	}

	return ui.Button(gtx, click, kit.Secondary, icons.Download, label)
}

func (section *pluginsPage) marketView(app base.Host, page page) []layout.FlexChild {
	ui := page.ui
	th := ui.Th
	query := strings.ToLower(strings.TrimSpace(section.search.Text()))
	have := map[string]plugin.Item{}

	for _, item := range app.Plugins().Items() {
		have[item.Manifest.ID] = item
	}

	var rows []layout.Widget

	for _, listing := range section.listings {
		if !matches(listing, query) {
			continue
		}

		item, installed := have[listing.ID]
		rows = append(rows, section.marketRow(page, listing, item, installed))
	}

	switch {
	case section.loading && len(rows) == 0:
		rows = append(rows, page.note("Loading…", th.TextMuted))
	case section.problem != "":
		rows = []layout.Widget{page.itemColor(section.problem, "", th.Danger, func(gtx Context) Dimensions {
			return ui.Button(gtx, &section.retry, kit.Secondary, icons.Refresh, "Try again")
		})}
	case len(rows) == 0:
		rows = append(rows, page.note("Nothing found.", th.TextMuted))
	}

	return []layout.FlexChild{
		layout.Rigid(func(gtx Context) Dimensions {
			return layout.Inset{Bottom: 14}.Layout(gtx, func(gtx Context) Dimensions {
				return ui.Field(gtx, &section.search, kit.FieldOpts{Hint: "Search plugins and themes", Icon: icons.Search})
			})
		}),
		page.group("", rows...),
		page.group("", page.item("Publish a plugin", "Open a pull request with yours on GitHub.", func(gtx Context) Dimensions {
			return ui.Button(gtx, &section.publish, kit.Ghost, icons.CodeOutline, "Open")
		})),
	}
}

func matches(listing plugin.Listing, query string) bool {
	return query == "" || strings.Contains(strings.ToLower(strings.Join([]string{listing.Name, listing.Description, listing.Author, listing.ID}, " ")), query)
}

func (section *pluginsPage) marketRow(page page, listing plugin.Listing, item plugin.Item, installed bool) layout.Widget {
	ui := page.ui
	th := ui.Th
	row := section.row(listing.ID)

	var look *apptheme.Theme

	if len(listing.Looks) > 0 {
		look = &listing.Looks[0]
	}

	return section.entry(page, entryView{
		row: row, look: look, title: listing.Name, meta: "by " + listing.Author, detail: listing.Description, tint: th.TextMuted,
		control: func(gtx Context) Dimensions {
			action := func(gtx Context) Dimensions {
				switch {
				case listing.Updates(item):
					return section.busyButton(ui, gtx, listing.ID, &row.update, "Update")
				case installed:
					return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted}, "Installed")
				}

				return section.busyButton(ui, gtx, listing.ID, &row.install, "Install")
			}

			if listing.Homepage == "" {
				return action(gtx)
			}

			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx Context) Dimensions {
					return ui.IconButtonSized(gtx, &row.page, icons.Link, false, 30, 16, th.TextMuted)
				}),
				layout.Rigid(kit.Gap(8)),
				layout.Rigid(action),
			)
		},
	})
}
