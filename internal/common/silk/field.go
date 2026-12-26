package silk

import (
	"image"
	"math"
	"runtime"
	"sync"
)

const (
	fieldWidth  = 240
	fieldHeight = 150
	maxPainters = 6
	channels    = 3
	opaque      = 255

	power     = 0.70
	quietest  = 0.36
	quietFrom = 0.14
	quietOver = 0.42
	vignette  = 0.28
	lowLight  = 0.60
	sweepLeft = 0.72
	sweepSoft = 0.42
)

func render(look Look, aspect, seconds float64) *image.RGBA {
	field := image.NewRGBA(image.Rect(0, 0, fieldWidth, fieldHeight))
	fresh, former, sweeping := look.Dye.bath(), look.Former.bath(), look.Former != Dye{}
	var columns [fieldWidth]weave

	for column := range columns {
		columns[column] = look.weaveAt(((float64(column)+0.5)/fieldWidth-0.5)*aspect, aspect/2, seconds)
	}

	eachRow(fieldHeight, func(row int) {
		down := (float64(row)+0.5)/fieldHeight - 0.5

		for column := range columns {
			across := ((float64(column)+0.5)/fieldWidth - 0.5) * aspect
			deep, second := columns[column].light(down)
			calm, open := look.calm(across, down), look.opened(across, down)
			edge := 1 - vignette*(0.36*across*across+0.81*down*down)
			power := power * calm * open * edge
			deep, second = deep.scaled(power), second.scaled(power)
			mixed, presence := fresh.paint(deep, second)

			if sweeping {
				swept := look.swept(across, down, aspect)
				from, present := former.paint(deep, second)
				mixed, presence = from.toward(mixed, swept), between(present, presence, swept)
			}

			field.SetRGBA(column, row, mixed.over(1-float64(look.Glass)*(1-presence)))
		}
	})

	return field
}

func (look Look) calm(across, down float64) float64 {
	away := math.Hypot(across*0.80, (down+0.02)*1.25)
	aside := smooth((across + 0.42 + 0.55*(down-0.1)) / 1.15)
	return between(between(quietest, 1, smooth((away-quietFrom)/quietOver)), aside, float64(look.Low))
}

func (look Look) opened(across, down float64) float64 {
	return smooth(float64(look.Open)*2.4-0.7*math.Hypot(across+0.5, down-0.4)) * float64(look.Strength) * between(1, lowLight, float64(look.Low))
}

func (look Look) swept(across, down, aspect float64) float64 {
	reach := math.Hypot(aspect/2+sweepLeft, 0.5) + sweepSoft
	front := float64(look.Swept) * reach
	return 1 - smooth((math.Hypot(across+sweepLeft, down)-front+sweepSoft)/sweepSoft)
}

func eachRow(rows int, paint func(row int)) {
	painters := min(runtime.NumCPU(), maxPainters)
	var group sync.WaitGroup

	for painter := range painters {
		group.Go(func() {
			for row := painter * rows / painters; row < (painter+1)*rows/painters; row++ {
				paint(row)
			}
		})
	}

	group.Wait()
}
