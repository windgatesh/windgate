package desktop

import (
	"time"

	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/common/theme"
)

const recolorTime = 320 * time.Millisecond

type recolor struct {
	from, to *theme.Theme
	motion   kit.Anim
}

func (app *App) recolorTo(built *theme.Theme) {
	app.recolor.from, app.recolor.to = app.kit.Th, built
	app.recolor.motion.Set(0)
}

func (app *App) stepRecolor(gtx Context) {
	if app.recolor.to == nil {
		return
	}

	share := app.recolor.motion.Animate(gtx, 1, recolorTime)
	app.kit.SetTheme(theme.Blend(app.recolor.from, app.recolor.to, share))
	app.ws.applyTheme(app)

	if share >= 1 {
		app.recolor.from, app.recolor.to = nil, nil
	}
}
