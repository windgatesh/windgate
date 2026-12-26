package silk

import "math"

const (
	patchesAcross = 14
	patchesDown   = 10
	patchWidth    = fieldWidth / patchesAcross
	patchHeight   = fieldHeight / patchesDown

	darkest = 0.03
	evening = 0.75
)

var spread = [3]float64{0.25, 0.5, 0.25}

type balance [patchesDown][patchesAcross]float64

func (balance *balance) measure(light *[fieldHeight][fieldWidth]float64) {
	var mean [patchesDown][patchesAcross]float64

	for row := range fieldHeight {
		for column := range fieldWidth {
			mean[row/patchHeight][column/patchWidth] += light[row][column] / (patchWidth * patchHeight)
		}
	}

	for row := range patchesDown {
		for column := range patchesAcross {
			around := 0.0

			for down, share := range spread {
				for across, part := range spread {
					near := &mean[min(max(row+down-1, 0), patchesDown-1)]
					around += share * part * near[min(max(column+across-1, 0), patchesAcross-1)]
				}
			}

			balance[row][column] = math.Pow(around+darkest, -evening)
		}
	}
}

func (balance *balance) at(across, down float64) float64 {
	left, partAcross := patchAt(across, patchesAcross)
	top, partDown := patchAt(down, patchesDown)
	above, below := &balance[top], &balance[top+1]
	upper := above[left] + (above[left+1]-above[left])*partAcross
	lower := below[left] + (below[left+1]-below[left])*partAcross
	return upper + (lower-upper)*partDown
}

func patchAt(position float64, patches int) (first int, part float64) {
	at := min(max(position*float64(patches)-0.5, 0), float64(patches-1))
	first = min(int(at), patches-2)
	return first, smooth(at - float64(first))
}
