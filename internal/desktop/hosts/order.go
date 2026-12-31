package hosts

import (
	"image"
	"slices"
	"strings"

	"gioui.org/f32"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/core/vault"
)

const (
	slotInset  = unit.Dp(2)
	folderEdge = 4
	keySlot    = uint8(30)
)

type gapAt struct {
	row   string
	after bool
}

type slot struct {
	gapAt
	depth  int
	beside string
	behind bool
}

type opening struct {
	height int
	depth  int
}

func (panel *Panel) hostIndent(depth int) unit.Dp {
	if len(panel.folders) == 0 {
		return 0
	}

	return unit.Dp(depth*folderIndent + folderIconAt)
}

func (panel *Panel) stepGaps(gtx Context) {
	if !panel.aiming {
		panel.space, panel.target = slot{}, slot{}
	}

	panel.aiming = false

	if _, open := panel.gaps[panel.space]; !open && panel.space.row != "" {
		gap := &kit.Anim{}
		gap.Set(0)
		panel.gaps[panel.space] = gap
	}

	clear(panel.opened)
	tall := float32(gtx.Dp(panel.app.Kit().Th.RowHeight))

	for place, gap := range panel.gaps {
		shown := gap.Animate(gtx, kit.B2F(place == panel.space), kit.Slow)

		if shown <= 0 && place != panel.space {
			delete(panel.gaps, place)
			continue
		}

		opened := panel.opened[place.gapAt]
		panel.opened[place.gapAt] = opening{height: opened.height + int(tall*shown), depth: place.depth}
	}

	panel.slotShown = panel.app.Kit().Animated(gtx, kit.Key(&panel.target, keySlot), kit.B2F(panel.target.row != ""), kit.Normal)
}

func (panel *Panel) gapAbove(key string) int {
	above := 0

	for _, item := range panel.cached {
		row := item.key()
		above += panel.opened[gapAt{row: row}].height

		if row == key {
			return above
		}

		above += panel.opened[gapAt{row: row, after: true}].height
	}

	return 0
}

func (panel *Panel) spaced(gtx Context, item hostItem, row func(gtx Context) Dimensions) Dimensions {
	if len(panel.opened) == 0 {
		return row(gtx)
	}

	above, below := panel.opened[gapAt{row: item.key()}], panel.opened[gapAt{row: item.key(), after: true}]
	panel.drawSlot(gtx, 0, above)
	moved := op.Offset(image.Pt(0, above.height)).Push(gtx.Ops)
	dims := row(gtx)
	moved.Pop()
	panel.drawSlot(gtx, above.height+dims.Size.Y, below)
	return Dimensions{Size: image.Pt(dims.Size.X, above.height+dims.Size.Y+below.height)}
}

func (panel *Panel) drawSlot(gtx Context, top int, opened opening) {
	inset := gtx.Dp(slotInset)

	if opened.height <= 2*inset {
		return
	}

	th := panel.app.Kit().Th
	left := gtx.Dp(rowInset + panel.hostIndent(opened.depth) - chipPad)
	area := image.Rect(left, top+inset, gtx.Constraints.Max.X-gtx.Dp(chipPad), top+opened.height-inset)
	shown := panel.slotShown * float32(opened.height) / float32(gtx.Dp(th.RowHeight))
	kit.RRect(gtx, area, min(gtx.Dp(th.RadiusSmall), area.Dy()/2), kit.Fade(th.Hover, shown))
}

func (panel *Panel) aim(gtx Context, held string, at f32.Point) {
	space, target := slot{}, slot{}

	if at.X >= 0 && at.X <= float32(gtx.Constraints.Max.X) {
		space, target = panel.aimedAt(gtx, held, int(at.Y))
	}

	if space != panel.space || target != panel.target {
		gtx.Execute(op.InvalidateCmd{})
	}

	panel.space, panel.target, panel.aiming = space, target, true
}

func (panel *Panel) aimedAt(gtx Context, held string, below int) (slot, slot) {
	key, inside := panel.live.Under(gtx.Now, held, below)
	index := slices.IndexFunc(panel.cached, func(item hostItem) bool { return item.key() == key })

	if index < 0 || panel.cached[index].newDir {
		return slot{}, slot{}
	}

	over := panel.cached[index]
	inside -= panel.opened[gapAt{row: key}].height
	folder, isFolder := strings.CutPrefix(held, folderKeyPrefix)
	target := slot{}

	switch {
	case isFolder:
		target = panel.folderSlot(gtx, folder, over, inside)
	case over.host != nil:
		target = panel.hostSlot(gtx, held, over, inside)
	}

	if target.row == "" && over.host == nil {
		return panel.space, target
	}

	return target, target
}

func (panel *Panel) hostSlot(gtx Context, held string, over hostItem, inside int) slot {
	folder := vault.CleanFolder(over.host.Group)
	var others []string
	next := 0

	for _, item := range panel.cached {
		if item.host == nil || vault.CleanFolder(item.host.Group) != folder {
			continue
		}

		if item.host.ID == over.host.ID {
			next = len(others)
		}

		if item.host.ID != held {
			others = append(others, item.host.ID)
		}
	}

	if over.host.ID != held && inside > gtx.Dp(panel.app.Kit().Th.RowHeight)/2 {
		next++
	}

	switch {
	case next < len(others):
		return slot{gapAt: gapAt{row: others[next]}, depth: over.depth, beside: others[next]}
	case len(others) > 0:
		last := others[len(others)-1]
		return slot{gapAt: gapAt{row: last, after: true}, depth: over.depth, beside: last, behind: true}
	}

	return slot{}
}

func (panel *Panel) folderSlot(gtx Context, held string, over hostItem, inside int) slot {
	folder, before := over.folder, false

	switch {
	case over.host != nil:
		folder = vault.CleanFolder(over.host.Group)

		if folder == "" {
			return panel.besideFolder(held, "", "", false)
		}
	case !vault.InFolder(folder, held):
		tall := gtx.Dp(panel.app.Kit().Th.RowHeight)
		before = inside < tall/folderEdge
		open := over.full && !panel.collapsed[folder]

		if !before && (open || inside <= tall-tall/folderEdge) {
			return slot{}
		}
	}

	if vault.InFolder(folder, held) {
		folder = held
	}

	return panel.besideFolder(held, vault.FolderParent(folder), folder, before)
}

func (panel *Panel) besideFolder(held, parent, folder string, before bool) slot {
	var others []string
	next := -1

	for _, sibling := range panel.folders {
		if vault.FolderParent(sibling) != parent {
			continue
		}

		if sibling == folder {
			next = len(others)
		}

		if sibling != held {
			others = append(others, sibling)
		}
	}

	if next >= 0 && !before && folder != held {
		next++
	}

	switch {
	case len(others) == 0:
		return slot{}
	case next >= 0 && next < len(others):
		return slot{gapAt: gapAt{row: folderKey(others[next])}, depth: folderDepth(others[next]), beside: others[next]}
	}

	last := others[len(others)-1]
	return slot{gapAt: gapAt{row: panel.lastRow(last, held), after: true}, depth: folderDepth(last), beside: last, behind: true}
}

func folderDepth(folder string) int {
	return strings.Count(folder, vault.FolderSep)
}

func (panel *Panel) lastRow(folder, held string) string {
	last := folderKey(folder)

	for _, item := range panel.cached {
		place := item.folder

		if item.host != nil {
			place = vault.CleanFolder(item.host.Group)
		}

		if !item.newDir && vault.InFolder(place, folder) && !vault.InFolder(place, held) {
			last = item.key()
		}
	}

	return last
}

func (panel *Panel) place(held string) {
	target := panel.target

	if target.row == "" {
		return
	}

	panel.moved = false
	store := panel.app.Vault()
	folder, isFolder := strings.CutPrefix(held, folderKeyPrefix)

	if !isFolder {
		store.PlaceHost(held, target.beside, target.behind)
		return
	}

	parent := vault.FolderParent(target.beside)

	if vault.FolderParent(folder) != parent {
		if !panel.drop(panel.app, folderMime, folder, parent) {
			return
		}

		folder = vault.CleanFolder(parent + vault.FolderSep + vault.FolderName(folder))
	}

	store.PlaceFolder(folder, target.beside, target.behind)
}
