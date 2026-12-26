package onboarding

import (
	"fmt"
	"image"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"

	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/common/theme"
)

const (
	cardWidth  = 300
	cardHeight = 226
	dotRoom    = 200
	dotStep    = 14
	dotSize    = 7
	arcControl = 0.5523

	lockWidth   = 40
	lockHeight  = 29
	lockTop     = 28
	shackleOut  = 13
	shackleIn   = 8.5
	shackleRise = 8
	shackleOpen = 5
)

type vaultCard struct {
	shut, typed, matched kit.Anim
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

func (intro *Intro) vaultStatus() string {
	length, repeated := intro.password.Len(), intro.confirm.Len()

	switch {
	case intro.secured():
		return "Protected"
	case length == 0:
		return "No password yet"
	case length < minPassword:
		return fmt.Sprintf("%d more to go", minPassword-length)
	case repeated == 0:
		return "Now repeat it"
	case intro.matching() < repeated:
		return "They don't match"
	}

	return "Keep going"
}

func (intro *Intro) vaultCard(gtx Context, stage stage, size image.Point) {
	ui := intro.app.Kit()
	th := ui.Th
	card := &intro.card
	shut := card.shut.Animate(gtx, kit.B2F(intro.secured()), kit.Slow)
	typed := card.typed.Animate(gtx, float32(intro.password.Len()), kit.Normal)
	matched := card.matched.Animate(gtx, float32(intro.matching()), kit.Normal)

	padlock(gtx, stage, float32(size.X)/2, shut, theme.Solid(th.Text), theme.Solid(th.Window))
	intro.cardText(gtx, stage, size, 88, kit.TextStyle{Size: stageText(gtx, stage, 17), Weight: font.SemiBold}, "Your vault")
	intro.cardText(gtx, stage, size, 114, kit.TextStyle{Size: stageText(gtx, stage, 13), Color: th.TextMuted}, intro.vaultStatus())

	margin := stage.size(32)
	field := image.Rect(margin, stage.size(152), size.X-margin, stage.size(194))
	kit.RRect(gtx, field, stage.size(10), th.Field)
	kit.Border(gtx, field, stage.size(10), 1, kit.Lerp(th.FieldLine, th.Text, shut))
	count := max(intro.password.Len(), int(typed+0.999))
	step := min(float32(dotStep), dotRoom/float32(max(count, 1)))
	left := float32(cardWidth)/2 - step*max(typed-1, 0)/2

	for index := range count {
		shown := min(max(typed-float32(index), 0), 1)
		sure := min(max(matched-float32(index), 0), 1)
		side := float32(stage.size(dotSize)) * shown
		center := f32.Pt((left+float32(index)*step)*stage.unit, float32(field.Min.Y+field.Max.Y)/2)
		dot := image.Rect(int(center.X-side/2+0.5), int(center.Y-side/2+0.5), int(center.X+side/2+0.5), int(center.Y+side/2+0.5))
		kit.RRect(gtx, dot, dot.Dx()/2, kit.Fade(th.Text, 0.35+0.65*max(sure, shut)))
	}
}

func (intro *Intro) cardText(gtx Context, stage stage, size image.Point, top float32, style kit.TextStyle, value string) {
	defer op.Offset(image.Pt(0, stage.size(top))).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Constraints{Min: image.Pt(size.X, 0), Max: size}
	style.Align = text.Middle
	intro.app.Kit().Label(gtx, style, value)
}

func padlock(gtx Context, stage stage, center, shut float32, ink, hole tintColor) {
	top := float32(lockTop + shackleOut + shackleRise)
	defer op.Affine(f32.AffineId().Scale(f32.Point{}, f32.Pt(stage.unit, stage.unit)).Offset(f32.Pt(center, top*stage.unit))).Push(gtx.Ops).Pop()

	lift := shackleOpen * (1 - shut)
	arch := float32(-shackleRise) - lift
	right := arch + 7 + (float32(3)-arch-7)*shut
	outer, inner := float32(shackleOut), float32(shackleIn)
	var path clip.Path
	path.Begin(gtx.Ops)
	path.MoveTo(f32.Pt(-outer, 3))
	path.LineTo(f32.Pt(-outer, arch))
	path.CubeTo(f32.Pt(-outer, arch-outer*arcControl), f32.Pt(-outer*arcControl, arch-outer), f32.Pt(0, arch-outer))
	path.CubeTo(f32.Pt(outer*arcControl, arch-outer), f32.Pt(outer, arch-outer*arcControl), f32.Pt(outer, arch))
	path.LineTo(f32.Pt(outer, right))
	path.LineTo(f32.Pt(inner, right))
	path.LineTo(f32.Pt(inner, arch))
	path.CubeTo(f32.Pt(inner, arch-inner*arcControl), f32.Pt(inner*arcControl, arch-inner), f32.Pt(0, arch-inner))
	path.CubeTo(f32.Pt(-inner*arcControl, arch-inner), f32.Pt(-inner, arch-inner*arcControl), f32.Pt(-inner, arch))
	path.LineTo(f32.Pt(-inner, 3))
	path.Close()
	paint.FillShape(gtx.Ops, ink, clip.Outline{Path: path.End()}.Op())
	kit.RRect(gtx, image.Rect(-lockWidth/2, 0, lockWidth/2, lockHeight), 8, ink)
	kit.RRect(gtx, image.Rect(-2, 10, 2, 19), 2, hole)
}
