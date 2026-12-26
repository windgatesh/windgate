package silk

import (
	"image"
	"time"
)

const (
	pixelBytes = 4
	channels   = 3
	fixedShift = 8
	fixedOne   = 1 << fixedShift
	noiseStep  = 0x9e3779b1
)

type Cloth struct {
	field   *image.RGBA
	columns []int32
	height  int
}

func Weave(look Look, size image.Point, elapsed time.Duration) *Cloth {
	cloth := &Cloth{field: render(look, float64(size.X)/float64(size.Y), stillSeconds+elapsed.Seconds()), height: size.Y, columns: make([]int32, size.X)}

	for x := range cloth.columns {
		cloth.columns[x] = fieldAt(x, size.X, fieldWidth)
	}

	return cloth
}

func fieldAt(position, length, cells int) int32 {
	at := int64(2*position+1)*int64(cells)*fixedOne/int64(2*length) - fixedOne/2
	return int32(min(max(at, 0), int64(cells-1)*fixedOne))
}

func (cloth *Cloth) PaintRow(line []byte, y, left, right int) {
	at := fieldAt(y, cloth.height, fieldHeight)
	row, part := int(at>>fixedShift), at&(fixedOne-1)
	above := cloth.field.Pix[row*cloth.field.Stride:][:cloth.field.Stride]
	below := cloth.field.Pix[min(row+1, fieldHeight-1)*cloth.field.Stride:][:cloth.field.Stride]
	var blended [(fieldWidth + 1) * channels]int32

	for column := range fieldWidth + 1 {
		from := min(column, fieldWidth-1) * pixelBytes

		for channel := range channels {
			first := int32(above[from+channel]) << fixedShift
			blended[column*channels+channel] = first + (int32(below[from+channel])-int32(above[from+channel]))*part
		}
	}

	noise := uint32(y+1) * noiseStep

	for x := left; x < right; x++ {
		column := cloth.columns[x]
		cell, share := blended[(column>>fixedShift)*channels:][:2*channels], column&(fixedOne-1)
		noise ^= noise << 13
		noise ^= noise >> 17
		noise ^= noise << 5
		dither := int32(noise>>24) & (fixedOne - 1)
		mix := func(channel int) uint8 {
			value := cell[channel] + (cell[channel+channels]-cell[channel])*share>>fixedShift
			return uint8(min((value+dither)>>fixedShift, opaque))
		}
		pixel := line[x*pixelBytes:][:pixelBytes]
		pixel[0], pixel[1], pixel[2], pixel[3] = mix(2), mix(1), mix(0), opaque
	}
}
