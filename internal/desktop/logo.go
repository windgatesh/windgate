package desktop

import (
	"image/color"
	"time"

	"gioui.org/op"
	"gioui.org/unit"

	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/common/mark"
)

const (
	assembleWait = 160 * time.Millisecond
	assembleTime = 850 * time.Millisecond
)

func assembledMark(gtx Context, themeName string, size unit.Dp, tint color.NRGBA, elapsed time.Duration) Dimensions {
	progress := min(max(float32((elapsed-assembleWait).Seconds()/assembleTime.Seconds()), 0), 1)

	if kit.Still() {
		progress = 1
	}

	if progress < 1 {
		gtx.Execute(op.InvalidateCmd{})
	}

	return mark.Assemble(gtx, themeName, size, tint, progress, 1)
}
