package silk

import (
	"image/color"
	"math"
)

const (
	punch    = 1.12
	daylight = 0.5
	soak     = 1.9
	inkHold  = 0.75
)

type Dye struct {
	Base, Deep, Second color.NRGBA
}

type tint [channels]float64

var lumaTint = tint{0.3, 0.5, 0.2}

func tintOf(shade color.NRGBA) tint {
	return tint{float64(shade.R) / opaque, float64(shade.G) / opaque, float64(shade.B) / opaque}
}

func (from tint) luma() float64 {
	return from[0]*lumaTint[0] + from[1]*lumaTint[1] + from[2]*lumaTint[2]
}

func (from tint) glare() (glare tint) {
	for channel, value := range from {
		glare[channel] = 0.95 * between(value, min(value*1.5+0.3, 1), 0.75)
	}

	return glare
}

type bath struct {
	base, deep, second     tint
	deepGlare, secondGlare tint
	bright                 bool
}

func (dye Dye) bath() bath {
	base, deep, second := tintOf(dye.Base), tintOf(dye.Deep), tintOf(dye.Second)
	return bath{base: base, deep: deep, second: second, deepGlare: deep.glare(), secondGlare: second.glare(), bright: base.luma() > daylight}
}

func (bath *bath) paint(deep, second shine) (mixed tint, presence float64) {
	var light tint
	first := deep.body*bath.deep.luma() + deep.glare*bath.deepGlare.luma()
	other := second.body*bath.second.luma() + second.glare*bath.secondGlare.luma()
	part := other / max(first+other, 1e-6)

	for channel := range light {
		value := deep.body*bath.deep[channel] + deep.glare*bath.deepGlare[channel] + second.body*bath.second[channel] + second.glare*bath.secondGlare[channel]
		light[channel] = value * (1 + value*0.10) / (1 + value*0.86) * punch
		mixed[channel] = bath.base[channel] + light[channel]
		presence = max(presence, light[channel])
	}

	if !bath.bright {
		return mixed, min(presence, 1)
	}

	soaked := soak * light.luma()

	for channel := range mixed {
		ink := between(bath.deep[channel], bath.second[channel], part)
		mixed[channel] = bath.base[channel] * math.Exp(-soaked*(1-ink*inkHold))
	}

	return mixed, 1 - math.Exp(-soaked)
}

func (mixed tint) toward(other tint, share float64) tint {
	for channel := range mixed {
		mixed[channel] = between(mixed[channel], other[channel], share)
	}

	return mixed
}

func (mixed tint) over(cover float64) color.RGBA {
	value := func(channel int) uint8 { return uint8(min(mixed[channel], 1)*cover*opaque + 0.5) }
	return color.RGBA{R: value(0), G: value(1), B: value(2), A: uint8(cover*opaque + 0.5)}
}
