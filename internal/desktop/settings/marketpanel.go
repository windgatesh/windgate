package settings

import (
	"image"
	"strings"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/windgatesh/windgate/internal/common/icons"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/core/apptheme"
	"github.com/windgatesh/windgate/internal/core/plugin"
	"github.com/windgatesh/windgate/internal/desktop/base"
	"github.com/windgatesh/windgate/internal/desktop/dialogs"
)

const (
	marketRowHeight = unit.Dp(76)
	marketArtWidth  = unit.Dp(56)
	marketArtHeight = unit.Dp(38)
	marketAction    = unit.Dp(28)
	marketMenuWidth = unit.Dp(220)
)

const (
	marketMenuFile = iota
	marketMenuManage
	marketMenuReload
	marketMenuSep
	marketMenuPublish
)

type Market struct {
	app     base.Host
	section pluginsPage
	search  widget.Editor
	list    kit.ScrollList
	moving  kit.Rows
	rows    map[string]*kit.Row
	views   map[string]*pluginView
	front   *pluginView
	more    widget.Clickable
	menu    kit.Menu
}

func NewMarket(app base.Host) *Market {
	market := &Market{app: app, rows: map[string]*kit.Row{}, views: map[string]*pluginView{}}
	dialogs.SingleLine(&market.search)
	return market
}

func (market *Market) Title() string     { return "Marketplace" }
func (market *Market) Icon() *icons.Icon { return icons.Store }
func (market *Market) Side() base.Side   { return base.Left }
func (market *Market) Shortcut() string  { return "Alt+7" }
func (market *Market) Refresh()          {}

func (market *Market) Actions(gtx Context) Dimensions {
	ui := market.app.Kit()

	if market.more.Clicked(gtx) {
		market.menu.Width = marketMenuWidth
		market.menu.Open([]kit.MenuItem{
			marketMenuFile:    {Label: "Install from a file…", Icon: icons.Download},
			marketMenuManage:  {Label: "Installed plugins", Icon: icons.Plugin},
			marketMenuReload:  {Label: "Refresh", Icon: icons.Refresh, Disabled: market.section.loading},
			marketMenuSep:     kit.Separator(),
			marketMenuPublish: {Label: "Publish a plugin", Icon: icons.CodeOutline},
		}, image.Pt(gtx.Dp(marketAction-marketMenuWidth), gtx.Dp(marketAction+4)))
	}

	if index, ok := market.menu.Chosen(); ok {
		market.choose(index)
	}

	dims := ui.IconButtonSized(gtx, &market.more, icons.MoreH, false, marketAction, 16, ui.Th.TextMuted)
	ui.Menu(gtx, &market.menu)
	return dims
}

func (market *Market) choose(index int) {
	switch index {
	case marketMenuFile:
		market.section.chooseFile(market.app)
	case marketMenuManage:
		market.app.ManagePlugins()
	case marketMenuReload:
		market.section.load(market.app)
	case marketMenuPublish:
		market.app.OpenURL(plugin.MarketRepo)
	}
}

func (market *Market) Body(gtx Context) Dimensions {
	ui := market.app.Kit()
	market.section.update(market.app, gtx)

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx Context) Dimensions {
			return layout.Inset{Left: 6, Right: 6, Top: 4, Bottom: 8}.Layout(gtx, func(gtx Context) Dimensions {
				return ui.Field(gtx, &market.search, kit.FieldOpts{Hint: "Search plugins and themes", Icon: icons.Search})
			})
		}),
		layout.Flexed(1, market.results),
	)
}

func (market *Market) results(gtx Context) Dimensions {
	ui := market.app.Kit()
	section := &market.section
	query := strings.ToLower(strings.TrimSpace(market.search.Text()))

	var found []plugin.Listing
	var keys []string

	for _, listing := range section.listings {
		if matches(listing, query) {
			found = append(found, listing)
			keys = append(keys, listing.ID)
		}
	}

	switch {
	case section.problem != "":
		return ui.EmptyState(gtx, icons.Store, section.problem, "", func(gtx Context) Dimensions {
			return ui.Button(gtx, &section.retry, kit.Secondary, icons.Refresh, "Try again")
		})
	case len(found) == 0 && section.loading:
		return market.note(gtx, "Loading…")
	case len(found) == 0:
		return market.note(gtx, "Nothing found.")
	}

	have := map[string]plugin.Item{}

	for _, item := range market.app.Plugins().Items() {
		have[item.Manifest.ID] = item
	}

	return ui.RowList(gtx, &market.list, &market.moving, keys, func(gtx Context, index int) Dimensions {
		item, installed := have[found[index].ID]
		return market.listing(gtx, found[index], item, installed)
	})
}

func (market *Market) note(gtx Context, text string) Dimensions {
	ui := market.app.Kit()

	return layout.Inset{Left: 12, Top: 6}.Layout(gtx, func(gtx Context) Dimensions {
		return ui.Label(gtx, kit.TextStyle{Size: ui.Th.TextSizeSmall, Color: ui.Th.TextFaint}, text)
	})
}

func (market *Market) listing(gtx Context, listing plugin.Listing, item plugin.Item, installed bool) Dimensions {
	ui := market.app.Kit()
	th := ui.Th
	line := market.rows[listing.ID]

	if line == nil {
		line = &kit.Row{}
		market.rows[listing.ID] = line
	}

	if ev := line.Update(gtx); ev.Click {
		market.show(listing)
	}

	var look *apptheme.Theme

	if len(listing.Looks) > 0 {
		look = &listing.Looks[0]
	}

	return ui.Row(gtx, line, kit.RowOpts{Height: marketRowHeight}, func(gtx Context) Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx Context) Dimensions {
				return pluginArt(ui, gtx, market.section.row(listing.ID), look, image.Pt(gtx.Dp(marketArtWidth), gtx.Dp(marketArtHeight)))
			}),
			layout.Rigid(kit.Gap(12)),
			layout.Flexed(1, func(gtx Context) Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx Context) Dimensions {
						return ui.Label(gtx, kit.TextStyle{Weight: font.Medium, MaxLines: 1}, listing.Name)
					}),
					layout.Rigid(kit.Gap(2)),
					layout.Rigid(func(gtx Context) Dimensions {
						return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted, MaxLines: 2}, listing.Description)
					}),
				)
			}),
			layout.Rigid(kit.Gap(8)),
			layout.Rigid(func(gtx Context) Dimensions { return market.action(gtx, listing, item, installed) }),
		)
	})
}

func (market *Market) show(listing plugin.Listing) {
	view := market.views[listing.ID]

	if view == nil {
		view = &pluginView{app: market.app, section: &market.section, listing: listing}
		market.views[listing.ID] = view
	}

	if view != market.front || view.hidden {
		view.enter.Set(0)
		view.list.Position = layout.Position{}
	}

	market.front, view.hidden = view, false
	market.app.OpenPlugin(view)
}

func (market *Market) action(gtx Context, listing plugin.Listing, item plugin.Item, installed bool) Dimensions {
	ui := market.app.Kit()
	th := ui.Th
	row := market.section.row(listing.ID)
	click, icon, label := &row.install, icons.Download, "Install"

	still := func(icon *icons.Icon) Dimensions {
		gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(marketAction), gtx.Dp(marketAction)))
		return layout.Center.Layout(gtx, func(gtx Context) Dimensions { return icon.Layout(gtx, 16, th.TextFaint) })
	}

	switch {
	case market.section.working(listing.ID):
		return still(icons.Clock)
	case listing.Updates(item):
		click, icon, label = &row.update, icons.Refresh, "Update"
	case installed:
		return still(icons.Check)
	}

	dims := ui.IconButtonSized(gtx, click, icon, false, marketAction, 16, th.Text)

	if click.Hovered() {
		ui.Tooltip(gtx, dims.Size, label, "", kit.TipBelowEnd)
	}

	return dims
}
