package onboarding

import (
	"image"
	"image/color"
	"slices"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/windgatesh/windgate/internal/common/fonts"
	"github.com/windgatesh/windgate/internal/common/icons"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/common/mark"
	"github.com/windgatesh/windgate/internal/common/theme"
	"github.com/windgatesh/windgate/internal/core/config"
	"github.com/windgatesh/windgate/internal/platform/shell"
)

func (intro *Intro) look(gtx Context) Dimensions {
	return intro.group(gtx, intro.themesOf("Dark", true), intro.themesOf("Light", false))
}

func (intro *Intro) themesOf(name string, dark bool) layout.Widget {
	return intro.labelled(name, func(gtx Context) Dimensions {
		selected := slices.Index(theme.Names, intro.app.Settings().Theme)
		return intro.themes.LayoutOf(gtx, intro.app.Kit(), selected, intro.themes.Shade(dark))
	})
}

func appTile(gtx Context, light bool) Dimensions {
	side := gtx.Dp(iconTile)
	area, radius := image.Rect(0, 0, side, side), int(float32(side)*iconTileCorner)
	plate, glyph := mark.IconColors(light)
	kit.RRect(gtx, area, radius, plate)
	kit.Border(gtx, area, radius, 1, kit.Fade(glyph, iconRim))
	height := unit.Dp(iconTile * iconTileMark)
	markSize := mark.Size(gtx, "", height)
	defer op.Offset(image.Pt((side-markSize.X)/2, (side-markSize.Y)/2)).Push(gtx.Ops).Pop()
	mark.Paint(gtx, "", height, glyph)
	return Dimensions{Size: area.Max}
}

func (intro *Intro) terminal(gtx Context) Dimensions {
	profiles := intro.app.Profiles()
	shells := intro.stretched(gtx, terminalTaken, 2, stackedCard, tallCard)
	cursors := intro.stretched(gtx, terminalTaken, 2, cursorCard, stackedCard)

	return intro.group(gtx,
		intro.labelled("Default shell", func(gtx Context) Dimensions {
			return intro.cards(gtx, &intro.shell, len(profiles), shells, func(gtx Context, index int, lit float32) {
				th := intro.app.Kit().Th
				intro.stacked(gtx, icons.Shell(profiles[index].ID), shellName(profiles[index]), kit.Lerp(th.TextMuted, th.Text, lit))
			})
		}),
		intro.labelled("Font", func(gtx Context) Dimensions {
			return intro.app.Kit().SelectOptions(gtx, &intro.termFont, intro.fontOptions())
		}),
		intro.labelled("Cursor", func(gtx Context) Dimensions {
			return intro.cards(gtx, &intro.cursor, len(cursorStyles), cursors, intro.cursorCard)
		}),
	)
}

func shellName(profile shell.Profile) string {
	if profile.ID == "cmd" {
		return "Cmd"
	}

	return strings.TrimPrefix(profile.Name, "Windows ")
}

func (intro *Intro) fontOptions() []kit.Option {
	options := make([]kit.Option, len(fonts.TerminalFonts))

	for index, family := range fonts.TerminalFonts {
		options[index] = kit.Option{Label: family, Face: func(gtx Context, tint color.NRGBA) Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx Context) Dimensions { return intro.inFont(gtx, family, fontName, tint, family) }),
				layout.Rigid(func(gtx Context) Dimensions {
					return intro.inFont(gtx, family, fontName, kit.Fade(tint, 0.5), "=>\u00a0!=\u00a00Oo")
				}),
				layout.Rigid(kit.Gap(10)),
			)
		}}
	}

	return options
}

func (intro *Intro) cursorCard(gtx Context, index int, lit float32) {
	th := intro.app.Kit().Th
	tint := kit.Lerp(th.TextMuted, th.Text, lit)
	off := intro.cursor.Value == index && !kit.Still() && gtx.Now.Sub(intro.stepAt)%caretBeat >= caretBeat/2

	layout.Center.Layout(gtx, func(gtx Context) Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx Context) Dimensions {
				return intro.inFont(gtx, fonts.TerminalFonts[intro.termFont.Value], cursorSample, kit.Fade(tint, 0.6), "~\u00a0$\u00a0")
			}),
			layout.Rigid(func(gtx Context) Dimensions {
				size := image.Pt(gtx.Dp(cursorWidth), gtx.Dp(cursorHeight))
				area, thin := image.Rectangle{Max: size}, gtx.Dp(cursorThin)

				switch cursorStyles[index] {
				case config.CursorBar:
					area.Max.X = thin
				case config.CursorUnderline:
					area.Min.Y = area.Max.Y - thin
				}

				if !off {
					kit.Rect(gtx, area, tint)
				}

				return Dimensions{Size: size}
			}),
		)
	})
}

func (intro *Intro) group(gtx Context, rows ...layout.Widget) Dimensions {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	items := make([]layout.FlexChild, 0, 2*len(rows))

	for index, row := range rows {
		if index > 0 {
			items = append(items, layout.Rigid(kit.Gap(rowGap)))
		}

		items = append(items, layout.Rigid(intro.rise(firstRow+index, row)))
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, items...)
}

const (
	iconTile       = 64
	iconTileCorner = 0.22
	iconTileMark   = 0.3
	iconRim        = 0.16
	stackedCard    = unit.Dp(80)
	themeTile      = unit.Dp(70)
	themeShare     = 0.8
	tallCard       = unit.Dp(104)
	terminalTaken  = unit.Dp(190)
	selectHeight   = unit.Dp(48)
	fontName       = unit.Sp(15)
	cursorCard     = unit.Dp(56)
	cursorSample   = unit.Sp(17)
	cursorWidth    = unit.Dp(10)
	cursorHeight   = unit.Dp(20)
	cursorThin     = unit.Dp(2)
	rowGap         = 22

	chosenKey uint8 = 100
)
