package onboarding

import (
	"image"
	"time"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/windgatesh/windgate/internal/common/block"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/common/mark"
)

const (
	homePhrase  = "Your servers,\none window."
	homeMark    = unit.Dp(60)
	homeSize    = unit.Sp(50)
	homeSmall   = unit.Sp(34)
	homeGap     = unit.Dp(34)
	homeRise    = unit.Dp(20)
	homeStagger = 90 * time.Millisecond
	homeTime    = 850 * time.Millisecond
	homeAt      = block.Length - 260*time.Millisecond
	homeRested  = time.Minute
	markTime    = 900 * time.Millisecond
	homeShare   = 0.9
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

	shape, opacity := block.Opening(elapsed, gtx.Constraints.Max, gtx.Metric.PxPerDp, 0)
	shape.Draw(gtx, kit.Fade(paper(intro.app.Kit().Th), opacity))

	if intro.finishArrival != nil {
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(hiddenFrame)})
		return true
	}

	gtx.Execute(op.InvalidateCmd{})
	return true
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
	since := gtx.Now.Sub(intro.stepAt)

	switch {
	case intro.step != stepHome:
		since = homeRested
	case intro.former == noStep:
		since = gtx.Now.Sub(intro.openAt) - homeAt
	}

	phraseSize := homeSize

	if size.X < gtx.Dp(wideWindow) {
		phraseSize = homeSmall
	}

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

	gtx.Constraints = layout.Exact(size)
	layout.Center.Layout(gtx, func(gtx Context) Dimensions {
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
			rise(func(gtx Context) Dimensions {
				progress := float32(clamp01(since.Seconds() / markTime.Seconds()))

				if kit.Still() {
					progress = 1
				}

				return mark.Assemble(gtx, ui.Th.Name, homeMark, ui.Th.Text, progress, 1)
			}),
			layout.Rigid(kit.Gap(homeGap)),
			rise(func(gtx Context) Dimensions {
				return ui.Label(gtx, kit.TextStyle{Size: phraseSize, Weight: font.SemiBold, Align: text.Middle, MaxLines: 2}, homePhrase)
			}),
			layout.Rigid(kit.Gap(homeGap)),
			rise(func(gtx Context) Dimensions { return ui.Button(gtx, &intro.begin, kit.Primary, nil, "Get started") }),
		)
	})
}

func share(elapsed, whole time.Duration) float32 {
	return float32(ease(clamp01(elapsed.Seconds() / whole.Seconds())))
}
