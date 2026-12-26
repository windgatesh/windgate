package onboarding

import (
	"image"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"

	"github.com/windgatesh/windgate/internal/common/block"
	"github.com/windgatesh/windgate/internal/common/icons"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/common/mark"
	"github.com/windgatesh/windgate/internal/common/theme"
)

const (
	lockLogoTop  = 188
	lockLogoSize = 32
	lockTitleTop = 240
	lockLeft     = 272
	lockWidth    = 296
	lockFieldTop = 288
	lockButton   = 334
	lockRow      = 36
	lockRound    = 4

	dotsLeft = lockLeft + 38
	dotsRoom = lockWidth - 56
	dotStep  = 10
	dotSize  = 5
	dotFaint = 0.4
	idleKey  = 0.3
)

type lockView struct {
	shut, typed, matched kit.Anim
	caret                float32
}

func (intro *Intro) secured() bool {
	password := intro.password.Text()
	return intro.app.Vault().HasPassword() || (len([]rune(password)) >= minPassword && password == intro.confirm.Text())
}

func (intro *Intro) matching() int {
	first, second := []rune(intro.password.Text()), []rune(intro.confirm.Text())
	count := 0

	for count < min(len(first), len(second)) && first[count] == second[count] {
		count++
	}

	return count
}

func (intro *Intro) lockScreen(gtx Context, th *theme.Theme) {
	corner := box(0, 0, lockRound, 0).Dx()
	kit.Rect(gtx, box(0, 0, replicaWidth*2, replicaHeight*2), theme.Solid(th.Window))

	size := mark.Size(gtx, th.Name, lockLogoSize)
	logo := op.Offset(box(replicaWidth/2, lockLogoTop, 0, 0).Min.Sub(image.Pt(size.X/2, 0))).Push(gtx.Ops)
	mark.Layout(gtx, th.Name, lockLogoSize)
	logo.Pop()
	intro.middle(gtx, lockTitleTop, kit.TextStyle{Size: th.TextSizeLarge + 1, Weight: font.SemiBold}, "Windgate is locked")

	field := box(lockLeft, lockFieldTop, lockWidth, lockRow)
	kit.RRect(gtx, field, corner, th.Field)
	kit.Border(gtx, field, corner, replicaDetail, th.TextFaint)
	icon(gtx, icons.Lock, lockLeft+12, lockFieldTop+10, 16, th.TextMuted)
	intro.dots(gtx, th)

	shut := intro.lock.shut.Animate(gtx, kit.B2F(intro.secured()), kit.Slow)
	kit.RRect(gtx, box(lockLeft, lockButton, lockWidth, lockRow), corner, kit.Fade(th.Accent, idleKey+(1-idleKey)*shut))
	intro.middle(gtx, lockButton+8, kit.TextStyle{Color: th.OnAccent, Weight: font.Medium}, "Unlock")
}

func (intro *Intro) middle(gtx Context, top float32, style kit.TextStyle, value string) {
	defer op.Offset(box(0, top, 0, 0).Min).Push(gtx.Ops).Pop()
	width := box(0, 0, replicaWidth, 0).Dx()
	gtx.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, unbounded.Max.Y)}
	style.Align = text.Middle
	intro.app.Kit().Label(gtx, style, value)
}

func (intro *Intro) dots(gtx Context, th *theme.Theme) {
	view := &intro.lock
	typed := view.typed.Animate(gtx, float32(intro.password.Len()), kit.Fast)
	matched := view.matched.Animate(gtx, float32(intro.matching()), kit.Fast)
	count := max(intro.password.Len(), int(typed+0.999))
	step := min(float32(dotStep), dotsRoom/float32(max(count, 1)))
	view.caret = dotsLeft + typed*step

	if count == 0 {
		intro.words(gtx, dotsLeft+4, lockFieldTop+9, kit.TextStyle{Color: th.TextFaint}, "Master password")
		return
	}

	for index := range count {
		shown := min(max(typed-float32(index), 0), 1)
		sure := min(max(matched-float32(index), 0), 1)
		side := dotSize * shown
		dot := box(dotsLeft+float32(index)*step+(dotStep-side)/2-2, lockFieldTop+(lockRow-side)/2, side, side)
		kit.RRect(gtx, dot, dot.Dx()/2, kit.Fade(th.Text, dotFaint+(1-dotFaint)*sure))
	}
}

func (intro *Intro) lockCaret() block.Shape {
	replica := &intro.replica
	scale := replica.scale()
	at := replica.place(intro.lock.caret, lockFieldTop+9)
	return block.Around(at.Add(f32.Pt(0, 9*scale)), max(1.5*scale, 1), 18*scale, 0)
}
