package settings

import (
	"context"
	"image"
	"strings"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/windgatesh/windgate/internal/common/icons"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/common/prose"
	"github.com/windgatesh/windgate/internal/core/markdown"
	"github.com/windgatesh/windgate/internal/core/plugin"
	"github.com/windgatesh/windgate/internal/desktop/base"
)

const (
	viewMaxWidth = unit.Dp(760)
	viewBottom   = unit.Dp(40)
)

type pluginView struct {
	app     base.Host
	section *pluginsPage
	listing plugin.Listing
	readme  *prose.Document
	banner  banner
	enter   kit.Anim
	arrive  kit.Anim
	hidden  bool
	asked   string
	loading bool
	problem string
	list    kit.ScrollList
	act     widget.Clickable
	home    widget.Clickable
	retry   widget.Clickable
}

func (view *pluginView) Title() string     { return view.listing.Name }
func (view *pluginView) Icon() *icons.Icon { return icons.Plugin }
func (view *pluginView) Flush()            { view.hidden = true }

func (view *pluginView) installed() (plugin.Item, bool) {
	for _, item := range view.app.Plugins().Items() {
		if item.Manifest.ID == view.listing.ID {
			return item, true
		}
	}

	return plugin.Item{}, false
}

func (view *pluginView) update(gtx Context) {
	view.section.update(view.app, gtx)

	for _, listing := range view.section.listings {
		if listing.ID == view.listing.ID {
			view.listing = listing
		}
	}

	if view.asked != view.listing.SHA256 || view.retry.Clicked(gtx) && !view.loading {
		view.load()
	}

	if view.home.Clicked(gtx) {
		view.app.OpenURL(view.listing.Homepage)
	}

	if !view.act.Clicked(gtx) {
		return
	}

	if item, ok := view.installed(); ok && !view.listing.Updates(item) {
		view.app.ManagePlugins()
		return
	}

	view.section.download(view.app, view.listing)
}

func (view *pluginView) load() {
	listing := view.listing
	view.asked, view.loading, view.problem, view.readme = listing.SHA256, true, "", nil

	view.section.background(view.app, func() func() {
		pack, err := view.section.market.Download(context.Background(), listing)
		blocks := readmeBlocks(listing.Name, pack.Readme())
		picture, _ := pack.Banner()
		picture = shrink(picture, bannerPixels)

		return func() {
			if view.asked != listing.SHA256 {
				return
			}

			view.loading = false

			if err != nil {
				view.problem = "Couldn't load the README."
				return
			}

			view.readme = prose.New(blocks)
			view.arrive.Set(0)
			view.banner.show(picture)
		}
	})
}

func readmeBlocks(name, source string) []markdown.Block {
	blocks := markdown.Parse(source)

	if len(blocks) > 0 && blocks[0].Kind == markdown.Heading && strings.EqualFold(strings.TrimSpace(markdown.Plain(blocks[0].Spans)), name) {
		return blocks[1:]
	}

	return blocks
}

func (view *pluginView) Page(gtx Context) Dimensions {
	view.update(gtx)
	entered := view.enter.Animate(gtx, 1, enterTime)
	arrived := view.arrive.Animate(gtx, kit.B2F(view.readme != nil), kit.Slow)
	ui := view.app.Kit()
	parts := []layout.Widget{view.access}

	switch {
	case view.problem != "":
		parts = append(parts, view.failure)
	case view.loading:
		parts = append(parts, view.note("Loading…"))
	case view.readme.Len() == 0:
		parts = append(parts, view.note("No README."))
	}

	count := len(parts) + 1

	if view.readme != nil {
		count += view.readme.Len()
	}

	return ui.List(gtx, &view.list, count, func(gtx Context, index int) Dimensions {
		if index == 0 {
			return view.header(gtx, entered)
		}

		inset := layout.Inset{Left: pageInsetSide, Right: pageInsetSide}

		if index == count-1 {
			inset.Bottom = viewBottom
		}

		return inset.Layout(gtx, func(gtx Context) Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(viewMaxWidth))
			gtx.Constraints.Min.X = min(gtx.Constraints.Min.X, gtx.Constraints.Max.X)

			return enterPart(gtx, entered, enterBody, func(gtx Context) Dimensions {
				if index <= len(parts) {
					return parts[index-1](gtx)
				}

				return kit.Rise(gtx, arrived, image.Point{}, func(gtx Context) Dimensions {
					return view.readme.Layout(ui, gtx, index-len(parts)-1, view.app.OpenURL)
				})
			})
		})
	})
}

func (view *pluginView) action(gtx Context) Dimensions {
	gtx.Constraints.Min.X = 0
	ui := view.app.Kit()
	item, installed := view.installed()

	switch {
	case view.section.working(view.listing.ID):
		return ui.Label(gtx, kit.TextStyle{Color: ui.Th.TextMuted}, "Working…")
	case installed && view.listing.Updates(item):
		return ui.Button(gtx, &view.act, kit.Primary, icons.Refresh, "Update")
	case installed:
		return ui.Button(gtx, &view.act, kit.Secondary, icons.Check, "Installed")
	}

	return ui.Button(gtx, &view.act, kit.Primary, icons.Download, "Install")
}

func (view *pluginView) access(gtx Context) Dimensions {
	ui := view.app.Kit()
	th := ui.Th
	lines := view.listing.Access().Describe()
	var rows []layout.FlexChild

	if len(lines) > 0 {
		rows = append(rows, layout.Rigid(func(gtx Context) Dimensions {
			return layout.Inset{Bottom: 10}.Layout(gtx, func(gtx Context) Dimensions {
				return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Weight: font.Medium}, "Permissions")
			})
		}))
	}

	for _, line := range lines {
		rows = append(rows, layout.Rigid(func(gtx Context) Dimensions {
			return layout.Inset{Bottom: 6}.Layout(gtx, func(gtx Context) Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx Context) Dimensions { return icons.Check.Layout(gtx, 14, th.TextFaint) }),
					layout.Rigid(kit.Gap(8)),
					layout.Flexed(1, func(gtx Context) Dimensions {
						return ui.Label(gtx, kit.TextStyle{Color: th.TextMuted, MaxLines: 3}, line)
					}),
				)
			})
		}))
	}

	if len(rows) == 0 {
		return Dimensions{}
	}

	return layout.Inset{Bottom: groupGap}.Layout(gtx, func(gtx Context) Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})
}

func (view *pluginView) note(text string) layout.Widget {
	return func(gtx Context) Dimensions {
		ui := view.app.Kit()
		return ui.Label(gtx, kit.TextStyle{Color: ui.Th.TextFaint}, text)
	}
}

func (view *pluginView) failure(gtx Context) Dimensions {
	ui := view.app.Kit()

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(view.note(view.problem)),
		layout.Rigid(kit.Gap(10)),
		layout.Rigid(func(gtx Context) Dimensions {
			return ui.Button(gtx, &view.retry, kit.Secondary, icons.Refresh, "Try again")
		}),
	)
}
