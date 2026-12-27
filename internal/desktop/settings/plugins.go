package settings

import (
	"image"
	"image/color"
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
)

const (
	pluginResults   = 16
	pluginArtWidth  = unit.Dp(84)
	pluginArtHeight = unit.Dp(54)
	pluginArtGap    = unit.Dp(14)
	pluginIconSize  = unit.Dp(22)
	pluginTileLift  = 0.06
	errorPrefix     = "plugin: "
)

const (
	tabInstalled = iota
	tabMarket
)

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

func plainError(text string) string {
	return strings.TrimPrefix(text, errorPrefix)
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
