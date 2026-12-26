package onboarding

import (
	"image"
	"math"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/windgatesh/windgate/internal/common/block"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/common/mark"
)

const (
	homePhrase  = "Your servers,\n" + phraseLast
	HomeMark    = unit.Dp(60)
	homeSize    = unit.Sp(50)
	homeSmall   = unit.Sp(34)
	homeGap     = unit.Dp(34)
	homeRise    = unit.Dp(20)
	homeStagger = 90 * time.Millisecond
	homeTime    = 850 * time.Millisecond
	homeAt      = block.Length - 160*time.Millisecond
	caretAt     = 620 * time.Millisecond
	homeRested  = time.Minute
	markTime    = 900 * time.Millisecond

	phraseLast   = "one window."
	phraseLines  = 2
	phraseGap    = 0.16
	phraseWidth  = 0.3
	phraseHeight = 0.86
	phraseRound  = 0.08
)

var forwardKeys = map[key.Name]struct{}{key.NameReturn: {}, key.NameEnter: {}, key.NameSpace: {}, key.NameRightArrow: {}}

func (intro *Intro) opening(gtx Context) bool {
	if intro.openAt.IsZero() {
		intro.openAt = gtx.Now

		if kit.Still() {
			intro.openAt = gtx.Now.Add(-block.Length)
		}
	}

	elapsed := gtx.Now.Sub(intro.openAt)

	if elapsed >= block.Length {
		return false
	}

	if intro.skipped.Swap(false) || intro.pressedAny(gtx) {
		intro.openAt = gtx.Now.Add(-block.Length)

		if intro.finishArrival != nil {
			intro.finishArrival()
		}

		return false
	}

	intro.drawOpening(gtx, elapsed)

	if intro.finishArrival != nil {
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(hiddenFrame)})
		return true
	}

	gtx.Execute(op.InvalidateCmd{})
	return true
}

func (intro *Intro) drawOpening(gtx Context, elapsed time.Duration) {
	size := gtx.Constraints.Max
	measured := op.Record(gtx.Ops)
	intro.home(gtx, size)
	measured.Stop()

	moment := block.Opening(elapsed, size, gtx.Metric.PxPerDp, 0)
	area, corner := moment.Window.Area(), moment.Window.Corner()
	ink := paper(intro.normal)
	defer paint.PushOpacity(gtx.Ops, moment.Opacity).Pop()
	window := clip.UniformRRect(area, corner).Push(gtx.Ops)
	intro.drawCloth(gtx)
	window.Pop()
	kit.Border(gtx, area, corner, gtx.Metric.PxPerDp, kit.Fade(ink, moment.Rim))

	logo := layout.FPt(mark.Size(gtx, intro.normal.Name, HomeMark))
	middle := layout.FPt(size).Div(2).Sub(f32.Pt(0, intro.Lift()*moment.Lifted))
	defer op.Affine(f32.AffineId().Scale(logo.Div(2), f32.Pt(moment.Mark, moment.Mark)).Offset(middle.Sub(logo.Div(2)))).Push(gtx.Ops).Pop()
	mark.Paint(gtx, intro.normal.Name, HomeMark, ink)
}

func (intro *Intro) pressedAny(gtx Context) (pressed bool) {
	area := clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops)
	event.Op(gtx.Ops, &intro.openAt)
	area.Pop()

	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &intro.openAt, Kinds: pointer.Press}, key.Filter{})

		if !ok {
			return pressed
		}

		keyEvent, isKey := ev.(key.Event)
		pressed = pressed || !isKey || keyEvent.State == key.Press
	}
}

func (intro *Intro) homeInput(gtx Context) {
	forward := intro.begin.Clicked(gtx)

	for name := range forwardKeys {
		for {
			ev, ok := gtx.Event(key.Filter{Name: name})

			if !ok {
				break
			}

			if keyEvent, isKey := ev.(key.Event); isKey && keyEvent.State == key.Press {
				forward = true
			}
		}
	}

	if forward {
		intro.goTo(stepLook, gtx.Now)
	}
}

func (intro *Intro) home(gtx Context, size image.Point) {
	ui := intro.app.Kit()
	since := intro.since(gtx.Now)

	if intro.step != stepHome {
		since = homeRested
	}

	phraseSize := homeSize

	if size.X < gtx.Dp(wideWindow) {
		phraseSize = homeSmall
	}

	style := kit.TextStyle{Size: phraseSize, Weight: font.SemiBold, Align: text.Middle, MaxLines: phraseLines}
	var logo, phrase image.Point
	order := 0
	rise := func(content layout.Widget) layout.FlexChild {
		shown := kit.EaseOut(float32(clamp01((since - time.Duration(order)*homeStagger).Seconds() / homeTime.Seconds())))
		order++

		if kit.Still() {
			shown = 1
		}

		if shown < 1 {
			gtx.Execute(op.InvalidateCmd{})
		}

		return layout.Rigid(func(gtx Context) Dimensions { return kit.Rise(gtx, shown, image.Pt(0, gtx.Dp(homeRise)), content) })
	}

	arriving := intro.former == noStep && !kit.Still()
	logoRise := rise

	if arriving {
		logoRise = func(content layout.Widget) layout.FlexChild { return layout.Rigid(content) }
	}

	gtx.Constraints = layout.Exact(size)
	layout.Center.Layout(gtx, func(gtx Context) Dimensions {
		dims := layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
			logoRise(func(gtx Context) Dimensions {
				if arriving {
					logo = mark.Size(gtx, ui.Th.Name, HomeMark)
					unlifted := intro.Lift() * (1 - block.Opening(gtx.Now.Sub(intro.openAt), size, 1, 0).Lifted)
					defer op.Affine(f32.AffineId().Offset(f32.Pt(0, unlifted))).Push(gtx.Ops).Pop()
					return mark.Paint(gtx, ui.Th.Name, HomeMark, paper(ui.Th))
				}

				progress := float32(clamp01(since.Seconds() / markTime.Seconds()))

				if kit.Still() {
					progress = 1
				}

				dims := mark.Assemble(gtx, ui.Th.Name, HomeMark, ui.Th.Text, progress, 1)
				logo = dims.Size
				return dims
			}),
			layout.Rigid(kit.Gap(homeGap)),
			rise(func(gtx Context) Dimensions {
				dims := ui.Label(gtx, style, homePhrase)
				phrase = dims.Size
				return dims
			}),
			layout.Rigid(kit.Gap(homeGap)),
			rise(func(gtx Context) Dimensions { return ui.Button(gtx, &intro.begin, kit.Primary, nil, "Get started") }),
		)
		intro.lift.Store(math.Float32bits(float32(dims.Size.Y-logo.Y) / 2))
		line := float32(phrase.Y) / phraseLines
		top := float32(size.Y-dims.Size.Y)/2 + float32(logo.Y+gtx.Dp(homeGap)) + line*(phraseLines-1)
		left := float32(size.X+intro.lastLine(gtx, style))/2 + line*phraseGap
		intro.phraseEnd = block.Shape{X: left, Y: top + line*(1-phraseHeight)/2, Width: line * phraseWidth, Height: line * phraseHeight, Radius: line * phraseRound}
		return dims
	})
}

func (intro *Intro) fadeHome(gtx Context, step int, opacity float32) {
	if step != stepHome {
		return
	}

	defer paint.PushOpacity(gtx.Ops, opacity).Pop()
	intro.home(gtx, gtx.Constraints.Max)
}

func (intro *Intro) lastLine(gtx Context, style kit.TextStyle) int {
	defer op.Record(gtx.Ops).Stop()
	gtx.Constraints.Min = image.Point{}
	style.MaxLines = 1
	return intro.app.Kit().Label(gtx, style, phraseLast).Size.X
}

func (intro *Intro) since(now time.Time) time.Duration {
	if intro.step == stepHome && intro.former == noStep {
		return now.Sub(intro.openAt) - homeAt
	}

	return now.Sub(intro.stepAt)
}

func share(elapsed, whole time.Duration) float32 {
	return float32(ease(clamp01(elapsed.Seconds() / whole.Seconds())))
}
