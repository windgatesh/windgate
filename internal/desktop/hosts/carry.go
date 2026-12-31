package hosts

import (
	"image"
	"slices"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/windgatesh/windgate/internal/common/kit"
)

const (
	scrollEdge  = unit.Dp(36)
	scrollSpeed = unit.Dp(620)
	scrollStep  = 32 * time.Millisecond
)

func (panel *Panel) Carrying() bool { return panel.carried != nil }

func (panel *Panel) rowList(gtx Context, list *kit.ScrollList, keys []string, row layout.ListElement) Dimensions {
	held := panel.carried

	if held != nil {
		held.drawn = false
	}

	dims := panel.app.Kit().RowList(gtx, list, panel.live, keys, row)
	panel.scrolled = panel.live.Scrolled(gtx.Now, list)

	if held != nil && !held.drawn && held.lifted {
		panel.keepHeld(gtx, held)
	}

	if held = panel.carried; held == nil {
		return dims
	}

	if !held.lifted {
		panel.carried = nil
		return dims
	}

	top, _ := panel.live.Top(gtx.Now, held.ghost.key)
	held.top = top - panel.scrolled
	panel.aim(gtx, held.ghost.key, held.point)
	panel.scrollNear(gtx, list, held.point)
	panel.carry(gtx, held)
	return dims
}

func (panel *Panel) keepHeld(gtx Context, held *grab) {
	index := slices.IndexFunc(panel.cached, func(item hostItem) bool { return item.key() == held.ghost.key })

	if index < 0 {
		held.lifted = false
		return
	}

	defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
	defer paint.PushOpacity(gtx.Ops, 0).Pop()
	defer op.Offset(image.Pt(0, held.top)).Push(gtx.Ops).Pop()
	panel.itemRow(panel.app, gtx, panel.cached[index])
}

func (panel *Panel) carry(gtx Context, held *grab) {
	macro := op.Record(gtx.Ops)
	start := held.point.Sub(held.at)
	area := panel.ghostArea(gtx, held.ghost, held.at, held.size, held.lift).Add(start.Round())
	panel.drawGhost(gtx, held.ghost, area)
	op.Defer(gtx.Ops, macro.Stop())

	row := image.Pt(gtx.Dp(rowInset+held.ghost.indent-chipPad), held.top+held.size.Y/2)
	held.offset = image.Pt(area.Min.X, (area.Min.Y+area.Max.Y)/2).Sub(row)
}

func (panel *Panel) scrollNear(gtx Context, list *kit.ScrollList, at f32.Point) {
	speed := edgeSpeed(at.Y, float32(gtx.Constraints.Max.Y), float32(gtx.Dp(scrollEdge)))
	atTop := list.Position.First == 0 && list.Position.Offset <= 0

	if at.X < 0 || at.X > float32(gtx.Constraints.Max.X) || speed == 0 || speed < 0 && atTop || speed > 0 && !list.Position.BeforeEnd {
		panel.scrollAt, panel.scrollBy = time.Time{}, 0
		return
	}

	if !panel.scrollAt.IsZero() {
		passed := min(gtx.Now.Sub(panel.scrollAt), scrollStep)
		panel.scrollBy += speed * float32(gtx.Dp(scrollSpeed)) * float32(passed.Seconds())
		whole := int(panel.scrollBy)
		list.Position.Offset += whole
		panel.scrollBy -= float32(whole)
	}

	panel.scrollAt = gtx.Now
	gtx.Execute(op.InvalidateCmd{})
}

func edgeSpeed(at, height, edge float32) float32 {
	switch {
	case at < edge:
		return -min((edge-at)/edge, 1)
	case at > height-edge:
		return min((at-height+edge)/edge, 1)
	}

	return 0
}
