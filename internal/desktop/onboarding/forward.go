package onboarding

import (
	"image"
	"image/color"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/pointer"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/widget"

	"github.com/windgatesh/windgate/internal/common/block"
	"github.com/windgatesh/windgate/internal/common/icons"
	"github.com/windgatesh/windgate/internal/common/kit"
)

const (
	forwardSide  = 76
	forwardArrow = 28
	forwardText  = 19
	forwardLeft  = 30
	forwardRight = 24
	forwardGap   = 14

	startArrow = 18
	startText  = 16
	startLeft  = 24
	startRight = 20
	startGap   = 10
	startNudge = 4

	forwardHover = 0.04
	forwardPress = 0.05

	startName  = "Get started"
	finishName = "Open Windgate"

	pressKey uint8 = 102
)

type forward struct {
	click        widget.Clickable
	name         string
	worded       kit.Anim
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
	return image.Pt(int(width+(startLeft+startGap+startArrow+startRight)*scale), gtx.Dp(startHeight))
}

func (intro *Intro) forwardShape(gtx Context, flown, worded float32) block.Shape {
	page := intro.page
	_, width := intro.label(forwardText * page.small).spell(intro.forward.name)
	side := forwardSide * page.small
	wide := mix(side, width+(forwardLeft+forwardGap+forwardArrow+forwardRight)*page.small, worded)
	home, corner := intro.forward.home, block.Shape{X: page.right - wide, Y: page.foot - side/2, Width: wide, Height: side, Radius: side / 2}
	return block.Of(home, float32(home.Dy())/2).Toward(corner, flown)
}

func (intro *Intro) drawForward(gtx Context) {
	forward, ui := &intro.forward, intro.app.Kit()
	name := ""

	switch intro.step {
	case stepHome:
		name = startName
	case intro.last:
		name = finishName
	}

	if name != "" {
		forward.name = name
	}

	worded := forward.worded.Animate(gtx, kit.B2F(name != ""), flightTime)
	flown, tones := intro.flown(gtx), intro.tones(gtx.Now)
	shape := intro.forwardShape(gtx, flown, worded)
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
		intro.forwardContent(gtx, shape, flown, worded, hover, forward.inside)
	})
	area := shape.Area()
	defer op.Offset(area.Min).Push(gtx.Ops).Pop()
	forward.click.Layout(gtx, func(gtx Context) Dimensions { return Dimensions{Size: area.Size()} })
	kit.Cursor(gtx, area.Size(), pointer.CursorPointer)
}

func (intro *Intro) forwardContent(gtx Context, shape block.Shape, flown, worded, hover float32, tint color.NRGBA) {
	scale, small := gtx.Metric.PxPerDp, intro.page.small
	between := func(home, corner float32) float32 { return mix(home*scale, corner*small, flown) }
	defer clip.UniformRRect(shape.Area(), shape.Corner()).Push(gtx.Ops).Pop()
	arrow := between(startArrow, forwardArrow)
	left := shape.X + shape.Width - between(startRight, forwardRight) - arrow
	center := shape.Y + shape.Height/2
	size := float32(gtx.Dp(forwardArrow))
	placed := f32.Pt(left+startNudge*scale*hover, center-arrow/2)
	drawn := op.Affine(f32.AffineId().Scale(f32.Point{}, f32.Pt(arrow/size, arrow/size)).Offset(placed)).Push(gtx.Ops)
	icons.ArrowRight.Layout(gtx, forwardArrow, tint)
	drawn.Pop()

	if worded <= 0 {
		return
	}

	hand := intro.label(between(startText, forwardText))
	_, width := hand.spell(intro.forward.name)
	hand.write(gtx, intro.forward.name, f32.Pt(left-between(startGap, forwardGap)-width, center), kit.Fade(tint, worded*worded))
}
