package silk

import (
	"math"
	"runtime"
	"sync"
)

const (
	fieldWidth  = 336
	fieldHeight = 210
	border      = 4
	coarse      = 2
	reliefWidth = fieldWidth + 2*border
	reliefRows  = fieldHeight + 2*border
	maxPainters = 6

	density   = 3
	waves     = 4
	waveReach = 0.75
	waveTurn  = 0.9
	slope     = 0.17 * fieldHeight / 2

	calmReach = 0.62
)

var (
	reaches          = [waves + 1]float64{1: waveReach, 2: waveReach / 2, 3: waveReach / 3, 4: waveReach / 4}
	turnSin, turnCos = math.Sincos(waveTurn)
	keyLight         = lampAt(-0.45, -0.6, 0.66)
	backLight        = lampAt(0.55, 0.5, 0.66)
	spare            = sync.Pool{New: func() any { return new(relief) }}
)

type vector struct {
	x, y, z float64
}

func (from vector) dot(to vector) float64 {
	return from.x*to.x + from.y*to.y + from.z*to.z
}

func (from vector) unit() vector {
	length := math.Sqrt(from.dot(from))
	return vector{from.x / length, from.y / length, from.z / length}
}

type lamp struct {
	toward, shine vector
}

func lampAt(x, y, z float64) lamp {
	toward := vector{x, y, z}.unit()
	return lamp{toward: toward, shine: vector{toward.x, toward.y, toward.z + 1}.unit()}
}

func (lamp lamp) on(normal vector) (matte, gloss float64) {
	matte = max(normal.dot(lamp.toward), 0)
	shine := max(normal.dot(lamp.shine), 0)
	twice := shine * shine
	fourth := twice * twice
	return matte * matte, matte * fourth * fourth * fourth * twice
}

type relief struct {
	heights [reliefRows][reliefWidth]float64
	raw     [fieldHeight][fieldWidth]float64
	light   [fieldHeight][fieldWidth]float64
	balance balance
}

func (relief *relief) shape(aspect, seconds, shift float64) {
	eachRow(reliefRows/coarse, func(half int) {
		row := half * coarse
		down := (float64(row-border) + 0.5) / fieldHeight

		for column := 0; column < reliefWidth; column += coarse {
			across := (float64(column-border) + 0.5) / fieldWidth * aspect
			relief.heights[row][column] = height((across+shift)*density, (down+1)*density, seconds)
		}

		line := &relief.heights[row]

		for column := border - 1; column < reliefWidth-border; column += coarse {
			line[column] = between(line[column-3], line[column-1], line[column+1], line[column+3])
		}
	})

	eachRow(fieldHeight/coarse+1, func(half int) {
		row := border - 1 + half*coarse
		heights := &relief.heights

		for column := border - 1; column <= reliefWidth-border; column++ {
			heights[row][column] = between(heights[row-3][column], heights[row-1][column], heights[row+1][column], heights[row+3][column])
		}
	})

	eachRow(fieldHeight, func(row int) {
		for column := range fieldWidth {
			relief.raw[row][column] = relief.lit(row, column)
		}
	})

	eachRow(fieldHeight, func(row int) {
		for column := range fieldWidth {
			relief.light[row][column] = relief.softened(row, column)
		}
	})

	relief.balance.measure(&relief.light)
}

func between(before, left, right, after float64) float64 {
	return (9*(left+right) - before - after) / 16
}

func height(x, y, seconds float64) float64 {
	for order := 1.0; order <= waves; order++ {
		reach := reaches[int(order)]
		x += reach * wave(order*y+seconds*0.13+order*1.7)
		y += reach * wave(order*1.15*x-seconds*0.11+order*2.3)
		x, y = x*turnCos-y*turnSin, x*turnSin+y*turnCos
	}

	return wave(x*0.9+y*0.35) + 0.6*wave(y*1.1-x*0.3+1)
}

func (relief *relief) lit(row, column int) float64 {
	heights := &relief.heights
	across := heights[row+border][column+border+1] - heights[row+border][column+border-1]
	down := heights[row+border+1][column+border] - heights[row+border-1][column+border]
	normal := vector{-across * slope, -down * slope, 1}.unit()
	matte, gloss := keyLight.on(normal)
	backMatte, backGloss := backLight.on(normal)
	return 0.26*matte + 0.45*gloss + 0.07*backMatte + 0.18*backGloss
}

func (relief *relief) softened(row, column int) float64 {
	left, right := max(column-1, 0), min(column+1, fieldWidth-1)
	across := func(line *[fieldWidth]float64) float64 { return line[left] + 2*line[column] + line[right] }
	above, below := &relief.raw[max(row-1, 0)], &relief.raw[min(row+1, fieldHeight-1)]
	return (across(above) + 2*across(&relief.raw[row]) + across(below)) / 16
}

func (relief *relief) glow(across, down, calmAt, floor float64) float64 {
	shade := tone(relief.at(across, down) * relief.balance.at(across, down))
	away := math.Sqrt((across-calmAt)*(across-calmAt)*2.25+(down-0.5)*(down-0.5)) / calmReach
	return shade * (floor + (1-floor)*smooth(away))
}

func (relief *relief) at(across, down float64) float64 {
	left, partAcross := cellAt(across, fieldWidth)
	top, partDown := cellAt(down, fieldHeight)
	above, below := &relief.light[top], &relief.light[top+1]
	upper := above[left] + (above[left+1]-above[left])*partAcross
	lower := below[left] + (below[left+1]-below[left])*partAcross
	return upper + (lower-upper)*partDown
}

func cellAt(position float64, cells int) (first int, part float64) {
	at := min(max(position*float64(cells)-0.5, 0), float64(cells-1))
	first = min(int(at), cells-2)
	return first, at - float64(first)
}

func smooth(progress float64) float64 {
	progress = min(max(progress, 0), 1)
	return progress * progress * (3 - 2*progress)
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
