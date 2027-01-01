package onboarding

import (
	"image/color"

	"gioui.org/f32"

	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/core/config"
	"github.com/windgatesh/windgate/internal/platform/backdrop"
)

var (
	backdropKinds = []string{config.BackdropNone, config.BackdropMica, config.BackdropAcrylic}
	backdropNames = []string{"Solid", "Mica", "Acrylic"}
)

type glass struct {
	wheel wheel
	clear kit.Anim
	shown float32
}

func offered(step int) bool {
	return step != stepBackground || backdrop.Supported()
}

func (intro *Intro) beside(direction int) int {
	step := intro.step + direction

	for !offered(step) {
		step += direction
	}

	return step
}

func (intro *Intro) pickGlass(index int) {
	intro.glass.wheel.at = min(max(index, 0), len(backdropKinds)-1)
}

func (intro *Intro) applyGlass(gtx Context) {
	glass, settings := &intro.glass, intro.app.Settings()
	chosen := backdropKinds[glass.wheel.at]
	clear := float32(0)

	if chosen != config.BackdropNone && backdrop.Supported() && intro.step >= stepBackground {
		clear = 1 - float32(settings.FrameOpacity)/config.MaxOpacity
	}

	glass.shown = glass.clear.Animate(gtx, clear, wheelTime)

	if chosen == settings.Backdrop || (chosen == config.BackdropNone && glass.shown > 0 && !intro.Leaving()) {
		return
	}

	intro.apply(func(settings *config.Settings) { settings.Backdrop = chosen })
}

func (intro *Intro) drawGlass(gtx Context, ink color.NRGBA, live bool) {
	hand := intro.giant(wheelText)

	intro.roll(gtx, &intro.glass.wheel, len(backdropNames), false, ink, live, intro.pickGlass, func(gtx Context, spoke spoke) float32 {
		return hand.write(gtx, backdropNames[spoke.index], f32.Point{}, spoke.ink)
	})
}
