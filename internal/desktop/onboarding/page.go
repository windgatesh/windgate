package onboarding

import (
	"image"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"
)

const (
	pageWidth  = 1560
	pageHeight = 1000
	pageMost   = 1.4
	smallLeast = 0.82
	smallMost  = 1.1

	sideMargin = 96
	footCenter = 110
	headCenter = 150
	headLeast  = unit.Dp(94)
	wideWindow = unit.Dp(1000)
)

type page struct {
	size         image.Point
	giant, small float32
	left, right  float32
	head, foot   float32
}

func pageOf(gtx Context, size image.Point) page {
	scale := gtx.Metric.PxPerDp
	zoom := min(float32(size.X)/scale/pageWidth, float32(size.Y)/scale/pageHeight, pageMost)
	page := page{size: size, giant: zoom * scale, small: min(max(zoom, smallLeast), smallMost) * scale}
	page.left = sideMargin * page.giant
	page.right = float32(size.X) - page.left
	page.head = max(headCenter*page.giant, float32(gtx.Dp(headLeast)))
	page.foot = float32(size.Y) - footCenter*page.small
	return page
}

func (page page) center() float32 {
	return float32(page.size.Y) / 2
}

func (page page) room() float32 {
	return page.right - page.left
}

func (page page) sp(gtx Context, size float32) unit.Sp {
	return unit.Sp(size * page.small / gtx.Metric.PxPerSp)
}

func clamp01(progress float64) float64 {
	return min(max(progress, 0), 1)
}

func mix(from, to, share float32) float32 {
	return from + (to-from)*share
}

func fadeIn(gtx Context, opacity float32, draw func()) {
	if opacity <= 0 {
		return
	}

	if opacity < 1 {
		defer paint.PushOpacity(gtx.Ops, opacity).Pop()
	}

	draw()
}

func slide(gtx Context, opacity, down float32, content layout.Widget) Dimensions {
	defer paint.PushOpacity(gtx.Ops, min(max(opacity, 0), 1)).Pop()
	defer op.Affine(f32.AffineId().Offset(f32.Pt(0, down))).Push(gtx.Ops).Pop()
	return content(gtx)
}
