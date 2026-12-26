package kit

import "github.com/windgatesh/windgate/internal/common/theme"

func (ui *Kit) With(th *theme.Theme, draw func()) {
	normal, mat := ui.Th, ui.Mat
	ui.Th = th
	draw()
	ui.Th, ui.Mat = normal, mat
}

func (ui *Kit) Inverted(draw func()) {
	normal, mat := ui.Th, ui.Mat

	if ui.turnedFrom != normal {
		ui.SetTheme(theme.Inverse(normal))
		ui.turned, ui.turnedMat, ui.turnedFrom = ui.Th, ui.Mat, normal
	}

	ui.Th, ui.Mat = ui.turned, ui.turnedMat
	draw()

	if ui.Th == ui.turned {
		ui.Th, ui.Mat = normal, mat
	}
}
