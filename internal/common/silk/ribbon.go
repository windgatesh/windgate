package silk

import "math"

const (
	pace      = 0.17
	narrowest = 0.03

	backgroundShare = 0.07
	crossingShare   = 0.62

	cornerFrom  = 0.05
	cornerShare = 0.62

	shadeDrop = 0.38
)

type shine struct {
	body, glare float64
}

func (first shine) plus(second shine) shine {
	return shine{body: first.body + second.body, glare: first.glare + second.glare}
}

func (first shine) scaled(by float64) shine {
	return shine{body: first.body * by, glare: first.glare * by}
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

func (ribbon *ribbon) light(down float64) shine {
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
	shaded := 1 - shadeDrop*smooth(across*0.85-0.12)

	return shine{body: glow*1.35*shaded*ribbon.share + halo, glare: glares.at(glow) * ribbon.share}
}

type weave struct {
	background, main, crossing, corner ribbon
	drift                              float64
}

func (look Look) weaveAt(across, edge, seconds float64) weave {
	seconds *= pace
	closed, low := 1-float64(look.Open), float64(look.Low)

	background := 0.12 - 0.26*wave(across*1.25+0.2-seconds*0.5) - 0.10*across + closed*0.3

	bend := 0.20*wave(across*1.55+0.35+0.22*wave(seconds)) + 0.035*wave(across*3.6-seconds*1.2)
	main := 0.29 - bend - 0.13*across + closed*0.42 + low*0.10
	width := 0.40 + 0.13*wave(across*1.7+seconds*0.8) + 0.05*wave(across*3.9-seconds)

	crossing := 0.33 + 0.16*wave(across*2-1.1+0.3*wave(seconds*0.8)) - 0.06*across + closed*0.5 + low*0.08
	narrow := 0.17 + 0.06*wave(across*2.7-seconds)
	share := crossingShare * smooth(0.9-math.Abs(across-0.15)*0.5)

	near := smooth((across/edge - cornerFrom) / (1 - cornerFrom))
	corner := 0.60 - 0.22*near + 0.03*wave(across*1.9+seconds) + closed*0.4 + low*0.05

	return weave{
		background: ribbonAt(background, 1, 0.62, across*1.5+2, seconds*0.6, backgroundShare),
		main:       ribbonAt(main, 1, width, across*2.4+seconds*0.3, seconds, 1),
		crossing:   ribbonAt(crossing, -1, narrow, across*3.1-seconds*0.4, seconds*1.2, share),
		corner:     ribbonAt(corner, 1, 0.42, across*1.8+1-seconds*0.3, seconds*0.9, cornerShare*near),
		drift:      0.02 * wave(across*2.3-seconds),
	}
}

func (weave *weave) light(down float64) (deep, second shine) {
	down += weave.drift
	deep = weave.background.light(down).plus(weave.main.light(down))
	second = weave.crossing.light(down).plus(weave.corner.light(down))
	return deep, second
}
