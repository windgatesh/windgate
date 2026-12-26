package theme

import "image/color"

func Solid(tint color.NRGBA) color.NRGBA {
	tint.A = 0xff
	return tint
}
