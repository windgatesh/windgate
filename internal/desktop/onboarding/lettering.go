package onboarding

import (
	"image/color"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"golang.org/x/image/math/fixed"
)

const (
	giantFace     = "Geist"
	giantTracking = -0.045
	monoTracking  = -0.06
	baseline      = 0.355
	boundless     = 1 << 20
	fixedUnit     = 64
)

type hand struct {
	shaper         *text.Shaper
	face           font.Font
	size, tracking float32
}

type letter struct {
	glyph       text.Glyph
	left, right float32
	rune        int
}

func (intro *Intro) giant(size float32) hand {
	return hand{
		shaper:   intro.app.Kit().Shaper,
		face:     font.Font{Typeface: giantFace, Weight: font.SemiBold},
		size:     size * intro.page.giant,
		tracking: giantTracking,
	}
}

func (hand hand) spell(value string) (letters []letter, width float32) {
	hand.shaper.LayoutString(text.Parameters{Font: hand.face, PxPerEm: fixed.Int26_6(hand.size * fixedUnit), MaxWidth: boundless}, value)
	cluster, runes := 0, 0

	for {
		glyph, ok := hand.shaper.NextGlyph()

		if !ok {
			return letters, width
		}

		left := float32(glyph.X)/fixedUnit + float32(cluster)*hand.tracking*hand.size
		width = left + float32(glyph.Advance)/fixedUnit + hand.tracking*hand.size
		letters = append(letters, letter{glyph: glyph, left: left, right: width, rune: runes})

		if glyph.Flags&text.FlagClusterBreak != 0 {
			cluster++
			runes += int(glyph.Runes)
		}
	}
}

func (hand hand) paint(gtx Context, letter letter, place f32.Point, tint color.NRGBA) {
	if tint.A == 0 {
		return
	}

	defer op.Affine(f32.AffineId().Offset(place)).Push(gtx.Ops).Pop()
	outline := clip.Outline{Path: hand.shaper.Shape([]text.Glyph{letter.glyph})}.Op()
	paint.FillShape(gtx.Ops, soft(tint), outline)
}

func (hand hand) write(gtx Context, value string, place f32.Point, tint color.NRGBA) (width float32) {
	letters, width := hand.spell(value)

	for _, letter := range letters {
		hand.paint(gtx, letter, f32.Pt(place.X+letter.left, place.Y+baseline*hand.size), tint)
	}

	return width
}

func (hand hand) fitted(value string, room float32) hand {
	if _, width := hand.spell(value); width > room && room > 0 {
		hand.size *= room / width
	}

	return hand
}

func caretPlace(letters []letter, width float32, rune int) float32 {
	for _, letter := range letters {
		if letter.rune >= rune {
			return letter.left
		}
	}

	return width
}

func caretRune(letters []letter, count int, across float32) int {
	for _, letter := range letters {
		if across < (letter.left+letter.right)/2 {
			return letter.rune
		}
	}

	return count
}
