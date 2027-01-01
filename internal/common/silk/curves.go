package silk

import "math"

const (
	curveSteps = 1024
	fadeReach  = 16
	glareReach = 4
	glareCurve = 2.4

	turnFirst   = 2 * math.Pi
	turnThird   = -turnFirst * turnFirst * turnFirst / 6
	turnFifth   = -turnThird * turnFirst * turnFirst / 20
	turnSeventh = -turnFifth * turnFirst * turnFirst / 42
	turnNinth   = -turnSeventh * turnFirst * turnFirst / 72
)

type curve struct {
	values [curveSteps + 2]float64
	reach  float64
}

var (
	fades  = tabulate(fadeReach, func(at float64) float64 { return math.Exp(-at) })
	glares = tabulate(glareReach, func(at float64) float64 { return math.Pow(at, glareCurve) })
)

func tabulate(reach float64, value func(at float64) float64) *curve {
	curve := &curve{reach: reach}

	for step := range curve.values {
		curve.values[step] = value(float64(step) * reach / curveSteps)
	}

	return curve
}

func (curve *curve) at(position float64) float64 {
	along := min(max(position, 0), curve.reach) * (curveSteps / curve.reach)
	step := int(along)
	return curve.values[step] + (curve.values[step+1]-curve.values[step])*(along-float64(step))
}

func bump(away, width float64) float64 {
	away /= width
	return fades.at(away * away)
}

func wave(angle float64) float64 {
	turn := angle * (1 / (2 * math.Pi))
	turn -= math.Floor(turn + 0.5)
	bent := 0.25 - math.Abs(math.Abs(turn)-0.25)
	square := bent * bent
	return math.Copysign(bent*(turnFirst+square*(turnThird+square*(turnFifth+square*(turnSeventh+square*turnNinth)))), turn)
}

func swing(angle float64) float64 {
	return 0.5 + 0.5*wave(angle)
}

func smooth(progress float64) float64 {
	progress = min(max(progress, 0), 1)
	return progress * progress * (3 - 2*progress)
}

func between(from, to, progress float64) float64 {
	return from + (to-from)*progress
}
