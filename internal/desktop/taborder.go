package desktop

import (
	"image"

	"github.com/windgatesh/windgate/internal/common/kit"
)

type stripChip struct {
	tab   *Tab
	page  *pageTab
	width int
}

func (chip stripChip) track() *tabTrack {
	if chip.page != nil {
		return &chip.page.track
	}

	return &chip.tab.track
}

func (chip stripChip) hovered() bool {
	if chip.page != nil {
		return chip.page.row.Hovered()
	}

	return chip.tab.row.Hovered()
}

func (chrome *chrome) carryTab(app *App, held *tabTrack) {
	order := chrome.strip.order
	at, before := -1, 0

	for index, chip := range order {
		if chip.track() == held {
			at = index
			break
		}

		before += chip.width
	}

	if at < 0 {
		return
	}

	width := order[at].width
	left := chrome.heldX(held, width)
	moved := false

	for at+1 < len(order) && left+float32(width) > float32(before+width)+float32(order[at+1].width)/2 {
		before += order[at+1].width
		order[at], order[at+1] = order[at+1], order[at]
		at++
		moved = true
	}

	for at > 0 && left < float32(before)-float32(order[at-1].width)/2 {
		before -= order[at-1].width
		order[at], order[at-1] = order[at-1], order[at]
		at--
		moved = true
	}

	if moved {
		app.arrange(order)
	}
}

func (app *App) arrange(order []stripChip) {
	active := app.ws.current()
	listed := map[*Tab]struct{}{}

	for _, chip := range order {
		if chip.tab != nil {
			listed[chip.tab] = struct{}{}
		}
	}

	places := make([]int, 0, len(listed))

	for index, tab := range app.ws.tabs {
		if _, ok := listed[tab]; ok {
			places = append(places, index)
		}
	}

	if len(places) != len(listed) {
		return
	}

	slot, next := 0, 0

	if len(places) > 0 {
		slot = places[0]
	}

	for turn, chip := range order {
		if chip.page != nil {
			chip.page.slot, chip.page.turn = slot, turn
			continue
		}

		app.ws.tabs[places[next]] = chip.tab
		slot = places[next] + 1
		next++
	}

	for index, tab := range app.ws.tabs {
		if tab == active {
			app.ws.active = index
		}
	}
}

func (app *App) tabDropped(index int) {
	for _, page := range app.pageTabs() {
		if page.slot > index {
			page.slot--
		}
	}
}

func (chrome *chrome) frontChip(app *App, gtx Context) image.Rectangle {
	page, tab := app.shownPage(), app.ws.current()
	x := 0

	for _, chip := range chrome.strip.order {
		if page != nil && chip.page == page || page == nil && tab != nil && chip.tab == tab {
			left := chrome.slideX(app, gtx, chip.track(), x, chip.width)
			return image.Rect(left, 0, left+chip.width, gtx.Constraints.Max.Y)
		}

		x += chip.width
	}

	return image.Rectangle{}
}

func (chrome *chrome) besideFront(x int, size image.Point) image.Rectangle {
	front := chrome.strip.front
	area := image.Rectangle{Max: size}

	if front.Dx() <= 0 || x >= front.Max.X || x+size.X <= front.Min.X {
		return area
	}

	if 2*x+size.X < front.Min.X+front.Max.X {
		area.Max.X = max(front.Min.X-x, 0)
		return area
	}

	area.Min.X = min(front.Max.X-x, size.X)
	return area
}

func (chrome *chrome) tabDividers(app *App, gtx Context) {
	order := chrome.strip.order
	page, terminal := app.shownPage(), app.ws.current()

	quiet := func(chip stripChip) bool {
		front := page != nil && chip.page == page || page == nil && terminal != nil && chip.tab == terminal
		return !front && !chip.hovered()
	}

	height, tall := gtx.Dp(dividerHeight), gtx.Dp(tabHeight)
	top := gtx.Constraints.Max.Y - tall + (tall-height)/2

	for index, chip := range order {
		if !quiet(chip) || index+1 < len(order) && !quiet(order[index+1]) {
			continue
		}

		edge := chip.track().placedX + chip.width

		if edge > chrome.strip.front.Min.X && edge < chrome.strip.front.Max.X {
			continue
		}

		kit.Rect(gtx, image.Rect(edge-1, top, edge, top+height), app.th().Divider)
	}
}
