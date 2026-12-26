package onboarding

import (
	"image"
	"image/color"
	"time"

	"gioui.org/op"
	"gioui.org/op/clip"

	"github.com/windgatesh/windgate/internal/common/block"
	"github.com/windgatesh/windgate/internal/common/fonts"
	"github.com/windgatesh/windgate/internal/common/kit"
)

const (
	letterTime = 420 * time.Millisecond
	letterStep = 11 * time.Millisecond
	letterRow  = 3
	letterLast = 90
	letterEnd  = letterTime + letterLast*letterStep
)

type letters struct {
	former, family string
	at             time.Time
}

func (intro *Intro) turnLetters(now time.Time) {
	letters := &intro.letters
	family := fonts.TerminalFonts[intro.termFont.Value]

	if letters.family == "" {
		letters.family = family
	}

	if family != letters.family {
		letters.former, letters.family, letters.at = letters.family, family, now
	}
}

func (intro *Intro) turning(now time.Time) bool {
	return intro.letters.former != "" && now.Sub(intro.letters.at) < letterEnd && !kit.Still()
}

func (intro *Intro) rollLetters(gtx Context, column, row int, tint color.NRGBA, value string) (width float32) {
	gtx.Execute(op.InvalidateCmd{})
	letters := &intro.letters
	cell := func(family string) float32 {
		return float32(measure(gtx, func(gtx Context) Dimensions { return intro.inFont(gtx, family, termSize, tint, "0") }).Size.X)
	}
	former, next := cell(letters.former), cell(letters.family)
	height := box(0, 0, 0, termLine).Dy()
	elapsed := gtx.Now.Sub(letters.at)

	for index, letter := range []rune(value) {
		order := time.Duration(min(column+index+row*letterRow, letterLast))
		turned := block.Glide(float32(clamp01((elapsed - order*letterStep).Seconds() / letterTime.Seconds())))
		advance := former + (next-former)*turned
		intro.rollLetter(gtx, image.Rect(int(width), 0, int(width+advance)+1, height), turned, tint, string(letter))
		width += advance
	}

	return width
}

func (intro *Intro) rollLetter(gtx Context, area image.Rectangle, turned float32, tint color.NRGBA, letter string) {
	defer clip.Rect(area).Push(gtx.Ops).Pop()
	draw := func(family string, shown, down float32) {
		if shown <= 0 {
			return
		}

		defer op.Offset(image.Pt(area.Min.X, int(down*float32(area.Dy())))).Push(gtx.Ops).Pop()
		intro.inFont(gtx, family, termSize, kit.Fade(tint, shown), letter)
	}
	draw(intro.letters.former, 1-turned, -turned)
	draw(intro.letters.family, turned, 1-turned)
}
