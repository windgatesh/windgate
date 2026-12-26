package onboarding

import (
	"time"

	"gioui.org/f32"
	"gioui.org/op/paint"

	"github.com/windgatesh/windgate/internal/common/block"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/common/silk"
	"github.com/windgatesh/windgate/internal/common/theme"
)

const (
	clothIn     = 1800 * time.Millisecond
	clothSlide  = 2 * block.MoveTime
	clothNarrow = 0.55
	clothSwap   = 900 * time.Millisecond
	clothShift  = 0.22
	clothHome   = 1
	clothSteps  = 0.65
	clothDone   = 0.8

	clothMiddle = 0.5
)

var screens = [steps]silk.Screen{
	stepHome:     silk.Satin,
	stepLook:     silk.Dots,
	stepTerminal: silk.Cells,
	stepSecurity: silk.Glass,
	stepHosts:    silk.Engraving,
	stepDone:     silk.Satin,
}

type cloth struct {
	silks        [2]silk.Silk
	live         int
	screen       silk.Screen
	former       silk.Screen
	swapped      kit.Anim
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

	if intro.step != stepHome && size.X < gtx.Dp(wideWindow) {
		level *= clothNarrow
	}

	level = cloth.shown.Animate(gtx, level, clothSlide)
	shift := cloth.moved.Animate(gtx, float32(intro.step)*clothShift, clothSlide)
	calm = cloth.calm.Animate(gtx, calm, clothSlide)
	elapsed := gtx.Now.Sub(intro.openAt)
	arrived := clothArrived(elapsed)

	if kit.Still() {
		arrived = 1
	}

	look := silk.Look{
		Base:     theme.Solid(intro.normal.Window),
		Light:    theme.Solid(intro.normal.Text),
		Strength: level * arrived * (1 - intro.grown(gtx.Now)),
		Shift:    shift,
		Calm:     calm,
	}
	cloth.draw(gtx, look, screens[intro.step], elapsed, intro.app.Kit().Pointer())
}

func (cloth *cloth) draw(gtx Context, look silk.Look, screen silk.Screen, elapsed time.Duration, pointer f32.Point) {
	if screen != cloth.screen {
		cloth.former, cloth.screen, cloth.live = cloth.screen, screen, 1-cloth.live
		cloth.swapped.Set(0)
	}

	swapped := float32(1)

	if cloth.former != cloth.screen {
		swapped = cloth.swapped.Animate(gtx, 1, clothSwap)
	}

	if swapped < 1 {
		look.Screen = cloth.former
		cloth.silks[1-cloth.live].Layout(gtx, look, elapsed, pointer)
		defer paint.PushOpacity(gtx.Ops, swapped).Pop()
	}

	look.Screen = cloth.screen
	cloth.silks[cloth.live].Layout(gtx, look, elapsed, pointer)
}
