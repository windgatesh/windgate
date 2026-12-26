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
	nameText   = 17
	nameGap    = 34
	nameInk    = 0.4
	nameHover  = 0.8
	nameDrop   = 16
	touchRoom  = 8

	asideText = 19
	asideGap  = 26
	asideInk  = 0.55
	asideNote = 0.5
	asideWait = 300 * time.Millisecond
	asideTime = 350 * time.Millisecond
)

var stepNames = [steps]string{stepTheme: "Theme", stepBackground: "Background", stepFont: "Font", stepServers: "Servers", stepPassword: "Password"}

type corner struct {
	names  [steps - 1]widget.Clickable
	flight kit.Anim
	home   image.Rectangle
}

type aside struct {
	styles [3]widget.Clickable
	peek   widget.Clickable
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
	intro.drawNames(gtx, flown*shown, page.head-nameDrop*page.small*(1-flown))
}

func (intro *Intro) drawNames(gtx Context, shown, center float32) {
	right := intro.page.right

	if intro.step == stepHome {
		gtx = gtx.Disabled()
	}

	for step := intro.last; step > stepHome; step-- {
		if !offered(step) {
			continue
		}

		click := &intro.corner.names[step-1]
		lit := intro.lit(gtx, click, chosenKey, step == intro.step)
		hover := intro.lit(gtx, click, hoverKey, click.Hovered())
		width := intro.word(gtx, click, stepNames[step], nameText, right, center, -1, shown*mix(mix(nameInk, nameHover, hover), 1, lit))
		right -= width + nameGap*intro.page.small
	}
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

	if click == nil {
		draw(gtx)
		return float32(dims.Size.X)
	}

	touched := click.Layout(gtx, draw)
	kit.Cursor(gtx, touched.Size, pointer.CursorPointer)
	return float32(dims.Size.X)
}

func (intro *Intro) drawAside(gtx Context) {
	shown := glided(gtx, intro.since(gtx.Now)-asideWait, asideTime)
	left, page := intro.page.left, intro.page

	switch intro.step {
	case stepFont:
		for index, name := range cursorNames {
			click := &intro.aside.styles[index]
			lit := max(intro.lit(gtx, click, chosenKey, intro.caret.style == index), intro.lit(gtx, click, hoverKey, click.Hovered()))
			left += intro.word(gtx, click, name, asideText, left, page.foot, 1, shown*mix(asideInk, 1, lit)) + asideGap*page.small
		}
	case stepPassword:
		intro.drawSecretAside(gtx, shown)
	}
}

func (intro *Intro) drawSecretAside(gtx Context, shown float32) {
	password, page, click := &intro.password, intro.page, &intro.aside.peek
	typing := password.wheel.at == withPassword && password.line.editor.Len() > 0
	present := shown * intro.lit(gtx, password, chosenKey, typing)
	name := "Show"

	if password.seen {
		name = "Hide"
	}

	if !typing {
		gtx = gtx.Disabled()
	}

	if present <= 0 {
		return
	}

	lit := max(intro.lit(gtx, click, chosenKey, password.seen), intro.lit(gtx, click, hoverKey, click.Hovered()))
	width := intro.word(gtx, click, name, asideText, page.left, page.foot, 1, present*mix(asideInk, 1, lit))

	if missing := password.missing(); missing > 0 {
		intro.word(gtx, nil, strconv.Itoa(missing)+" more", asideText, page.left+width+asideGap*page.small, page.foot, 1, present*asideNote)
	}
}
