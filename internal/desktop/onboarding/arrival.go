package onboarding

import (
	"math"
	"time"

	"github.com/windgatesh/windgate/internal/common/block"
	"github.com/windgatesh/windgate/internal/common/silk"
	"github.com/windgatesh/windgate/internal/common/theme"
)

const (
	ArrivalLength = block.Length

	arrivalDim  = 0.55
	dimIn       = 600 * time.Millisecond
	hiddenFrame = 16 * time.Millisecond
)

func ArrivalDim(elapsed time.Duration) float32 {
	return arrivalDim * share(elapsed, dimIn)
}

func ArrivalLook(th *theme.Theme, elapsed time.Duration) silk.Look {
	return silk.Look{Base: theme.Solid(th.Window), Light: theme.Solid(th.Text), Strength: clothHome * clothArrived(elapsed), Calm: clothMiddle}
}

func (intro *Intro) Lift() float32 {
	return math.Float32frombits(intro.lift.Load())
}

func (intro *Intro) ArriveWith(started time.Time, finish func()) {
	intro.openAt, intro.finishArrival = started, finish
}

func (intro *Intro) Skip() {
	intro.skipped.Store(true)
}
