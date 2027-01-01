package theme

import (
	"image/color"

	"gioui.org/unit"
)

func (colors *Theme) tints() []*color.NRGBA {
	tints := []*color.NRGBA{
		&colors.Frame, &colors.FrameText, &colors.FrameMuted, &colors.FramePanel, &colors.FrameHover, &colors.FrameBorder,
		&colors.Window, &colors.Panel, &colors.Editor, &colors.Popup, &colors.Sheet, &colors.Field, &colors.Border,
		&colors.Divider, &colors.FieldLine, &colors.Hover, &colors.Pressed, &colors.Selection, &colors.Inactive,
		&colors.Scrim, &colors.GlassRaised, &colors.GlassRaisedHover, &colors.Dim,
		&colors.Text, &colors.TextMuted, &colors.TextFaint, &colors.OnAccent,
		&colors.Accent, &colors.AccentHover, &colors.AccentSoft, &colors.Success, &colors.Warning, &colors.Danger,
		&colors.Foreground, &colors.Background, &colors.Cursor, &colors.CursorText, &colors.TermSelect, &colors.SearchMatch,
	}

	for index := range colors.ANSI {
		tints = append(tints, &colors.ANSI[index])
	}

	for index := range colors.palette {
		tints = append(tints, &colors.palette[index])
	}

	return tints
}

func (known *Metrics) lengths() []*unit.Dp {
	return []*unit.Dp{
		&known.ToolbarHeight, &known.StatusHeight, &known.TabHeight, &known.RowHeight, &known.FieldHeight,
		&known.Radius, &known.RadiusSmall, &known.RadiusLarge, &known.Gap,
	}
}

func (known *Metrics) sizes() []*unit.Sp {
	return []*unit.Sp{&known.TextSize, &known.TextSizeSmall, &known.TextSizeLarge, &known.TextSizeTitle}
}

func Blend(from, to *Theme, share float32) *Theme {
	if share >= 1 {
		return to
	}

	start, blended := *from, *to

	if !from.Chrome.Glass {
		start.GlassRaised, start.GlassRaisedHover = to.GlassRaised, to.GlassRaisedHover
	}

	before := start.tints()

	for index, tint := range blended.tints() {
		*tint = blendTint(*before[index], *tint, share)
	}

	lengths := start.Metrics.lengths()

	for index, length := range blended.Metrics.lengths() {
		*length = *lengths[index] + (*length-*lengths[index])*unit.Dp(share)
	}

	sizes := start.Metrics.sizes()

	for index, size := range blended.Metrics.sizes() {
		*size = *sizes[index] + (*size-*sizes[index])*unit.Sp(share)
	}

	return &blended
}

func blendTint(from, to color.NRGBA, share float32) color.NRGBA {
	if from.A == 0 {
		from = alpha(to, 0)
	}

	if to.A == 0 {
		to = alpha(from, 0)
	}

	between := func(start, end uint8) uint8 {
		return uint8(float32(start) + (float32(end)-float32(start))*share + 0.5)
	}

	return color.NRGBA{R: between(from.R, to.R), G: between(from.G, to.G), B: between(from.B, to.B), A: between(from.A, to.A)}
}
