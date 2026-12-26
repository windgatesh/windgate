package silk

import "math"

const (
	toneSteps = 1024
	toneReach = 8

	middle   = 0.27
	contrast = 1.7
	ceiling  = 0.75

	turnFirst   = 2 * math.Pi
	turnThird   = -turnFirst * turnFirst * turnFirst / 6
	turnFifth   = -turnThird * turnFirst * turnFirst / 20
	turnSeventh = -turnFifth * turnFirst * turnFirst / 42
	turnNinth   = -turnSeventh * turnFirst * turnFirst / 72
)

var tones = tabulate()

func tabulate() (table [toneSteps + 2]float64) {
	for step := range table {
		even := float64(step) * toneReach / toneSteps
		table[step] = ceiling * (1 - math.Exp(-middle*math.Pow(even, contrast)/ceiling))
	}

	return table
}

func tone(even float64) float64 {
	at := min(max(even, 0), toneReach) * (toneSteps / toneReach)
	step := int(at)
	return tones[step] + (tones[step+1]-tones[step])*(at-float64(step))
}

func wave(angle float64) float64 {
	turn := angle * (1 / (2 * math.Pi))
	turn -= math.Floor(turn + 0.5)
	bent := 0.25 - math.Abs(math.Abs(turn)-0.25)
	square := bent * bent
	return math.Copysign(bent*(turnFirst+square*(turnThird+square*(turnFifth+square*(turnSeventh+square*turnNinth)))), turn)
}
