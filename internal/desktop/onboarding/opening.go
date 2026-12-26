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
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/common/mark"
)

const (
	HomeMark    = unit.Dp(60)
	homeSize    = unit.Sp(62)
	homeSmall   = unit.Sp(42)
	homeGap     = unit.Dp(38)
	startHeight = unit.Dp(46)
	homeRise    = unit.Dp(20)
	homeTime    = 850 * time.Millisecond
	homeAt      = block.LiftAt
	phraseAt    = 140 * time.Millisecond
	phraseTime  = 1150 * time.Millisecond
	buttonAt    = 520 * time.Millisecond

	phraseSmall = 0.45
	phraseFade  = 0.35
	phrasePitch = 0.9
	phraseLag   = 110 * time.Millisecond
	veilBands   = 12
	veilSoft    = unit.Dp(22)
)

var (
	homePhrase = [...]string{"Your servers,", "one window."}
	phraseInk  = [...]float32{0.6, 1}
)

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
	ink := intro.ink(gtx.Now)
	defer paint.PushOpacity(gtx.Ops, moment.Opacity).Pop()
	window := clip.UniformRRect(area, corner).Push(gtx.Ops)
	intro.drawCloth(gtx)
	window.Pop()
	kit.Border(gtx, area, corner, gtx.Metric.PxPerDp, kit.Fade(ink, moment.Rim))

	logo := layout.FPt(mark.Size(gtx, intro.app.Kit().Th.Name, HomeMark))
	middle := layout.FPt(size).Div(2).Sub(f32.Pt(0, intro.Lift()*moment.Lifted))
	defer op.Affine(f32.AffineId().Scale(logo.Div(2), f32.Pt(moment.Mark, moment.Mark)).Offset(middle.Sub(logo.Div(2)))).Push(gtx.Ops).Pop()
	mark.Paint(gtx, intro.app.Kit().Th.Name, HomeMark, ink)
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

func (intro *Intro) home(gtx Context, size image.Point) Dimensions {
	ui := intro.app.Kit()
	arriving := intro.passage.former == noStep && !kit.Still()
	phraseSize := homeSize

	if size.X < gtx.Dp(wideWindow) {
		phraseSize = homeSmall
	}

	style := kit.TextStyle{Size: phraseSize, Weight: font.SemiBold, MaxLines: 1}
	logo, button := mark.Size(gtx, ui.Th.Name, HomeMark), intro.startSize(gtx)
	gtx.Constraints = layout.Constraints{Max: size}
	macro := op.Record(gtx.Ops)
	phrase := intro.phrase(gtx, style, intro.since(gtx.Now), arriving).Size
	drawn := macro.Stop()
	gap := gtx.Dp(homeGap)
	height := logo.Y + phrase.Y + button.Y + 2*gap
	top := (size.Y - height) / 2
	intro.lift.Store(math.Float32bits(float32(height-logo.Y) / 2))
	intro.corner.home = image.Rectangle{Max: logo}.Add(image.Pt((size.X-logo.X)/2, top))
	intro.forward.home = image.Rectangle{Max: button}.Add(image.Pt((size.X-button.X)/2, top+height-button.Y))

	if intro.corner.flight.Value(gtx.Now) <= 0 {
		up := intro.unlifted(gtx)

		if !arriving {
			up = 0
		}

		place := layout.FPt(intro.corner.home.Min).Add(f32.Pt(0, up))
		moved := op.Affine(f32.AffineId().Offset(place)).Push(gtx.Ops)
		mark.Paint(gtx, ui.Th.Name, HomeMark, intro.ink(gtx.Now))
		moved.Pop()
	}

	placed := op.Offset(image.Pt((size.X-phrase.X)/2, top+logo.Y+gap)).Push(gtx.Ops)
	drawn.Add(gtx.Ops)
	placed.Pop()
	return Dimensions{Size: size}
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
		style.Color = kit.Fade(intro.ink(gtx.Now), phraseInk[index])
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

		unveil(gtx, area, draw)
	}

	return Dimensions{Size: whole}
}

func unveil(gtx Context, area image.Rectangle, draw func()) {
	soft := gtx.Dp(veilSoft)
	part := func(from, to int, opacity float32) {
		defer clip.Rect(image.Rect(area.Min.X, area.Min.Y+from, area.Max.X, area.Min.Y+to)).Push(gtx.Ops).Pop()
		defer paint.PushOpacity(gtx.Ops, opacity).Pop()
		draw()
	}

	for band := range veilBands {
		part(band*soft/veilBands, (band+1)*soft/veilBands, (float32(band)+0.5)/veilBands)
	}

	part(soft, area.Dy(), 1)
}
