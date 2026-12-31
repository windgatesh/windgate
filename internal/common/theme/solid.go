package theme

import "image/color"

func Solid(tint color.NRGBA) color.NRGBA {
	tint.A = 0xff
	return tint
}

func (colors *Theme) Raised(share float32) color.NRGBA {
	if colors.Chrome.Glass {
		return colors.Field
	}

	return Mix(colors.Window, colors.Text, share)
}
