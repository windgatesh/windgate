package kit

import "github.com/windgatesh/windgate/internal/common/theme"

func (ui *Kit) With(th *theme.Theme, draw func()) {
	normal, mat := ui.Th, ui.Mat
	ui.Th = th
	draw()
	ui.Th, ui.Mat = normal, mat
}
