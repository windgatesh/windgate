package hosts

import (
	"image"
	"image/color"
	"strings"

	"gioui.org/f32"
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
	"github.com/windgatesh/windgate/internal/common/theme"
	"github.com/windgatesh/windgate/internal/core/vault"
	"github.com/windgatesh/windgate/internal/desktop/base"
)

const (
	newFolderKey    = "new folder"
	folderKeyPrefix = "folder "
)

const (
	keyLift uint8 = iota + 20
	keyIndent
)

const (
	dragThreshold = 6
	rowInset      = 12
	folderIconAt  = 22
)

const (
	chipLeft  = unit.Dp(10)
	chipTop   = unit.Dp(8)
	chipPad   = unit.Dp(8)
	chipShare = 0.86
	rowIcon   = unit.Dp(16)
	rowGap    = unit.Dp(10)
)

type ghost struct {
	key    string
	label  string
	icon   *icons.Icon
	tint   color.NRGBA
	indent unit.Dp
}

type grab struct {
	at     f32.Point
	lifted bool
	drawn  bool
	offset image.Point
	pos    f32.Point
	point  f32.Point
	top    int
	size   image.Point
	lift   float32
	ghost  ghost
}

type landing struct {
	ghost ghost
	from  f32.Point
	left  kit.Anim
}

func folderKey(folder string) string {
	return folderKeyPrefix + folder
}

func mix(from, to, progress float32) float32 {
	return from + (to-from)*progress
}

func (panel *Panel) indent(gtx Context, owner any, indent unit.Dp) unit.Dp {
	return unit.Dp(panel.app.Kit().Animated(gtx, kit.Key(owner, keyIndent), float32(indent), kit.Slow))
}

func folderIcon(gtx Context, full bool, openness float32, tint color.NRGBA) Dimensions {
	if !full {
		return icons.FolderOutline.Layout(gtx, 18, tint)
	}

	icons.FolderFilled.Layout(gtx, 18, kit.Fade(tint, 1-openness))
	return icons.FolderOpen.Layout(gtx, 18, kit.Fade(tint, openness))
}

func (panel *Panel) renameRows(rename func(key string) string) {
	panel.moving.Rename(rename)
	panel.sideMoving.Rename(rename)
}

func (panel *Panel) renamed(from, to string) {
	moved := func(folder string) (string, bool) {
		if !vault.InFolder(folder, from) {
			return folder, false
		}

		return to + strings.TrimPrefix(folder, from), true
	}

	panel.renameRows(func(key string) string {
		folder, isFolder := strings.CutPrefix(key, folderKeyPrefix)

		if !isFolder {
			return key
		}

		folder, _ = moved(folder)
		return folderKey(folder)
	})

	groups := make(map[string]*groupRow, len(panel.groups))

	for folder, group := range panel.groups {
		if next, ok := moved(folder); ok {
			groups[next] = group
		}
	}

	for folder, group := range panel.groups {
		if _, ok := moved(folder); !ok && groups[folder] == nil {
			groups[folder] = group
		}
	}

	panel.groups = groups
	panel.heldFolder, _ = moved(panel.heldFolder)
}

func (panel *Panel) isHeld(group *groupRow) bool {
	return group != nil && group.drag.Dragging()
}

func (panel *Panel) stepHeld(gtx Context) {
	panel.heldLift = 0
	group := panel.groups[panel.heldFolder]

	if group == nil {
		return
	}

	held := panel.grabs[&group.drag]
	panel.heldLift = panel.app.Kit().Animated(gtx, kit.Key(&group.drag, keyLift), kit.B2F(held != nil && held.lifted), kit.Slow)
}

func (panel *Panel) inHeldFolder(item hostItem) bool {
	if panel.heldLift <= 0 || item.newDir {
		return false
	}

	if item.host != nil {
		return vault.InFolder(vault.CleanFolder(item.host.Group), panel.heldFolder)
	}

	return item.folder != panel.heldFolder && vault.InFolder(item.folder, panel.heldFolder)
}

func (panel *Panel) draggable(gtx Context, draggable *widget.Draggable, row func(gtx Context) Dimensions, lifted ghost) Dimensions {
	ui := panel.app.Kit()
	reach := float32(gtx.Dp(dragThreshold))
	position := draggable.Pos()
	held := panel.grabs[draggable]

	if held == nil {
		held = &grab{}
		panel.grabs[draggable] = held
	}

	lost := panel.readGrab(gtx, held)
	moved := draggable.Dragging() && (held.lifted || position.X*position.X+position.Y*position.Y > reach*reach)

	if draggable.Dragging() {
		panel.moved = moved
	}

	if moved {
		panel.dragNow = true
	}

	if held.lifted && !moved {
		panel.moving.Carry(lifted.key, held.offset)
		panel.sideMoving.Carry(lifted.key, held.offset)
	}

	if held.lifted && !moved && !lost {
		panel.place(lifted.key)
	}

	if folder, isFolder := strings.CutPrefix(lifted.key, folderKeyPrefix); moved && isFolder {
		panel.heldFolder = folder
	}

	if moved && panel.carried != held {
		held.top, _ = panel.live.Top(gtx.Now, lifted.key)
		held.top -= panel.scrolled
		held.pos = f32.Point{}
	}

	if moved && position != held.pos {
		held.pos, held.point = position, held.at.Add(position).Add(f32.Pt(0, float32(held.top)))
	}

	if moved {
		panel.carried, held.drawn = held, true
	}

	held.lifted = moved

	lift := ui.Animated(gtx, kit.Key(draggable, keyLift), kit.B2F(moved), kit.Slow)
	defer pointer.PassOp{}.Push(gtx.Ops).Pop()

	var size image.Point
	taken := func(gtx Context) Dimensions {
		if moved {
			defer paint.PushOpacity(gtx.Ops, 0).Pop()
		}

		dims := row(gtx)
		size = dims.Size
		return Dimensions{Size: image.Pt(size.X, int(float32(size.Y)*(1-lift)))}
	}

	dims := draggable.Layout(gtx, taken, nil)
	held.size, held.lift, held.ghost = size, lift, lifted
	area := clip.Rect{Max: dims.Size}.Push(gtx.Ops)
	event.Op(gtx.Ops, held)
	area.Pop()
	return dims
}

func (panel *Panel) readGrab(gtx Context, held *grab) (lost bool) {
	for {
		received, ok := gtx.Event(pointer.Filter{Target: held, Kinds: pointer.Press | pointer.Cancel})

		if !ok {
			return lost
		}

		event, ok := received.(pointer.Event)

		if !ok {
			continue
		}

		if lost = event.Kind == pointer.Cancel; !lost {
			held.at = event.Position
		}
	}
}

func (panel *Panel) ghostArea(gtx Context, lifted ghost, at f32.Point, row image.Point, lift float32) image.Rectangle {
	left := gtx.Dp(rowInset + lifted.indent - chipPad)
	full := row.X - left - gtx.Dp(chipPad)
	corner := image.Pt(left+int(float32(gtx.Dp(chipLeft))*lift), int((at.Y+float32(gtx.Dp(chipTop)))*lift))
	return image.Rectangle{Min: corner, Max: corner.Add(image.Pt(int(float32(full)*mix(1, chipShare, lift)), row.Y))}
}

func (panel *Panel) drawGhost(gtx Context, lifted ghost, area image.Rectangle) {
	ui := panel.app.Kit()
	th := ui.Th
	pad, icon, gap := gtx.Dp(chipPad), gtx.Dp(rowIcon), gtx.Dp(rowGap)
	size := area.Size()

	defer op.Offset(area.Min).Push(gtx.Ops).Pop()
	ui.SurfaceRect(gtx, image.Rectangle{Max: size}, gtx.Dp(th.RadiusSmall), theme.Solid(th.Popup), true)

	gtx.Constraints = layout.Constraints{Max: image.Pt(max(size.X-3*pad-icon-gap, 0), size.Y)}
	macro := op.Record(gtx.Ops)
	label := ui.Label(gtx, kit.TextStyle{}, lifted.label)
	text := macro.Stop()

	iconAt := op.Offset(image.Pt(pad, (size.Y-icon)/2)).Push(gtx.Ops)
	lifted.icon.Layout(gtx, rowIcon, lifted.tint)
	iconAt.Pop()

	textAt := op.Offset(image.Pt(pad+icon+gap, (size.Y-label.Size.Y)/2)).Push(gtx.Ops)
	text.Add(gtx.Ops)
	textAt.Pop()
}

func (panel *Panel) dropped(mime, value string) ghost {
	th := panel.app.Kit().Th

	if mime == folderMime {
		return ghost{label: vault.FolderName(value), icon: icons.FolderOutline, tint: th.TextMuted}
	}

	for _, host := range panel.hosts {
		if host.ID == value {
			icon, tint := base.HostIcon(panel.app.Settings(), host.OS)
			return ghost{label: host.Title(), icon: icon, tint: panel.app.Kit().IconTint(tint, th.TextMuted)}
		}
	}

	return ghost{}
}

func (panel *Panel) land(gtx Context, group *groupRow, into image.Point) {
	if group.landing.ghost.icon == nil {
		return
	}

	left := group.landing.left.Animate(gtx, 0, kit.Slow)

	if left <= 0 {
		group.landing = landing{}
		return
	}

	macro := op.Record(gtx.Ops)
	chip := group.landing.ghost
	area := panel.ghostArea(gtx, chip, group.landing.from, image.Pt(gtx.Constraints.Max.X, 2*into.Y), 1)
	from := f32.Pt(float32(area.Min.X), float32(area.Min.Y))
	target := f32.Pt(float32(into.X+gtx.Dp(chipPad)), float32(into.Y))
	place := target.Add(from.Sub(target).Mul(left))
	opacity := paint.PushOpacity(gtx.Ops, min(left*2, 1))
	moved := op.Affine(f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(left, left)).Offset(place)).Push(gtx.Ops)
	panel.drawGhost(gtx, chip, image.Rectangle{Max: area.Size()})
	moved.Pop()
	opacity.Pop()
	op.Defer(gtx.Ops, macro.Stop())
}
