package onboarding

import (
	"image"
	"image/color"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/pointer"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/widget"

	"github.com/windgatesh/windgate/internal/common/block"
	"github.com/windgatesh/windgate/internal/common/kit"
)

const (
	forwardSide  = 66
	forwardText  = 21
	forwardPad   = 34
	forwardHover = 0.04
	forwardPress = 0.05
	forwardTurn  = 480 * time.Millisecond

	startText = 16
	startPad  = 26

	backGap   = 34
	backText  = 19
	backInk   = 0.85
	backName  = "Back"
	startName = "Get started"

	pressKey uint8 = 102
)

type forward struct {
	click, back  widget.Clickable
	name, former string
	turnedAt     time.Time
	home         image.Rectangle
	shape        block.Shape
	fill, inside color.NRGBA
}

func (intro *Intro) label(size float32) hand {
	return hand{shaper: intro.app.Kit().Shaper, face: font.Font{Typeface: giantFace, Weight: font.SemiBold}, size: size}
}

func (intro *Intro) startSize(gtx Context) image.Point {
	scale := gtx.Metric.PxPerDp
	_, width := intro.label(startText * scale).spell(startName)
	return image.Pt(int(width+2*startPad*scale), gtx.Dp(startHeight))
}

func (intro *Intro) forwardName() string {
	switch intro.step {
	case stepHome:
		return startName
	case intro.last:
		return "Open Windgate"
	}

	return "Continue"
}

func (forward *forward) rename(name string, now time.Time) {
	if name == forward.name {
		return
	}

	if forward.name != "" {
		forward.former, forward.turnedAt = forward.name, now
	}

	forward.name = name
}

func (intro *Intro) forwardShape(gtx Context, flown float32) block.Shape {
	page, forward := intro.page, &intro.forward
	hand := intro.label(forwardText * page.small)
	_, width := hand.spell(forward.name)

	if turned := glided(gtx, gtx.Now.Sub(forward.turnedAt), forwardTurn); turned < 1 {
		_, former := hand.spell(forward.former)
		width = mix(former, width, turned)
	}

	side, wide := forwardSide*page.small, width+2*forwardPad*page.small
	corner := block.Shape{X: page.right - wide, Y: page.foot - side/2, Width: wide, Height: side, Radius: side / 2}
	return block.Of(forward.home, float32(forward.home.Dy())/2).Toward(corner, flown)
}

func (intro *Intro) drawForward(gtx Context) {
	forward, ui := &intro.forward, intro.app.Kit()
	forward.rename(intro.forwardName(), gtx.Now)
	flown, tones := intro.flown(gtx), intro.tones(gtx.Now)
	shape := intro.forwardShape(gtx, flown)
	intro.drawBack(gtx, shape.X, flown)
	hover := ui.Hover(gtx, kit.Key(&forward.click, hoverKey), forward.click.Hovered())
	pressed := ui.Animated(gtx, kit.Key(&forward.click, pressKey), kit.B2F(forward.click.Pressed()), kit.Fast)
	grown := 1 + forwardHover*hover*flown - forwardPress*pressed
	shape = block.Around(shape.Center(), shape.Width*grown, shape.Height*grown, shape.Radius*grown)
	forward.shape = shape
	forward.fill = kit.Lerp(kit.Lerp(ui.Th.Accent, ui.Th.AccentHover, hover), tones.text, flown)
	forward.inside = kit.Lerp(ui.Th.OnAccent, tones.dye.Base, flown)
	arrived := float32(1)

	if intro.passage.former == noStep {
		arrived = glided(gtx, intro.since(gtx.Now)-buttonAt, homeTime)
	}

	shape.Y += float32(gtx.Dp(homeRise)) * (1 - arrived)

	fadeIn(gtx, arrived, func() {
		paintShape(gtx, shape, forward.fill)
		intro.forwardContent(gtx, shape, flown, forward.inside)
	})
	area := shape.Area()
	defer op.Offset(area.Min).Push(gtx.Ops).Pop()
	forward.click.Layout(gtx, func(gtx Context) Dimensions { return Dimensions{Size: area.Size()} })
	kit.Cursor(gtx, area.Size(), pointer.CursorPointer)
}

func (intro *Intro) drawBack(gtx Context, right, shown float32) {
	if shown <= 0 {
		return
	}

	if intro.step == stepHome {
		gtx = gtx.Disabled()
	}

	click := &intro.forward.back
	lit := intro.lit(gtx, click, hoverKey, click.Hovered())
	intro.word(gtx, click, backName, backText, right-backGap*intro.page.small, intro.page.foot, -1, shown*mix(backInk, 1, lit))
}

func (intro *Intro) forwardContent(gtx Context, shape block.Shape, flown float32, tint color.NRGBA) {
	forward := &intro.forward
	defer clip.UniformRRect(shape.Area(), shape.Corner()).Push(gtx.Ops).Pop()
	hand := intro.label(mix(startText*gtx.Metric.PxPerDp, forwardText*intro.page.small, flown))
	turned := float32(1)

	if !kit.Still() {
		turned = share(gtx.Now.Sub(forward.turnedAt), forwardTurn)
	}

	write := func(name string, opacity float32) {
		if opacity <= 0 {
			return
		}

		_, width := hand.spell(name)
		hand.write(gtx, name, shape.Center().Sub(f32.Pt(width/2, 0)), kit.Fade(tint, opacity))
	}
	write(forward.former, 1-min(2*turned, 1))
	write(forward.name, max(2*turned-1, 0))
}
