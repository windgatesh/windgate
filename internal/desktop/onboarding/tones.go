package onboarding

import (
	"image/color"
	"math"
	"time"

	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/common/silk"
	"github.com/windgatesh/windgate/internal/common/theme"
)

const (
	sweepTime = 950 * time.Millisecond
	inkTime   = 500 * time.Millisecond

	blendCurve = 2
)

type ribbons struct {
	deep, second uint32
}

var ribbonsOf = map[string]ribbons{
	theme.Midnight:   {0x858a94, 0x858a94},
	theme.Northlight: {0x1f9d77, 0x2b6fd0},
	theme.Carbon:     {0xb36b10, 0x7a5a3a},
	theme.Graphite:   {0x7c7c7c, 0x666666},
	theme.Paper:      {0x6d7480, 0x8a8076},
	theme.Catppuccin: {0x8f6fc4, 0xc0709f},
	theme.RosePine:   {0xb0716f, 0x2f7391},
	theme.Nord:       {0x4f8fa6, 0x4a6c9c},
	theme.Everforest: {0x7d9a52, 0x4f8f86},
	theme.Gruvbox:    {0xc4600f, 0x8a8a16},
	theme.TokyoNight: {0x4a72cf, 0x8460cc},
	theme.Latte:      {0x7a3be0, 0x2d6bf0},
	theme.Dawn:       {0xcc6a63, 0x8a6fb0},
}

type tones struct {
	dye  silk.Dye
	text color.NRGBA
}

type sweep struct {
	former tones
	at     time.Time
}

func solid(value uint32) color.NRGBA {
	return color.NRGBA{R: uint8(value >> 16), G: uint8(value >> 8), B: uint8(value), A: 0xff}
}

func tonesOf(th *theme.Theme) tones {
	ribbons := ribbonsOf[th.Name]
	return tones{
		dye:  silk.Dye{Base: theme.Solid(th.Window), Deep: solid(ribbons.deep), Second: solid(ribbons.second)},
		text: theme.Solid(th.Text),
	}
}

func (from tones) toward(to tones, share float32) tones {
	return tones{
		dye: silk.Dye{
			Base:   kit.Lerp(from.dye.Base, to.dye.Base, share),
			Deep:   kit.Lerp(from.dye.Deep, to.dye.Deep, share),
			Second: kit.Lerp(from.dye.Second, to.dye.Second, share),
		},
		text: kit.Lerp(from.text, to.text, share),
	}
}

func soft(tint color.NRGBA) color.NRGBA {
	opacity := float64(tint.A) / 0xff
	brightness := (0.3*float64(tint.R) + 0.6*float64(tint.G) + 0.1*float64(tint.B)) / 0xff
	bright, dark := math.Pow(opacity, blendCurve), 1-math.Pow(1-opacity, blendCurve)
	tint.A = uint8((dark+(bright-dark)*brightness)*0xff + 0.5)
	return tint
}

func (intro *Intro) sweeping(now time.Time) (progress float32, running bool) {
	progress = float32(clamp01(now.Sub(intro.sweep.at).Seconds() / sweepTime.Seconds()))
	return progress, !intro.sweep.at.IsZero() && progress < 1 && !kit.Still()
}

func (intro *Intro) tones(now time.Time) tones {
	current := tonesOf(intro.app.Kit().Th)

	if _, running := intro.sweeping(now); !running {
		return current
	}

	return intro.sweep.former.toward(current, share(now.Sub(intro.sweep.at), inkTime))
}

func (intro *Intro) repaint(now time.Time, change func()) {
	former := intro.tones(now)

	if progress, running := intro.sweeping(now); running {
		former = intro.sweep.former.toward(tonesOf(intro.app.Kit().Th), kit.EaseOut(progress))
	}

	change()
	intro.sweep = sweep{former: former, at: now}
}
