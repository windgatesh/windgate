package onboarding

import (
	"time"

	"gioui.org/op"

	"github.com/windgatesh/windgate/internal/common/block"
	"github.com/windgatesh/windgate/internal/common/kit"
)

const (
	noStep = -1

	goneTime  = 420 * time.Millisecond
	goneFade  = 300 * time.Millisecond
	goneReach = 110
	cameWait  = 100 * time.Millisecond
	cameTime  = 950 * time.Millisecond
	cameFade  = 520 * time.Millisecond
	cameReach = 150
)

type phase struct {
	shown, down float32
}

type passage struct {
	former  int
	at      time.Time
	heading float32
	left    phase
}

func share(elapsed, whole time.Duration) float32 {
	progress := clamp01(elapsed.Seconds() / whole.Seconds())
	return float32(progress * progress * (3 - 2*progress))
}

func glided(gtx Context, elapsed, whole time.Duration) float32 {
	shown := block.Glide(float32(clamp01(elapsed.Seconds() / whole.Seconds())))

	if kit.Still() {
		return 1
	}

	if shown < 1 {
		gtx.Execute(op.InvalidateCmd{})
	}

	return shown
}

func (passage *passage) phases(now time.Time, page page) (former, came phase) {
	if passage.former == noStep || kit.Still() {
		return phase{}, phase{shown: 1}
	}

	elapsed := now.Sub(passage.at)
	former = phase{
		shown: passage.left.shown * (1 - share(elapsed, goneFade)),
		down:  passage.left.down - passage.heading*goneReach*page.giant*kit.EaseIn(float32(clamp01(elapsed.Seconds()/goneTime.Seconds()))),
	}
	elapsed -= cameWait
	came = phase{
		shown: share(elapsed, cameFade),
		down:  passage.heading * cameReach * page.giant * (1 - block.Glide(float32(clamp01(elapsed.Seconds()/cameTime.Seconds())))),
	}
	return former, came
}

func (intro *Intro) goTo(step int, now time.Time) {
	if step == intro.step || step > intro.last {
		return
	}

	_, left := intro.passage.phases(now, intro.page)
	heading := float32(1)

	if step < intro.step {
		heading = -1
	}

	intro.passage = passage{former: intro.step, at: now, heading: heading, left: left}
	intro.step, intro.refocus = step, true
	intro.turned = turned{at: now.Add(cameWait), heading: 1}
	intro.password.forget()
}

func (intro *Intro) since(now time.Time) time.Duration {
	if intro.passage.former == noStep {
		return now.Sub(intro.openAt) - homeAt
	}

	return now.Sub(intro.passage.at)
}
