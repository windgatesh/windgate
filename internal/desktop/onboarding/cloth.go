package onboarding

import (
	"time"

	"gioui.org/op/paint"

	"github.com/windgatesh/windgate/internal/common/block"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/common/silk"
	"github.com/windgatesh/windgate/internal/common/theme"
)

const (
	clothIn    = 1800 * time.Millisecond
	clothSlide = 2 * block.MoveTime
	clothShift = 0.22
	clothHome  = 1
	clothSteps = 0.5
	clothDone  = 0.7

	clothMiddle = 0.5
)

type cloth struct {
	silk         silk.Silk
	shown, moved kit.Anim
	calm         kit.Anim
}

func clothArrived(elapsed time.Duration) float32 {
	return share(elapsed-block.GrowAt, clothIn)
}

func (intro *Intro) drawCloth(gtx Context) {
	cloth := &intro.cloth
	size := gtx.Constraints.Max
	_, column := intro.places(gtx, size)
	level := float32(clothSteps)
	calm := float32(column.Min.X+column.Max.X) / 2 / float32(max(size.X, 1))

	switch intro.step {
	case stepHome:
		level, calm = clothHome, clothMiddle
	case stepDone:
		level = clothDone
	}

	level = cloth.shown.Animate(gtx, level, clothSlide)
	shift := cloth.moved.Animate(gtx, float32(intro.step)*clothShift, clothSlide)
	calm = cloth.calm.Animate(gtx, calm, clothSlide)
	elapsed := gtx.Now.Sub(intro.openAt)
	arrived := clothArrived(elapsed)

	if kit.Still() {
		arrived = 1
	}

	if gone := intro.gone(gtx.Now); gone > 0 {
		defer paint.PushOpacity(gtx.Ops, 1-gone).Pop()
	}

	intro.cloth.silk.Layout(gtx, silk.Look{
		Base:     theme.Solid(intro.normal.Window),
		Light:    theme.Solid(intro.normal.Text),
		Strength: level * arrived,
		Shift:    shift,
		Calm:     calm,
	}, elapsed)
}
