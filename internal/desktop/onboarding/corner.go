package onboarding

import (
	"image"
	"strconv"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/pointer"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/common/mark"
)

const (
	flightTime = 950 * time.Millisecond
	cornerMark = 22
	titleText  = 36
	titleGap   = 26
	titleDrift = 0.16
	titleTight = -0.02
	countText  = 22
	countGap   = 18
	countDrop  = 4
	countInk   = 0.55
	touchRoom  = 8

	asideText = 19
	asideGap  = 26
	asideInk  = 0.55
	asideWait = 300 * time.Millisecond
	asideTime = 350 * time.Millisecond
)

var stepTitles = [steps]string{
	stepTheme:      "Pick a theme",
	stepBackground: "Pick a background",
	stepFont:       "Pick a terminal font",
	stepServers:    "Add your servers",
	stepPassword:   "Protect your vault",
}

type corner struct {
	flight kit.Anim
	home   image.Rectangle
}

type aside struct {
	styles [3]widget.Clickable
}

func (intro *Intro) flown(gtx Context) float32 {
	return intro.corner.flight.Animate(gtx, kit.B2F(intro.step != stepHome), flightTime)
}

func (intro *Intro) drawCorner(gtx Context, shown float32) {
	flown := intro.flown(gtx)

	if flown <= 0 {
		return
	}

	page, home := intro.page, intro.corner.home
	size := mark.Size(gtx, "", HomeMark)
	scale := mix(1, cornerMark*page.small/float32(max(size.Y, 1)), flown)
	place := f32.Pt(mix(float32(home.Min.X), page.left, flown), mix(float32(home.Min.Y), page.head-cornerMark*page.small/2, flown))
	flying := op.Affine(f32.AffineId().Scale(f32.Point{}, f32.Pt(scale, scale)).Offset(place)).Push(gtx.Ops)
	mark.Paint(gtx, "", HomeMark, soft(kit.Fade(intro.ink(gtx.Now), shown)))
	flying.Pop()
	intro.drawTitles(gtx, page.left+float32(size.X)*scale+titleGap*page.small, page.head, flown*shown)
}

func (intro *Intro) drawTitles(gtx Context, left, center, shown float32) {
	former, came := intro.passage.phases(gtx.Now, intro.page)

	if former.shown > 0 {
		intro.drawTitle(gtx, intro.passage.former, left, center+former.down*titleDrift, shown*max(2*former.shown-1, 0))
	}

	intro.drawTitle(gtx, intro.step, left, center+came.down*titleDrift, shown*max(2*came.shown-1, 0))
}

func (intro *Intro) drawTitle(gtx Context, step int, left, center, shown float32) {
	if step == stepHome {
		return
	}

	small, ink := intro.page.small, intro.ink(gtx.Now)
	title := intro.label(titleText * small)
	title.tracking = titleTight
	width := title.write(gtx, stepTitles[step], f32.Pt(left, center), kit.Fade(ink, shown))
	intro.label(countText*small).write(gtx, intro.count(step), f32.Pt(left+width+countGap*small, center+countDrop*small), kit.Fade(ink, countInk*shown))
}

func (intro *Intro) count(step int) string {
	place, whole := 0, 0

	for each := stepTheme; each <= intro.last; each++ {
		if !offered(each) {
			continue
		}

		whole++

		if each <= step {
			place++
		}
	}

	return strconv.Itoa(place) + " of " + strconv.Itoa(whole)
}

func (intro *Intro) word(gtx Context, click *widget.Clickable, value string, size, across, center, side, opacity float32) (width float32) {
	ui, room := intro.app.Kit(), int(touchRoom*intro.page.small)
	gtx.Constraints.Min = image.Point{}
	macro := op.Record(gtx.Ops)
	dims := ui.Label(gtx, kit.TextStyle{Size: intro.page.sp(gtx, size), Weight: font.Medium, Color: soft(kit.Fade(intro.ink(gtx.Now), opacity))}, value)
	label := macro.Stop()
	left := int(across)

	if side < 0 {
		left -= dims.Size.X
	}

	defer op.Offset(image.Pt(left-room, int(center)-dims.Size.Y/2-room)).Push(gtx.Ops).Pop()
	draw := func(gtx Context) Dimensions {
		defer op.Offset(image.Pt(room, room)).Push(gtx.Ops).Pop()
		label.Add(gtx.Ops)
		return Dimensions{Size: dims.Size.Add(image.Pt(2*room, 2*room))}
	}

	touched := click.Layout(gtx, draw)
	kit.Cursor(gtx, touched.Size, pointer.CursorPointer)
	return float32(dims.Size.X)
}

func (intro *Intro) drawAside(gtx Context) {
	if intro.step != stepFont {
		return
	}

	shown := glided(gtx, intro.since(gtx.Now)-asideWait, asideTime)
	left, page := intro.page.left, intro.page

	for index, name := range cursorNames {
		click := &intro.aside.styles[index]
		lit := max(intro.lit(gtx, click, chosenKey, intro.caret.style == index), intro.lit(gtx, click, hoverKey, click.Hovered()))
		left += intro.word(gtx, click, name, asideText, left, page.foot, 1, shown*mix(asideInk, 1, lit)) + asideGap*page.small
	}
}
