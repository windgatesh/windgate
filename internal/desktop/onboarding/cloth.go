package onboarding

import (
	"time"

	"github.com/windgatesh/windgate/internal/common/block"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/common/silk"
	"github.com/windgatesh/windgate/internal/common/theme"
)

const (
	clothIn    = 2600 * time.Millisecond
	clothMove  = 1400 * time.Millisecond
	sweepBrisk = 0.6
)

type cloth struct {
	silk        silk.Silk
	low, travel kit.Anim
}

func clothLook(th *theme.Theme, elapsed time.Duration) silk.Look {
	left := float32(1 - clamp01((elapsed-block.GrowAt).Seconds()/clothIn.Seconds()))
	return silk.Look{Dye: tonesOf(th).dye, Open: 1 - left*left, Strength: 1}
}

func (intro *Intro) drawCloth(gtx Context) {
	elapsed := gtx.Now.Sub(intro.openAt)
	look := clothLook(intro.app.Kit().Th, elapsed)

	if kit.Still() {
		look.Open = 1
	}

	if progress, running := intro.sweeping(gtx.Now); running {
		look.Former, look.Swept = intro.sweep.former.dye, progress*(1+sweepBrisk-sweepBrisk*progress)
	}

	look.Low = intro.cloth.low.Animate(gtx, kit.B2F(intro.step != stepHome), clothMove)
	look.Travel = intro.cloth.travel.Animate(gtx, float32(intro.step), clothMove)
	look.Glass = intro.glass.shown
	look.Strength = 1 - intro.grown(gtx.Now)
	intro.cloth.silk.Layout(gtx, look, elapsed)
}
