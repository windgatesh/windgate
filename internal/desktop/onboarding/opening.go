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
	"gioui.org/unit"

	"github.com/windgatesh/windgate/internal/common/block"
	"github.com/windgatesh/windgate/internal/common/icons"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/common/mark"
)

const (
	HomeMark    = unit.Dp(60)
	homeSize    = unit.Sp(62)
	homeSmall   = unit.Sp(42)
	homeGap     = unit.Dp(38)
	startHeight = unit.Dp(46)
	startSize   = unit.Sp(16)
	startPress  = 0.05
	homeRise    = unit.Dp(20)
	homeStagger = 90 * time.Millisecond
	homeTime    = 850 * time.Millisecond
	homeAt      = block.LiftAt
	homeRested  = time.Minute
	phraseAt    = 140 * time.Millisecond
	phraseTime  = 1150 * time.Millisecond
	buttonAt    = 520 * time.Millisecond
	markTime    = 900 * time.Millisecond

	phraseSmall = 0.45
	phraseFade  = 0.35
	phrasePitch = 0.9
	phraseLag   = 110 * time.Millisecond
)

var (
	homePhrase = [...]string{"Your servers,", "one window."}
	phraseInk  = [...]float32{0.6, 1}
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

	style := kit.TextStyle{Size: phraseSize, Weight: font.SemiBold, MaxLines: 1}
	var logo image.Point
	order := 0
	arriving := intro.step == stepHome && intro.former == noStep && !kit.Still()
	rise := func(content layout.Widget) layout.FlexChild {
		wait := time.Duration(0)

		if arriving {
			wait = buttonAt
		}

		shown := block.Glide(float32(clamp01((since - wait - time.Duration(order)*homeStagger).Seconds() / homeTime.Seconds())))
		order++

		if kit.Still() {
			shown = 1
		}

		if shown < 1 {
			gtx.Execute(op.InvalidateCmd{})
		}

		return layout.Rigid(func(gtx Context) Dimensions { return slide(gtx, shown, float32(gtx.Dp(homeRise))*(1-shown), content) })
	}

	logoRise, phraseRise := rise, rise

	if arriving {
		logoRise = func(content layout.Widget) layout.FlexChild { return layout.Rigid(content) }
		phraseRise = logoRise
	}

	gtx.Constraints = layout.Exact(size)
	layout.Center.Layout(gtx, func(gtx Context) Dimensions {
		dims := layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
			logoRise(func(gtx Context) Dimensions {
				if arriving {
					logo = mark.Size(gtx, ui.Th.Name, HomeMark)
					defer op.Affine(f32.AffineId().Offset(f32.Pt(0, intro.unlifted(gtx)))).Push(gtx.Ops).Pop()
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
			phraseRise(func(gtx Context) Dimensions { return intro.phrase(gtx, style, since, arriving) }),
			layout.Rigid(kit.Gap(homeGap)),
			rise(func(gtx Context) Dimensions { return intro.startButton(gtx) }),
		)
		intro.lift.Store(math.Float32bits(float32(dims.Size.Y-logo.Y) / 2))
		return dims
	})
}

func (intro *Intro) fadeHome(gtx Context, step int, opacity float32) {
	if step != stepHome {
		return
	}

	up := -float32(gtx.Dp(homeRise)) * (1 - opacity)
	slide(gtx, opacity, up, func(gtx Context) Dimensions {
		intro.home(gtx, gtx.Constraints.Max)
		return Dimensions{Size: gtx.Constraints.Max}
	})
}

func (intro *Intro) unlifted(gtx Context) float32 {
	return intro.Lift() * (1 - block.Opening(gtx.Now.Sub(intro.openAt), gtx.Constraints.Max, 1, 0).Lifted)
}

func (intro *Intro) phrase(gtx Context, style kit.TextStyle, since time.Duration, arriving bool) Dimensions {
	gtx.Constraints.Min = image.Point{}
	var calls [len(homePhrase)]op.CallOp
	var sizes [len(homePhrase)]image.Point
	var whole image.Point

	for index, line := range homePhrase {
		style.Color = kit.Fade(intro.app.Kit().Th.Text, phraseInk[index])
		macro := op.Record(gtx.Ops)
		sizes[index] = intro.app.Kit().Label(gtx, style, line).Size
		calls[index] = macro.Stop()
		whole = image.Pt(max(whole.X, sizes[index].X), whole.Y+int(float32(sizes[index].Y)*phrasePitch))
	}

	gap := gtx.Dp(homeGap)
	area := image.Rect(-whole.X, int(intro.unlifted(gtx))-gap, 2*whole.X, 3*whole.Y)
	top := 0

	for index, call := range calls {
		size := sizes[index]
		place := f32.Pt(float32(whole.X-size.X)/2, float32(top)-float32(size.Y)*(1-phrasePitch)/2)
		top += int(float32(size.Y) * phrasePitch)
		shown := float32(1)

		if arriving {
			lag := phraseAt + time.Duration(len(homePhrase)-1-index)*phraseLag
			shown = glided(gtx, since-lag, phraseTime)
		}

		if shown <= 0 {
			continue
		}

		scale := phraseSmall + (1-phraseSmall)*shown
		hidden := place.Y + float32(size.Y)*phraseSmall + float32(gap)
		draw := func() {
			moved := f32.AffineId().Scale(f32.Pt(float32(size.X)/2, 0), f32.Pt(scale, scale)).Offset(place.Sub(f32.Pt(0, hidden*(1-shown))))
			defer op.Affine(moved).Push(gtx.Ops).Pop()
			defer paint.PushOpacity(gtx.Ops, min(shown/phraseFade, 1)).Pop()
			call.Add(gtx.Ops)
		}

		if shown >= 1 {
			draw()
			continue
		}

		unveil(gtx, area, false, draw)
	}

	return Dimensions{Size: whole}
}

func (intro *Intro) startButton(gtx Context) Dimensions {
	ui := intro.app.Kit()
	th := ui.Th
	click := &intro.begin
	hover := ui.Hover(gtx, kit.Key(click, cardKey), click.Hovered())
	pressed := ui.Animated(gtx, kit.Key(click, cardKey+1), kit.B2F(click.Pressed()), kit.Fast)

	return click.Layout(gtx, func(gtx Context) Dimensions {
		macro := op.Record(gtx.Ops)
		gtx.Constraints.Min = image.Pt(0, gtx.Dp(startHeight))
		dims := layout.Inset{Left: 24, Right: 20}.Layout(gtx, func(gtx Context) Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx Context) Dimensions {
					return ui.Label(gtx, kit.TextStyle{Size: startSize, Weight: font.SemiBold, Color: th.OnAccent}, "Get started")
				}),
				layout.Rigid(kit.Gap(10)),
				layout.Rigid(func(gtx Context) Dimensions {
					defer op.Affine(f32.AffineId().Offset(f32.Pt(float32(gtx.Dp(arrowReach))*hover, 0))).Push(gtx.Ops).Pop()
					return icons.ArrowRight.Layout(gtx, 18, th.OnAccent)
				}),
			)
		})
		content := macro.Stop()
		scale := 1 - startPress*pressed
		defer op.Affine(f32.AffineId().Scale(layout.FPt(dims.Size).Div(2), f32.Pt(scale, scale))).Push(gtx.Ops).Pop()
		kit.RRect(gtx, image.Rectangle{Max: dims.Size}, dims.Size.Y/2, kit.Lerp(th.Accent, th.AccentHover, hover))
		content.Add(gtx.Ops)
		kit.Cursor(gtx, dims.Size, pointer.CursorPointer)
		return dims
	})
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
