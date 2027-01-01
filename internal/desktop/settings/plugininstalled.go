package settings

import (
	"io"
	"os"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/windgatesh/windgate/internal/common/icons"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/core/apptheme"
	"github.com/windgatesh/windgate/internal/core/plugin"
	"github.com/windgatesh/windgate/internal/desktop/base"
	"github.com/windgatesh/windgate/internal/desktop/dialogs"
	"github.com/windgatesh/windgate/internal/platform/open"
)

const pluginFolderPerm = 0o700

func (section *pluginsPage) updateInstalled(app base.Host, gtx Context) {
	for _, item := range app.Plugins().Items() {
		row := section.row(item.Manifest.ID)

		if row.enabled.Update(gtx) {
			section.toggle(app, item, row.enabled.Value)
		}

		row.enabled.Value = item.Enabled && item.Approved && item.Withdrawn == ""

		if row.remove.Clicked(gtx) {
			section.confirmRemoval(app, item)
		}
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
		page.group("Add more",
			page.item("Marketplace", "", button(&section.browse, kit.Secondary, icons.Store, "Browse")),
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
	case item.Withdrawn != "":
		detail, tint = "Withdrawn from the marketplace. "+item.Withdrawn, th.Danger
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
