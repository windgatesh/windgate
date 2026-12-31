package settings

import (
	"context"
	"strings"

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

func matches(listing plugin.Listing, query string) bool {
	return query == "" || strings.Contains(strings.ToLower(strings.Join([]string{listing.Name, listing.Description, listing.Author, listing.ID}, " ")), query)
}
