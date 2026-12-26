package onboarding

import (
	"time"

	"github.com/windgatesh/windgate/internal/common/block"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/common/silk"
	"github.com/windgatesh/windgate/internal/common/theme"
)

const (
	clothIn  = 2600 * time.Millisecond
	clothOut = 800 * time.Millisecond
)

type cloth struct {
	silk silk.Silk
	gone kit.Anim
}

func clothLook(th *theme.Theme, elapsed time.Duration) silk.Look {
	left := float32(1 - clamp01((elapsed-block.GrowAt).Seconds()/clothIn.Seconds()))

	return silk.Look{
		Base:     theme.Solid(th.Window),
		Open:     1 - left*left,
		Strength: 1,
	}
}

func (intro *Intro) drawCloth(gtx Context) {
	elapsed := gtx.Now.Sub(intro.openAt)
	look := clothLook(intro.normal, elapsed)

	if kit.Still() {
		look.Open = 1
	}

	look.Gone = intro.cloth.gone.Animate(gtx, kit.B2F(intro.step != stepHome), clothOut)
	look.Strength = 1 - intro.grown(gtx.Now)
	intro.cloth.silk.Layout(gtx, look, elapsed)
}
