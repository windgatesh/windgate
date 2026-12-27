package desktop

import (
	"image"
	"time"

	gioapp "gioui.org/app"

	"github.com/windgatesh/windgate/internal/common/block"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/common/theme"
	"github.com/windgatesh/windgate/internal/desktop/onboarding"
	"github.com/windgatesh/windgate/internal/platform/splash"
)

func (app *App) prepareArrival() {
	if kit.Still() || !splash.Allowed() {
		return
	}

	app.arriving = true
	gioapp.BeforeShow = splash.Hide
}

func (app *App) arrive(window uintptr) {
	if !app.arriving {
		return
	}

	app.arriving = false
	gioapp.BeforeShow = nil
	intro, ok := app.modal.(*onboarding.Intro)

	if !ok {
		splash.Reveal(window)
		return
	}

	th := app.th()
	plate := block.Plate{Glyph: theme.Solid(th.Text)}

	shown := splash.Show(window, splash.Scene{
		Length: onboarding.ArrivalLength,
		Dim:    onboarding.ArrivalDim,
		Ready:  func() bool { return Frames.Load() > 0 },
		Paint: func(pixels []byte, size image.Point, corner int, scale float32, elapsed time.Duration) {
			plate.Corner, plate.Scale, plate.Mark = corner, scale, float32(onboarding.HomeMark)*scale
			plate.Look, plate.Lift = onboarding.ArrivalLook(th, elapsed), intro.Lift()
			plate.Paint(pixels, size, elapsed)
		},
		Pressed: func() {
			intro.Skip()
			app.Invalidate()
		},
	})
	intro.ArriveWith(shown.Started(), shown.Finish)
}
