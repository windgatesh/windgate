package desktop

import (
	"image"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/windgatesh/windgate/internal/common/icons"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/desktop/base"
	"github.com/windgatesh/windgate/internal/desktop/settings"
)

const (
	pageChipMin = unit.Dp(40)
)

type pageTab struct {
	page   base.Page
	former base.Page
	appear kit.Anim
	grow   kit.Anim
	track  tabTrack
	slot   int
	x      int
	width  int
	shown  bool

	closing bool
	lit     bool

	row   widget.Clickable
	close widget.Clickable
}

func (app *App) pageTabs() [2]*pageTab {
	return [2]*pageTab{&app.settingsTab, &app.pluginTab}
}

func (app *App) OpenSettings() {
	app.openSettings()
}

func (app *App) openSettings() *settings.Dialog {
	dialog, ok := app.settingsTab.page.(*settings.Dialog)

	if !ok {
		dialog = settings.New(app)
	}

	app.openPage(&app.settingsTab, dialog)
	return dialog
}

func (app *App) OpenPlugin(page base.Page) {
	app.openPage(&app.pluginTab, page)
}

func (app *App) openPage(tab *pageTab, page base.Page) {
	app.palette.Close()
	app.leaveFullscreen()

	if tab.page == nil {
		tab.grow.Set(0)
		tab.slot = len(app.ws.tabs)
	}

	if tab.page != page {
		tab.former, tab.page = tab.page, page
		tab.appear.Set(0)
	}

	app.revealPage(tab)
}

func (app *App) revealPage(tab *pageTab) {
	if tab.shown {
		return
	}

	app.hidePage()
	tab.shown, tab.closing = true, false
}

func (app *App) layoutPage(gtx Context, tab *pageTab) Dimensions {
	for _, other := range app.pageTabs() {
		if other != tab {
			other.appear.Set(0)
		}
	}

	shown := tab.appear.Animate(gtx, 1, kit.Slow)

	if shown >= 1 {
		tab.former = nil
	}

	if tab.former != nil {
		paintPage(gtx.Disabled(), tab.former, max(1-2*shown, 0))
	}

	return paintPage(gtx, tab.page, shown)
}

func (app *App) leavingPage(gtx Context) (*pageTab, float32) {
	for _, tab := range app.pageTabs() {
		if tab.page == nil {
			continue
		}

		if left := tab.appear.Leave(gtx, 0, kit.Normal); left > 0 {
			return tab, left
		}
	}

	return nil, 0
}

func paintPage(gtx Context, page base.Page, shown float32) Dimensions {
	defer paint.PushOpacity(gtx.Ops, shown).Pop()
	return page.Page(gtx)
}

func (app *App) pageWidths(gtx Context, avail, most int) int {
	open, taken := 0, 0

	for _, tab := range app.pageTabs() {
		if tab.page != nil {
			open++
		}
	}

	full := min(most, avail/(open+1))

	for _, tab := range app.pageTabs() {
		tab.measure(gtx, full)
		taken += tab.width
	}

	return taken
}

func (tab *pageTab) measure(gtx Context, full int) {
	if tab.page == nil {
		return
	}

	if !tab.closing {
		tab.width = int(float32(full) * tab.grow.Animate(gtx, 1, kit.Slow))
		return
	}

	tab.width = int(float32(full) * tab.grow.Leave(gtx, 0, kit.Fast))

	if tab.width <= 0 {
		*tab = pageTab{}
	}
}

func (app *App) placePages(x, from, before int) int {
	for _, tab := range app.pageTabs() {
		slot := min(max(tab.slot, 0), len(app.ws.tabs))

		if tab.width > 0 && slot >= from && slot < before {
			tab.x = x
			x += tab.width
		}
	}

	return x
}

func (chrome *chrome) pageEvents(app *App, gtx Context, tab *pageTab) {
	tr := &tab.track

	for {
		ev, ok := gtx.Event(pointer.Filter{Target: tr, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})

		if !ok {
			break
		}

		pointerEvent, isPointer := ev.(pointer.Event)

		if !isPointer {
			continue
		}

		switch pointerEvent.Kind {
		case pointer.Press:
			if pointerEvent.Buttons.Contain(pointer.ButtonTertiary) && !tab.closing {
				app.closePage(tab)
				gtx.Execute(op.InvalidateCmd{})
				continue
			}

			if pointerEvent.Buttons.Contain(pointer.ButtonPrimary) {
				tr.press(pointerEvent)
			}
		case pointer.Drag:
			if tr.down && tr.follow(gtx, pointerEvent) {
				tab.slot = chrome.slotAt(app, tr.center(tab.width))
				gtx.Execute(op.InvalidateCmd{})
			}
		case pointer.Release, pointer.Cancel:
			tr.down, tr.dragging = false, false
		}
	}
}

func (chrome *chrome) slotAt(app *App, center float32) int {
	slot := 0

	for index, tab := range app.ws.tabs {
		place, ok := chrome.tabPos[tab]

		if ok && float32(place[0]+place[1]/2) < center {
			slot = index + 1
		}
	}

	return slot
}

func (chrome *chrome) crossPages(app *App, from int, center float32) bool {
	for _, tab := range app.pageTabs() {
		if tab.width == 0 {
			continue
		}

		mid := float32(tab.x) + float32(tab.width)/2
		slot := min(max(tab.slot, 0), len(app.ws.tabs))

		switch {
		case from == slot-1 && center > mid:
			tab.slot = slot - 1
			return true
		case from == slot && center < mid:
			tab.slot = slot + 1
			return true
		}
	}

	return false
}

func (app *App) hidePage() {
	if tab := app.shownPage(); tab != nil {
		tab.shown = false
		tab.page.Flush()
	}
}

func (app *App) closeCurrent() {
	if tab := app.shownPage(); tab != nil {
		app.closePage(tab)
		return
	}

	app.ws.closeActivePane(app)
}

func (app *App) closePage(tab *pageTab) {
	tab.page.Flush()
	tab.lit = tab.shown
	tab.shown, tab.closing = false, true

	if tab.lit {
		app.ws.focusActive()
	}
}

func (app *App) shownPage() *pageTab {
	for _, tab := range app.pageTabs() {
		if tab.page != nil && tab.shown {
			return tab
		}
	}

	return nil
}

func (app *App) showingTerminal() bool {
	return app.shownPage() == nil && app.ws.current() != nil
}

func (app *App) activeTerminalTab() int {
	if app.shownPage() != nil {
		return -1
	}

	return app.ws.active
}

func (chrome *chrome) pageChip(app *App, gtx Context, tab *pageTab) {
	if tab.page == nil {
		return
	}

	x, width := chrome.slideX(app, gtx, &tab.track, tab.x, tab.width), tab.width

	if tab.closing {
		gtx = gtx.Disabled()
	}

	if tab.row.Clicked(gtx) {
		app.revealPage(tab)
	}

	if tab.close.Clicked(gtx) {
		app.closePage(tab)
		gtx.Execute(op.InvalidateCmd{})
	}

	ui := app.kit
	th := app.th()
	height := gtx.Dp(tabHeight)
	top := gtx.Constraints.Max.Y - height

	if width < gtx.Dp(pageChipMin) {
		gtx.Execute(op.InvalidateCmd{})
		return
	}

	defer op.Offset(image.Pt(x, top)).Push(gtx.Ops).Pop()
	size := image.Pt(width, height)
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	tab.track.placedX = x
	defer func() {
		pass := pointer.PassOp{}.Push(gtx.Ops)
		event.Op(gtx.Ops, &tab.track)
		pass.Pop()
	}()
	hover := ui.Hover(gtx, kit.Key(&tab.row, 9), tab.row.Hovered())

	if !tab.shown && hover > 0 {
		kit.RRect(gtx, image.Rect(gtx.Dp(3), gtx.Dp(4), width-gtx.Dp(3), height-gtx.Dp(4)), gtx.Dp(th.RadiusSmall), kit.Fade(th.Hover, hover*2))
	}

	foreground := kit.Lerp(kit.Lerp(th.TextMuted, th.Text, hover), th.Text, kit.B2F(tab.shown || tab.closing && tab.lit))

	if tab.closing {
		left := float32(width) / float32(gtx.Dp(tabMaxWidth))
		foreground = kit.Fade(foreground, left*left)
	}

	tab.row.Layout(gtx, func(gtx Context) Dimensions {
		gtx.Constraints = layout.Exact(size)
		layout.Inset{Left: 12, Right: 6}.Layout(gtx, func(gtx Context) Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx Context) Dimensions { return tab.page.Icon().Layout(gtx, 16, foreground) }),
				layout.Rigid(kit.Gap(8)),
				layout.Flexed(1, func(gtx Context) Dimensions {
					gtx.Constraints.Min.Y = height
					return layout.W.Layout(gtx, func(gtx Context) Dimensions {
						return ui.Label(gtx, kit.TextStyle{Color: foreground, MaxLines: 1}, tab.page.Title())
					})
				}),
				layout.Rigid(func(gtx Context) Dimensions {
					if !(tab.shown || tab.row.Hovered() || tab.close.Hovered()) {
						return Dimensions{Size: image.Pt(gtx.Dp(22), gtx.Dp(22))}
					}

					return ui.IconButtonSized(gtx, &tab.close, icons.Close, false, 22, 13, th.TextMuted)
				}),
			)
		})
		kit.Cursor(gtx, size, pointer.CursorPointer)
		return Dimensions{Size: size}
	})
}
