package kit

import (
	"image/color"
	"math"
	"sync/atomic"
	"time"

	"gioui.org/op"
)

const (
	Fast   = 110 * time.Millisecond
	Normal = 200 * time.Millisecond
	Slow   = 280 * time.Millisecond
)

const (
	frameStep  = 20 * time.Millisecond
	speedProbe = time.Millisecond
	stiffness  = 9
)

var still atomic.Bool

type Anim struct {
	from, to float32
	start    time.Time
	dur      time.Duration
	init     bool
	used     time.Time
	frame    time.Time
	leaving  bool
	speed    float32
	exiting  bool
	seen     uint64
}

func (motion *Anim) Set(value float32) {
	motion.from, motion.to, motion.init = value, value, true
	motion.start, motion.frame, motion.speed = time.Time{}, time.Time{}, 0
}

func (motion *Anim) Leave(gtx Context, target float32, dur time.Duration) float32 {
	if target != motion.to {
		motion.leaving = true
	}

	return motion.Animate(gtx, target, dur)
}

func (motion *Anim) Animate(gtx Context, target float32, dur time.Duration) float32 {
	if !motion.init || still.Load() {
		motion.Set(target)
		return target
	}

	if target != motion.to {
		from, speed := motion.Value(gtx.Now), motion.velocity(gtx.Now)
		motion.exiting, motion.leaving = motion.leaving, false
		motion.from, motion.speed = from, approach(speed*float32(dur.Seconds()), target-from)
		motion.to = target
		motion.start = gtx.Now
		motion.frame = gtx.Now
		motion.dur = dur
	}

	motion.skipHitch(gtx.Now)
	value := motion.Value(gtx.Now)

	if value != motion.to {
		gtx.Execute(op.InvalidateCmd{})
	}

	return value
}

func (motion *Anim) skipHitch(now time.Time) {
	if motion.start.IsZero() {
		return
	}

	if gap := now.Sub(motion.frame); gap > frameStep {
		motion.start = motion.start.Add(gap - frameStep)
	}

	motion.frame = now
}

func (motion *Anim) Running(now time.Time) bool {
	return motion.init && motion.Value(now) != motion.to
}

func (motion *Anim) Value(now time.Time) float32 {
	if motion.start.IsZero() || motion.dur <= 0 {
		return motion.to
	}

	progress := float32(now.Sub(motion.start)) / float32(motion.dur)

	if progress >= 1 {
		return motion.to
	}

	if progress < 0 {
		progress = 0
	}

	if motion.exiting {
		return motion.from + (motion.to-motion.from)*EaseIn(progress)
	}

	away := motion.from - motion.to
	return motion.to + (away+(motion.speed+stiffness*away)*progress)*float32(math.Exp(-stiffness*float64(progress)))
}

func (motion *Anim) velocity(now time.Time) float32 {
	if !motion.Running(now) {
		return 0
	}

	return (motion.Value(now.Add(speedProbe)) - motion.Value(now)) / float32(speedProbe.Seconds())
}

func approach(speed, distance float32) float32 {
	if speed*distance <= 0 {
		return speed
	}

	limit := stiffness * distance
	return min(max(speed, min(limit, 0)), max(limit, 0))
}

func SetStill(on bool) {
	still.Store(on)
}

func Still() bool {
	return still.Load()
}

func EaseOut(progress float32) float32 {
	if progress >= 1 {
		return 1
	}

	along := 1 - progress
	return 1 - along*along*along
}

func EaseIn(progress float32) float32 {
	if progress >= 1 {
		return 1
	}

	return progress * progress
}

type animKey struct {
	owner any
	kind  uint8
}

const (
	keyPress uint8 = iota + 1
	keyActive
	keyFocus
	keyOpen
	keyPos
	keyWidth
	keyHover uint8 = 255
)

func Key(owner any, kind uint8) animKey {
	return animKey{owner, kind}
}

func (ui *Kit) Hover(gtx Context, key animKey, on bool) float32 {
	motion := ui.anim(gtx, key)
	progress := float32(0)

	if on {
		progress = 1
	}

	return motion.Animate(gtx, progress, Fast)
}

const animTTL = 30 * time.Second

func (ui *Kit) anim(gtx Context, key animKey) *Anim {
	if ui.anims == nil {
		ui.anims = map[animKey]*Anim{}
	}

	ui.pruneAnims(gtx.Now)

	motion, ok := ui.anims[key]

	if !ok {
		motion = &Anim{}
		ui.anims[key] = motion
	}

	motion.used = gtx.Now
	return motion
}

func (ui *Kit) Animated(gtx Context, key animKey, target float32, dur time.Duration) float32 {
	return ui.anim(gtx, key).Animate(gtx, target, dur)
}

func Lerp(first, second color.NRGBA, progress float32) color.NRGBA {
	progress = min(max(progress, 0), 1)
	blend := func(x, y uint8) uint8 {
		return uint8(math.Round(float64(float32(x) + (float32(y)-float32(x))*progress)))
	}
	return color.NRGBA{R: blend(first.R, second.R), G: blend(first.G, second.G), B: blend(first.B, second.B), A: blend(first.A, second.A)}
}

func Fade(tint color.NRGBA, progress float32) color.NRGBA {
	tint.A = uint8(float32(tint.A) * min(max(progress, 0), 1))
	return tint
}

func (ui *Kit) pruneAnims(now time.Time) {
	if now.Sub(ui.pruned) < animTTL {
		return
	}

	ui.pruned = now

	for key, motion := range ui.anims {
		if now.Sub(motion.used) > animTTL {
			delete(ui.anims, key)
		}
	}
}

func B2F(enabled bool) float32 {
	if enabled {
		return 1
	}

	return 0
}
