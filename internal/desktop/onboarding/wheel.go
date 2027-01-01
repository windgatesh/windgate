package onboarding

import (
	"image"
	"image/color"
	"time"

	"gioui.org/f32"
	"gioui.org/op"

	"github.com/windgatesh/windgate/internal/common/kit"
)

const (
	wheelTime  = 700 * time.Millisecond
	wheelRow   = 168
	wheelText  = 128
	wheelMono  = 124
	wheelReach = 3

	nearInk   = 0.26
	farInk    = 0.10
	hoverInk  = 0.62
	nearScale = 0.88
	farScale  = 0.78

	hoverKey  uint8 = 100
	chosenKey uint8 = 101
)

type wheel struct {
	at    int
	glide kit.Anim
	rows  [16]bool
}

type spoke struct {
	index int
	place f32.Point
	ink   color.NRGBA
	near  float32
}

func along(first, second, third, fourth, away float32) float32 {
	switch {
	case away <= 1:
		return mix(first, second, away)
	case away <= 2:
		return mix(second, third, away-1)
	}

	return mix(third, fourth, min(away-2, 1))
}

func (intro *Intro) roll(gtx Context, wheel *wheel, count int, trailing bool, ink color.NRGBA, live bool, pick func(index int), draw func(gtx Context, spoke spoke) (width float32)) {
	spot := wheel.glide.Animate(gtx, float32(wheel.at), wheelTime)
	page := intro.page

	for index := range count {
		distance := float32(index) - spot
		away := max(distance, -distance)
		hover := intro.lit(gtx, &wheel.rows[index], hoverKey, live && index != wheel.at && intro.stage.hovers(&wheel.rows[index]))

		if away >= wheelReach {
			continue
		}

		far := float32(0)

		if trailing && distance > 0 {
			far = farInk
		}

		opacity := along(1, nearInk, far, 0, away)
		opacity = mix(opacity, max(opacity, hoverInk), hover)
		scale := along(1, nearScale, farScale, farScale, away)
		center := page.center() + distance*wheelRow*page.giant

		if opacity <= 0 {
			continue
		}

		scaled := op.Affine(f32.AffineId().Scale(f32.Point{}, f32.Pt(scale, scale)).Offset(f32.Pt(page.left, center))).Push(gtx.Ops)
		width := draw(gtx, spoke{index: index, ink: kit.Fade(ink, opacity), near: 1 - min(away, 1)})
		scaled.Pop()

		if index == wheel.at || away > 2 {
			continue
		}

		half := wheelRow * page.giant / 2
		area := image.Rect(int(page.left), int(center-half), int(page.left+width*scale), int(center+half))
		intro.stage.offer(live, target{area: area, owner: &wheel.rows[index], act: func(Context, float32) { pick(index) }})
	}
}
