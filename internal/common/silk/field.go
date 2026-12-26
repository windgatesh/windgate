package silk

import (
	"image"
	"image/color"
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
	punch     = 1.12
	daylight  = 0.5
	soak      = 1.7
)

type field struct {
	image *image.RGBA
	glow  [fieldHeight][fieldWidth]float32
}

func render(look Look, aspect, seconds float64) *field {
	field := &field{image: image.NewRGBA(image.Rect(0, 0, fieldWidth, fieldHeight))}
	var columns [fieldWidth]weave

	for column := range columns {
		columns[column] = look.weaveAt(((float64(column)+0.5)/fieldWidth-0.5)*aspect, seconds)
	}

	eachRow(fieldHeight, func(row int) {
		down := (float64(row)+0.5)/fieldHeight - 0.5

		for column := range columns {
			across := ((float64(column)+0.5)/fieldWidth - 0.5) * aspect
			light := columns[column].light(down)
			calm, open := look.calm(across, down), look.opened(across, down)
			field.glow[row][column] = float32(smooth((light.luma()-0.05)/0.37) * open * between(0.35, 1, calm))
			edge := 1 - vignette*(0.36*across*across+0.81*down*down)
			field.image.SetRGBA(column, row, look.paint(light.scaled(power*calm*open*edge)))
		}
	})

	return field
}

func (look Look) calm(across, down float64) float64 {
	away := math.Hypot(across*0.80, (down+0.02)*1.25)
	return between(quietest, 1, smooth((away-quietFrom)/quietOver))
}

func (look Look) opened(across, down float64) float64 {
	return smooth(float64(look.Open)*2.4-0.7*math.Hypot(across+0.5, down-0.4)) * (1 - float64(look.Gone)) * float64(look.Strength)
}

func (look Look) paint(light tint) color.RGBA {
	base := [channels]uint8{look.Base.R, look.Base.G, look.Base.B}
	bright := look.bright()
	var mixed [channels]uint8

	for channel, value := range light {
		value = value * (1 + value*0.10) / (1 + value*0.86) * punch
		tone := float64(base[channel]) + value*opaque

		if bright {
			tone = float64(base[channel]) * math.Exp(-soak*light.luma()*(1-deepTint[channel]))
		}

		mixed[channel] = uint8(min(tone, opaque) + 0.5)
	}

	return color.RGBA{R: mixed[0], G: mixed[1], B: mixed[2], A: opaque}
}

func (look Look) bright() bool {
	return tint{float64(look.Base.R), float64(look.Base.G), float64(look.Base.B)}.luma() > daylight*opaque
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
