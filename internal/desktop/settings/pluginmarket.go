package settings

import (
	"context"
	"strings"

	"gioui.org/layout"

	"github.com/windgatesh/windgate/internal/common/icons"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/core/apptheme"
	"github.com/windgatesh/windgate/internal/core/plugin"
	"github.com/windgatesh/windgate/internal/desktop/base"
)

func (section *pluginsPage) load(app base.Host) {
	section.asked, section.loading, section.problem = true, true, ""

	section.background(app, func() func() {
		catalog, err := app.BrowseMarket(context.Background())

		return func() {
			section.loading = false

			if err != nil {
				section.problem = "Couldn't reach the marketplace."
				return
			}

			section.listings = catalog.Plugins
		}
	})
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
