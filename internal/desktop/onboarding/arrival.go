package onboarding

import (
	"time"

	"github.com/windgatesh/windgate/internal/common/block"
)

const (
	ArrivalLength = block.Length

	arrivalDim  = 0.7
	dimIn       = 600 * time.Millisecond
	hiddenFrame = 16 * time.Millisecond
)

func ArrivalDim(elapsed time.Duration) float32 {
	return arrivalDim * share(elapsed, dimIn)
}

func (intro *Intro) ArriveWith(started time.Time, finish func()) {
	intro.openAt, intro.finishArrival = started, finish
}

func (intro *Intro) Skip() {
	intro.skipped.Store(true)
}
