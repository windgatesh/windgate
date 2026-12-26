package theme

import "image/color"

func Inverse(from *Theme) *Theme {
	turned := *from
	paper, ink := Solid(from.Text), Solid(from.Window)
	turned.Dark = !from.Dark
	turned.Window, turned.Panel, turned.Editor, turned.Popup, turned.Frame = paper, paper, paper, paper, paper
	turned.Text, turned.TextMuted, turned.TextFaint = ink, WithAlpha(ink, 0xa8), WithAlpha(ink, 0x80)
	turned.FrameText, turned.FrameMuted = ink, turned.TextMuted
	turned.Accent, turned.AccentHover, turned.AccentSoft, turned.OnAccent = ink, between(ink, paper, 0.16), WithAlpha(ink, 0x20), paper
	turned.Field, turned.FieldLine = WithAlpha(ink, 0x12), WithAlpha(ink, 0x24)
	turned.Border, turned.Divider = turned.FieldLine, turned.FieldLine
	turned.Hover, turned.Pressed, turned.Selection = WithAlpha(ink, 0x14), WithAlpha(ink, 0x28), WithAlpha(ink, 0x30)
	turned.GlassRaised, turned.GlassRaisedHover = turned.Field, turned.Hover
	return &turned
}

func Solid(tint color.NRGBA) color.NRGBA {
	tint.A = 0xff
	return tint
}

func between(from, to color.NRGBA, share float32) color.NRGBA {
	blend := func(first, second uint8) uint8 {
		return uint8(float32(first) + (float32(second)-float32(first))*share)
	}
	return color.NRGBA{R: blend(from.R, to.R), G: blend(from.G, to.G), B: blend(from.B, to.B), A: 0xff}
}
