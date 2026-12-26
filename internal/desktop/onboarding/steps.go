package onboarding

import (
	"fmt"
	"image"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/windgatesh/windgate/internal/common/fonts"
	"github.com/windgatesh/windgate/internal/common/icons"
	"github.com/windgatesh/windgate/internal/common/keys"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/common/mark"
	"github.com/windgatesh/windgate/internal/common/theme"
	"github.com/windgatesh/windgate/internal/core/config"
	"github.com/windgatesh/windgate/internal/core/vault"
)

func (intro *Intro) look(gtx Context) Dimensions {
	current := intro.app.Settings().Theme
	rows := make([]layout.FlexChild, 0, len(theme.Names)/2+2)

	for start := 0; start < len(theme.Names); start += 2 {
		choice := func(index int) layout.FlexChild {
			return layout.Flexed(1, func(gtx Context) Dimensions {
				if index >= len(theme.Names) {
					return Dimensions{}
				}

				return intro.themeChoice(gtx, &intro.themes[index], theme.Names[index], theme.Labels[index], theme.Names[index] == current)
			})
		}

		rows = append(rows, layout.Rigid(intro.rise(firstRow+start/4, func(gtx Context) Dimensions {
			return layout.Flex{}.Layout(gtx, choice(start), layout.Rigid(kit.Gap(6)), choice(start+1))
		})))
	}

	rows = append(rows, layout.Rigid(kit.Gap(20)), layout.Rigid(intro.rise(firstRow+3, intro.row("App icon", "", func(gtx Context) Dimensions {
		return layout.Flex{}.Layout(gtx,
			layout.Rigid(func(gtx Context) Dimensions { return intro.iconChoice(gtx, &intro.iconDark, false) }),
			layout.Rigid(kit.Gap(10)),
			layout.Rigid(func(gtx Context) Dimensions { return intro.iconChoice(gtx, &intro.iconLight, true) }),
		)
	}))))

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func (intro *Intro) themeChoice(gtx Context, clk *widget.Clickable, name, label string, selected bool) Dimensions {
	ui := intro.app.Kit()
	th := ui.Th
	colors := theme.New(name)
	on := ui.Animated(gtx, kit.Key(clk, chosenKey), kit.B2F(selected), kit.Normal)
	hover := ui.Hover(gtx, kit.Key(clk, chosenKey+1), clk.Hovered())

	return clk.Layout(gtx, func(gtx Context) Dimensions {
		size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(choiceHeight))
		kit.RRect(gtx, image.Rectangle{Max: size}, gtx.Dp(choiceRadius), kit.Fade(th.Text, 0.09*on+0.04*hover*(1-on)))
		gtx.Constraints = layout.Exact(size)
		return layout.Inset{Left: 12, Right: 12}.Layout(gtx, func(gtx Context) Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx Context) Dimensions {
					return ui.Label(gtx, kit.TextStyle{Color: kit.Lerp(th.TextMuted, th.Text, max(on, hover)), MaxLines: 1}, label)
				}),
				layout.Rigid(func(gtx Context) Dimensions {
					swatch := image.Rect(0, 0, gtx.Dp(26), gtx.Dp(16))
					kit.RRect(gtx, swatch, gtx.Dp(5), colors.Editor)
					dot := gtx.Dp(6)
					at := image.Pt((swatch.Max.X-dot)/2, (swatch.Max.Y-dot)/2)
					kit.RRect(gtx, image.Rectangle{Min: at, Max: at.Add(image.Pt(dot, dot))}, gtx.Dp(2), colors.Accent)
					kit.Border(gtx, swatch, gtx.Dp(5), 1, kit.Fade(th.Text, 0.22))
					return Dimensions{Size: swatch.Max}
				}),
			)
		})
	})
}

func (intro *Intro) iconChoice(gtx Context, clk *widget.Clickable, light bool) Dimensions {
	th := intro.app.Kit().Th
	selected := (intro.app.Settings().AppIcon == config.AppIconLight) == light

	return clk.Layout(gtx, func(gtx Context) Dimensions {
		side := gtx.Dp(iconTile)
		ring := gtx.Dp(iconRing)
		radius := int(float32(side) * iconTileCorner)
		outer := image.Rect(0, 0, side+2*ring, side+2*ring)
		line, width := th.Border, float32(1)

		switch {
		case selected:
			line, width = th.Accent, 2
		case clk.Hovered():
			line = th.TextMuted
		}

		kit.Border(gtx, outer, radius+ring, width, line)

		tile := op.Offset(image.Pt(ring, ring)).Push(gtx.Ops)
		plate, glyph := mark.IconColors(light)
		kit.RRect(gtx, image.Rect(0, 0, side, side), radius, plate)
		markSize := mark.Size(gtx, "", unit.Dp(float32(side)*iconTileMark/gtx.Metric.PxPerDp))
		offset := op.Offset(image.Pt((side-markSize.X)/2, (side-markSize.Y)/2)).Push(gtx.Ops)
		mark.Paint(gtx, "", unit.Dp(float32(markSize.Y)/gtx.Metric.PxPerDp), glyph)
		offset.Pop()
		tile.Pop()
		return Dimensions{Size: outer.Max}
	})
}

func (intro *Intro) terminal(gtx Context) Dimensions {
	ui := intro.app.Kit()
	names := make([]string, len(intro.app.Profiles()))

	for index, profile := range intro.app.Profiles() {
		names[index] = profile.Name
	}

	return intro.card(gtx,
		intro.row("Default shell", "Opens in every new local tab.", func(gtx Context) Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(controlWidth))
			return ui.Select(gtx, &intro.shell, names)
		}),
		intro.row("Font", "Used by every terminal.", func(gtx Context) Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(controlWidth))
			return ui.Select(gtx, &intro.termFont, fonts.TerminalFonts)
		}),
		intro.row("Cursor", "", func(gtx Context) Dimensions {
			return ui.Segmented(gtx, &intro.cursor, []string{"Block", "Bar", "Underline"})
		}),
	)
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
		return intro.card(gtx, note("Your vault already has a master password. You can change it in Settings → Security."))
	}

	keyless := !intro.app.Vault().OSUnlock()
	hint := fmt.Sprintf("At least %d characters, or leave empty", minPassword)
	text := "Optional. Asked when Windgate opens or locks."

	if keyless {
		hint, text = fmt.Sprintf("At least %d characters", minPassword), "Required here, there's no system keyring on this "+vault.Device+"."
	}

	field := func(ed *widget.Editor, hint string) layout.FlexChild {
		return layout.Rigid(func(gtx Context) Dimensions {
			return layout.Inset{Top: 8}.Layout(gtx, func(gtx Context) Dimensions {
				return ui.Field(gtx, ed, kit.FieldOpts{Icon: icons.Lock, Hint: hint, Invalid: intro.passErr != ""})
			})
		})
	}

	password := func(gtx Context) Dimensions {
		children := []layout.FlexChild{
			layout.Rigid(note(text)),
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
		return intro.card(gtx, password, note("Windgate asks for this password every time it opens. If you forget it, Windgate can't open the vault again."))
	}

	unlock := func(gtx Context) Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx Context) Dimensions {
				return ui.Checkbox(gtx, &intro.osUnlock, "Also open the vault with my "+vault.OSOwner+", without typing it")
			}),
			layout.Rigid(func(gtx Context) Dimensions {
				return layout.Inset{Top: 6}.Layout(gtx, note("If you forget the master password and turn the "+vault.OSName+" option off, Windgate can't open the vault again."))
			}),
		)
	}

	return intro.card(gtx, password, unlock)
}

func (intro *Intro) servers(gtx Context) Dimensions {
	ui := intro.app.Kit()
	th := ui.Th

	order := firstRow
	option := func(clk *widget.Clickable, ic *icons.Icon, title, text, button string, done bool) layout.FlexChild {
		order++
		return layout.Rigid(intro.rise(order, func(gtx Context) Dimensions {
			return layout.Inset{Bottom: 12}.Layout(gtx, func(gtx Context) Dimensions {
				macro := op.Record(gtx.Ops)
				dims := layout.Inset{Top: 4, Bottom: 4}.Layout(gtx, func(gtx Context) Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx Context) Dimensions { return ic.Layout(gtx, 20, th.TextMuted) }),
						layout.Rigid(kit.Gap(14)),
						layout.Flexed(1, func(gtx Context) Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(func(gtx Context) Dimensions { return ui.Label(gtx, kit.TextStyle{Weight: font.Medium}, title) }),
								layout.Rigid(kit.Gap(2)),
								layout.Rigid(func(gtx Context) Dimensions {
									return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted, MaxLines: 2}, text)
								}),
							)
						}),
						layout.Rigid(kit.Gap(12)),
						layout.Rigid(func(gtx Context) Dimensions {
							if done {
								return icons.Check.Layout(gtx, 18, th.Text)
							}

							return ui.Button(gtx, clk, kit.Secondary, nil, button)
						}),
					)
				})
				call := macro.Stop()
				call.Add(gtx.Ops)
				return dims
			})
		}))
	}

	var children []layout.FlexChild

	if intro.sshHosts > 0 {
		children = append(children, option(&intro.importSSH, icons.DownloadOutline, "Import ~/.ssh/config",
			fmt.Sprintf("I found %d hosts there. Their keys come along too.", intro.sshHosts), "Import", intro.imported))
	}

	children = append(children,
		option(&intro.addHost, icons.PlusOutline, "Add a host", "Type the address, user and how to log in.", "Add", intro.openEditor),
		layout.Rigid(intro.rise(firstRow+3, func(gtx Context) Dimensions {
			return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted, MaxLines: 2}, keys.Label("You can also skip this: local terminals work right away, and Ctrl+Shift+P connects to any user@host."))
		})),
	)

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (intro *Intro) card(gtx Context, rows ...layout.Widget) Dimensions {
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

func (intro *Intro) row(title, text string, control layout.Widget) layout.Widget {
	ui := intro.app.Kit()
	th := ui.Th

	return func(gtx Context) Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx Context) Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx Context) Dimensions { return ui.Label(gtx, kit.TextStyle{Weight: font.Medium}, title) }),
					layout.Rigid(func(gtx Context) Dimensions {
						if text == "" {
							return Dimensions{}
						}

						return layout.Inset{Top: 2}.Layout(gtx, func(gtx Context) Dimensions {
							return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted, MaxLines: 2}, text)
						})
					}),
				)
			}),
			layout.Rigid(kit.Gap(16)),
			layout.Rigid(control),
		)
	}
}

const (
	choiceHeight   = 38
	choiceRadius   = 10
	iconTile       = 40
	iconTileCorner = 0.22
	iconTileMark   = 0.28
	iconRing       = 4
	controlWidth   = 220
	rowGap         = 22

	chosenKey uint8 = 100
)
