package silk

import "math"

const (
	fieldWidth  = 224
	fieldHeight = 140
	opaque      = 255
	brightest   = 0.95

	tilt      = 0.7
	foldRate  = 1.5
	rampPower = 3.4
	edgeWidth = 0.14
	fineRate  = 2.6
	fineShare = 0.28
	dimmest   = 0.08
	calmReach = 0.62
	calmFloor = 0.22

	foldOffset = 64
)

func sheen(x, y, seconds, shift, aspect, calmAt float64) float64 {
	sin, cos := math.Sincos(tilt)
	along, across := x*cos+y*sin+shift, y*cos-x*sin
	across += 0.17*math.Sin(along*2.6+seconds*0.17) + 0.05*math.Sin(along*5.7-seconds*0.21+across*3)

	phase := across*foldRate + 0.22*math.Sin(along*1.7-seconds*0.12+across*2) + seconds*0.012
	broad := fold(phase)
	fine := fold(phase*fineRate + 0.25*math.Sin(along*2.2+seconds*0.1))
	shade := 0.5 + 0.5*math.Sin(along*2.9+math.Floor(phase)*2.4+seconds*0.16)
	lit := dimmest + (1-dimmest)*shade*shade

	away := math.Hypot((x/aspect-calmAt)*1.5, y-0.5) / calmReach
	calm := calmFloor + (1-calmFloor)*smooth(away)
	return min(calm*lit*(broad+fineShare*fine*(0.12+broad)), 1)
}

func fold(phase float64) float64 {
	_, along := math.Modf(phase + foldOffset)
	return math.Pow(along, rampPower) * smooth((1-along)/edgeWidth)
}

func smooth(progress float64) float64 {
	progress = min(max(progress, 0), 1)
	return progress * progress * (3 - 2*progress)
}
