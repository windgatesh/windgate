package kit

import (
	"image"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/windgatesh/windgate/internal/common/theme"
)

const (
	problemPadX  = unit.Dp(8)
	problemPadY  = unit.Dp(3)
	problemArrow = unit.Dp(4)
	problemTail  = unit.Dp(18)
	problemTint  = 0.22
	problemLine  = 0.55
	problemRoom  = unit.Dp(200)
	problemRows  = 2
)

func (ui *Kit) ProblemTip(gtx Context, owner any, field image.Point, problem string) {
	shown := ui.Animated(gtx, Key(owner, keyProblem), B2F(problem != ""), Normal)

	if problem == "" || shown <= 0 {
		return
	}

	th := ui.Th
	base := th.Popup

	if th.Chrome.Glass {
		base = th.GlassRaised
	}

	fill := theme.Solid(Lerp(base, th.Danger, problemTint))
	gtx.Constraints = layout.Constraints{Max: image.Pt(max(field.X, gtx.Dp(problemRoom)), gtx.Dp(tooltipMaxHeight))}
	macro := op.Record(gtx.Ops)
	text := PadXY(problemPadX, problemPadY, func(gtx Context) Dimensions {
		return ui.Label(gtx, TextStyle{Size: th.TextSizeSmall, MaxLines: problemRows}, problem)
	})(gtx)
	call := macro.Stop()

	arrow, tail := float32(gtx.Dp(problemArrow)), float32(text.Size.X-gtx.Dp(problemTail))
	bottom := float32(text.Size.Y)
	rise := int(float32(gtx.Dp(tooltipSlide)) * (1 - shown))
	defer paint.PushOpacity(gtx.Ops, shown).Pop()
	defer op.Offset(image.Pt(field.X-text.Size.X, rise-text.Size.Y-gtx.Dp(problemArrow))).Push(gtx.Ops).Pop()

	box := image.Rectangle{Max: text.Size}
	RRect(gtx, box, gtx.Dp(th.RadiusSmall), fill)
	Border(gtx, box, gtx.Dp(th.RadiusSmall), 1, Lerp(fill, th.Danger, problemLine))

	var tip clip.Path
	tip.Begin(gtx.Ops)
	tip.MoveTo(f32.Pt(tail-arrow, bottom-1))
	tip.LineTo(f32.Pt(tail, bottom+arrow))
	tip.LineTo(f32.Pt(tail+arrow, bottom-1))
	tip.Close()
	paint.FillShape(gtx.Ops, fill, clip.Outline{Path: tip.End()}.Op())
	call.Add(gtx.Ops)
}
