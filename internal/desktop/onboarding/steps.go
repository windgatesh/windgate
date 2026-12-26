package onboarding

import (
	"fmt"
	"image"
	"slices"

	"gioui.org/font"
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
	ui := intro.app.Kit()

	layout.Inset{Left: cardPad, Right: cardPad}.Layout(gtx, func(gtx Context) Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx Context) Dimensions { return appTile(gtx, index == 1) }),
			layout.Rigid(kit.Gap(cardPad)),
			layout.Rigid(func(gtx Context) Dimensions {
				return ui.Label(gtx, kit.TextStyle{Weight: font.Medium, Color: kit.Lerp(ui.Th.TextMuted, ui.Th.Text, lit)}, iconNames[index])
			}),
		)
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
	profiles := make([]kit.Option, len(intro.app.Profiles()))

	for index, profile := range intro.app.Profiles() {
		profiles[index] = kit.Option{Label: profile.Name, Icon: icons.Shell(profile.ID)}
	}

	return intro.group(gtx,
		intro.labelled("Default shell", func(gtx Context) Dimensions {
			return intro.app.Kit().SelectOptions(gtx, &intro.shell, profiles)
		}),
		intro.labelled("Font", func(gtx Context) Dimensions {
			return intro.cards(gtx, &intro.termFont, len(fonts.TerminalFonts), fontCard, intro.fontCard)
		}),
		intro.labelled("Cursor", func(gtx Context) Dimensions {
			return intro.cards(gtx, &intro.cursor, len(cursorStyles), cursorCard, intro.cursorCard)
		}),
	)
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
	ui := intro.app.Kit()
	tint := kit.Lerp(ui.Th.TextMuted, ui.Th.Text, lit)

	layout.Center.Layout(gtx, func(gtx Context) Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx Context) Dimensions {
				size := image.Pt(gtx.Dp(cursorWidth), gtx.Dp(cursorHeight))
				area, thin := image.Rectangle{Max: size}, gtx.Dp(cursorThin)

				switch cursorStyles[index] {
				case config.CursorBar:
					area.Max.X = thin
				case config.CursorUnderline:
					area.Min.Y = area.Max.Y - thin
				}

				kit.Rect(gtx, area.Add(image.Pt((size.X-area.Dx())/2, 0)), tint)
				return Dimensions{Size: size}
			}),
			layout.Rigid(kit.Gap(10)),
			layout.Rigid(func(gtx Context) Dimensions {
				return ui.Label(gtx, kit.TextStyle{Weight: font.Medium, Color: tint}, cursorNames[index])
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
	var rows []layout.FlexChild

	if intro.sshHosts > 0 {
		rows = append(rows,
			layout.Rigid(intro.rise(firstRow, intro.action(&intro.importSSH, icons.DownloadOutline, "Import ~/.ssh/config", found(intro.sshHosts), intro.imported))),
			layout.Rigid(kit.Gap(cardGap)),
		)
	}

	rows = append(rows, layout.Rigid(intro.rise(firstRow+1, intro.action(&intro.addHost, icons.PlusOutline, "Add a host", "SSH or RDP", intro.openEditor))))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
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
	iconCard       = unit.Dp(76)
	fontCard       = unit.Dp(84)
	fontSample     = unit.Sp(24)
	cursorCard     = unit.Dp(48)
	cursorWidth    = unit.Dp(9)
	cursorHeight   = unit.Dp(18)
	cursorThin     = unit.Dp(2)
	rowGap         = 22

	chosenKey uint8 = 100
)

var (
	iconNames   = []string{"Dark", "Light"}
	cursorNames = []string{"Block", "Bar", "Underline"}
)
