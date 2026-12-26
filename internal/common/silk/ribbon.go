package silk

import "math"

const (
	pace      = 0.17
	narrowest = 0.03

	backgroundShare = 0.07
	crossingShare   = 0.62

	cornerFrom  = 0.05
	cornerShare = 0.62
)

type tint [channels]float64

var (
	deepTint   = tint{0.13, 0.40, 0.80}
	brightTint = tint{0.80, 0.95, 1}
	shadeTint  = deepTint.scaled(0.62)
	glareTint  = deepTint.toward(brightTint, 0.75).scaled(0.95)
	lumaTint   = tint{0.3, 0.5, 0.2}
)

func (from tint) toward(to tint, share float64) tint {
	return tint{between(from[0], to[0], share), between(from[1], to[1], share), between(from[2], to[2], share)}
}

func (from tint) scaled(by float64) tint {
	return tint{from[0] * by, from[1] * by, from[2] * by}
}

func (from tint) luma() float64 {
	return from[0]*lumaTint[0] + from[1]*lumaTint[1] + from[2]*lumaTint[2]
}

type ribbon struct {
	middle, side, perWidth, share float64

	folded               float64
	first, second, third float64
	quick, slow          float64
}

func ribbonAt(middle, side, width, along, seconds, share float64) ribbon {
	return ribbon{
		middle:   middle,
		side:     side,
		perWidth: 1 / max(width, narrowest),
		share:    share,
		folded:   0.10*wave(along*1.4+seconds) + 0.05*wave(along*3.1-seconds*1.3),
		first:    swing(along*1.3 + seconds*0.8),
		second:   swing(along*1.7 - seconds*0.6 + 2),
		third:    swing(along*1.1 + seconds*0.5 + 4),
		quick:    along*1.25 - seconds*2.2,
		slow:     along*2.7 + seconds*1.4,
	}
}

func (ribbon *ribbon) light(down float64) (color tint) {
	across := (down - ribbon.middle) * ribbon.side * ribbon.perWidth
	halo := 0.10 * fades.at(math.Abs(across)) * ribbon.share
	steep := 0.62

	if across < 0 {
		steep = 15
	}

	body := fades.at(across * across * steep)
	fold := across + ribbon.folded*smooth(across*2)
	folds := 0.62*bump(across-0.06, 0.15) +
		(0.10+0.38*ribbon.first)*bump(fold-0.40-0.10*ribbon.second, 0.17) +
		(0.06+0.30*ribbon.second)*bump(fold-0.80+0.08*ribbon.first, 0.20) +
		0.14*ribbon.third*bump(fold-1.25, 0.26) -
		0.12*(1-ribbon.first)*bump(fold-0.24, 0.10)

	quick, slow := swing(ribbon.quick+fold*1.1), swing(ribbon.slow-fold*2)
	running := 0.72 + 0.50*quick*quick*quick + 0.28*slow*slow*slow*slow
	glow := max((0.46*body+max(folds, -0.25)*(0.35+0.65*body))*running, 0)
	deep := deepTint.toward(shadeTint, smooth(across*0.85-0.12))
	glare := glares.at(glow)

	for channel := range color {
		color[channel] = (deep[channel]*glow*1.35+glareTint[channel]*glare)*ribbon.share + deepTint[channel]*halo
	}

	return color
}

type weave struct {
	background, main, crossing, corner ribbon
	drift                              float64
}

func (look Look) weaveAt(across, edge, seconds float64) weave {
	seconds *= pace
	closed, gone := 1-float64(look.Open), float64(look.Gone)

	background := 0.12 - 0.26*wave(across*1.25+0.2-seconds*0.5) - 0.10*across + closed*0.3

	bend := 0.20*wave(across*1.55+0.35+0.22*wave(seconds)) + 0.035*wave(across*3.6-seconds*1.2)
	main := 0.29 - bend - 0.13*across + closed*0.42 + gone*0.55
	width := 0.40 + 0.13*wave(across*1.7+seconds*0.8) + 0.05*wave(across*3.9-seconds)

	crossing := 0.33 + 0.16*wave(across*2-1.1+0.3*wave(seconds*0.8)) - 0.06*across + closed*0.5 + gone*0.6
	narrow := 0.17 + 0.06*wave(across*2.7-seconds)
	share := crossingShare * smooth(0.9-math.Abs(across-0.15)*0.5)

	near := smooth((across/edge - cornerFrom) / (1 - cornerFrom))
	corner := 0.60 - 0.22*near + 0.03*wave(across*1.9+seconds) + closed*0.4 + gone*0.5

	return weave{
		background: ribbonAt(background, 1, 0.62, across*1.5+2, seconds*0.6, backgroundShare),
		main:       ribbonAt(main, 1, width, across*2.4+seconds*0.3, seconds, 1),
		crossing:   ribbonAt(crossing, -1, narrow, across*3.1-seconds*0.4, seconds*1.2, share),
		corner:     ribbonAt(corner, 1, 0.42, across*1.8+1-seconds*0.3, seconds*0.9, cornerShare*near),
		drift:      0.02 * wave(across*2.3-seconds),
	}
}

func (weave *weave) light(down float64) (color tint) {
	down += weave.drift
	background, main := weave.background.light(down), weave.main.light(down)
	crossing, corner := weave.crossing.light(down), weave.corner.light(down)

	for channel := range color {
		color[channel] = background[channel] + main[channel] + crossing[channel] + corner[channel]
	}

	return color
}
