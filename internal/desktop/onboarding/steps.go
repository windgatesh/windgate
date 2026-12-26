package onboarding

import (
	"fmt"
	"image"
	"slices"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/windgatesh/windgate/internal/common/fonts"
	"github.com/windgatesh/windgate/internal/common/icons"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/common/mark"
	"github.com/windgatesh/windgate/internal/common/theme"
	"github.com/windgatesh/windgate/internal/core/config"
	"github.com/windgatesh/windgate/internal/core/vault"
	"github.com/windgatesh/windgate/internal/platform/shell"
)

func (intro *Intro) look(gtx Context) Dimensions {
	selected := slices.Index(theme.Names, intro.app.Settings().Theme)

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(intro.rise(firstRow, func(gtx Context) Dimensions {
			return intro.themes.Layout(gtx, intro.app.Kit(), selected)
		})),
		layout.Rigid(kit.Gap(rowGap)),
		layout.Rigid(intro.rise(firstRow+2, intro.labelled("App icon", func(gtx Context) Dimensions {
			return intro.cards(gtx, &intro.appIcon, len(appIcons), iconCard, intro.iconCard)
		}))),
	)
}

func (intro *Intro) iconCard(gtx Context, index int, lit float32) {
	th := intro.app.Kit().Th
	size := gtx.Constraints.Max
	side, small, gap := gtx.Dp(iconTile), gtx.Dp(dockTile), gtx.Dp(dockGap)

	for place := 1; place <= dockSide; place++ {
		away := side/2 + gap + (place-1)*(small+gap)
		tint := kit.Fade(th.Text, (dockInk+dockInk*lit)/float32(place))

		for _, left := range []int{size.X/2 + away, size.X/2 - away - small} {
			tile := image.Rect(left, (size.Y-small)/2, left+small, (size.Y+small)/2)
			kit.RRect(gtx, tile, int(float32(small)*iconTileCorner), tint)
		}
	}

	defer op.Offset(image.Pt((size.X-side)/2, (size.Y-side)/2)).Push(gtx.Ops).Pop()
	appTile(gtx, index == 1)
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

	return intro.group(gtx,
		intro.labelled("Default shell", func(gtx Context) Dimensions {
			return intro.cards(gtx, &intro.shell, len(profiles), stackedCard, func(gtx Context, index int, lit float32) {
				th := intro.app.Kit().Th
				intro.stacked(gtx, icons.Shell(profiles[index].ID), shellName(profiles[index]), kit.Lerp(th.TextMuted, th.Text, lit))
			})
		}),
		intro.labelled("Font", func(gtx Context) Dimensions {
			return intro.cards(gtx, &intro.termFont, len(fonts.TerminalFonts), fontCard, intro.fontCard)
		}),
		intro.labelled("Cursor", func(gtx Context) Dimensions {
			return intro.cards(gtx, &intro.cursor, len(cursorStyles), cursorCard, intro.cursorCard)
		}),
	)
}

func shellName(profile shell.Profile) string {
	if profile.ID == "cmd" {
		return "Cmd"
	}

	return strings.TrimPrefix(profile.Name, "Windows ")
}

func (intro *Intro) fontCard(gtx Context, index int, lit float32) {
	th := intro.app.Kit().Th
	family := fonts.TerminalFonts[index]
	tint := kit.Lerp(th.TextMuted, th.Text, lit)

	layout.Center.Layout(gtx, func(gtx Context) Dimensions {
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx Context) Dimensions { return intro.inFont(gtx, family, fontSample, tint, "Ag=>") }),
			layout.Rigid(kit.Gap(4)),
			layout.Rigid(func(gtx Context) Dimensions { return intro.inFont(gtx, family, th.TextSizeSmall, tint, family) }),
		)
	})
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

func (intro *Intro) security(gtx Context) Dimensions {
	ui := intro.app.Kit()
	th := ui.Th

	note := func(text string) layout.Widget {
		return func(gtx Context) Dimensions {
			return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted, MaxLines: 3}, text)
		}
	}

	if intro.app.Vault().HasPassword() {
		return intro.group(gtx, note("Your vault already has a master password. You can change it in Settings → Security."))
	}

	keyless := !intro.app.Vault().OSUnlock()
	hint := fmt.Sprintf("Optional, at least %d characters", minPassword)
	text := ""

	if keyless {
		hint, text = fmt.Sprintf("At least %d characters", minPassword), "Required here, there's no system keyring on this "+vault.Device+"."
	}

	field := func(ed *widget.Editor, hint string) layout.FlexChild {
		return layout.Rigid(func(gtx Context) Dimensions {
			return layout.Inset{Top: 8}.Layout(gtx, func(gtx Context) Dimensions {
				opts := kit.FieldOpts{Icon: icons.Lock, Hint: hint, Invalid: intro.passErr != ""}

				if ed == &intro.confirm && intro.secured() {
					opts.Trailing = func(gtx Context) Dimensions {
						return layout.Inset{Right: 4}.Layout(gtx, func(gtx Context) Dimensions { return kit.Tick(gtx, 18, th.Text, 1) })
					}
				}

				return ui.Field(gtx, ed, opts)
			})
		})
	}

	password := func(gtx Context) Dimensions {
		children := []layout.FlexChild{
			layout.Rigid(func(gtx Context) Dimensions {
				if text == "" {
					return Dimensions{}
				}

				return note(text)(gtx)
			}),
			field(&intro.password, hint),
			field(&intro.confirm, "Repeat it"),
		}

		if intro.passErr != "" {
			intro.lastErr = intro.passErr
		}

		children = append(children, layout.Rigid(func(gtx Context) Dimensions {
			return ui.Reveal(gtx, &intro.passErr, intro.passErr != "", func(gtx Context) Dimensions {
				return layout.Inset{Top: 8}.Layout(gtx, func(gtx Context) Dimensions {
					return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.Danger, MaxLines: 3}, intro.lastErr)
				})
			})
		}))

		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}

	if keyless {
		return intro.group(gtx, password, note("Windgate asks for this password every time it opens. If you forget it, Windgate can't open the vault again."))
	}

	unlock := func(gtx Context) Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx Context) Dimensions {
				return ui.Checkbox(gtx, &intro.osUnlock, "Also unlock with my "+vault.OSOwner)
			}),
			layout.Rigid(func(gtx Context) Dimensions {
				return layout.Inset{Top: 6}.Layout(gtx, note("A forgotten password can't be recovered."))
			}),
		)
	}

	return intro.group(gtx, password, unlock)
}

func (intro *Intro) servers(gtx Context) Dimensions {
	var rows []layout.Widget

	if intro.sshHosts > 0 {
		rows = append(rows, intro.importCard)
	}

	rows = append(rows, intro.labelled("Add a host", func(gtx Context) Dimensions {
		former := intro.newHost.Value
		dims := intro.cards(gtx, &intro.newHost, len(hostKinds), stackedCard, func(gtx Context, index int, lit float32) {
			th := intro.app.Kit().Th
			intro.stacked(gtx, hostKinds[index].symbol, hostKinds[index].name, kit.Lerp(th.TextMuted, th.Text, lit))
		})

		if intro.newHost.Value != former {
			intro.seeEditor = intro.newHost.Value != nothing
		}

		return dims
	}))

	return intro.group(gtx, rows...)
}

func found(count int) string {
	if count == 1 {
		return "1 host"
	}

	return fmt.Sprintf("%d hosts", count)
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
	iconTile       = 44
	iconTileCorner = 0.22
	iconTileMark   = 0.3
	iconRim        = 0.16
	iconCard       = unit.Dp(88)
	dockTile       = unit.Dp(26)
	dockGap        = unit.Dp(10)
	dockSide       = 2
	dockInk        = 0.09
	stackedCard    = unit.Dp(80)
	themeTile      = unit.Dp(70)
	fontCard       = unit.Dp(84)
	fontSample     = unit.Sp(26)
	cursorCard     = unit.Dp(56)
	cursorSample   = unit.Sp(17)
	cursorWidth    = unit.Dp(10)
	cursorHeight   = unit.Dp(20)
	cursorThin     = unit.Dp(2)
	rowGap         = 22

	chosenKey uint8 = 100
)

var (
	hostKinds = []struct {
		symbol         *icons.Icon
		name, protocol string
	}{
		{icons.Terminal, "SSH", vault.ProtocolSSH},
		{icons.LucideMonitor, "Remote Desktop", vault.ProtocolRDP},
	}
)
