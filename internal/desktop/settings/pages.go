package settings

import (
	"image"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/windgatesh/windgate/internal/common/icons"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/core/config"
	"github.com/windgatesh/windgate/internal/core/sshx"
	"github.com/windgatesh/windgate/internal/desktop/base"
	"github.com/windgatesh/windgate/internal/platform/backdrop"
	"github.com/windgatesh/windgate/internal/platform/urlhandler"
)

const (
	pageProfile = iota
	pageAppearance
	pageTerminal
	pageTriggers
	pageShortcuts
	pagePlugins
	pageSSH
	pageSecurity
	pageMCP
	pageData
	pageAbout
)

const (
	sidebarWidth     = unit.Dp(196)
	compactNavWidth  = unit.Dp(36)
	compactNavGap    = unit.Dp(16)
	compactPageWidth = unit.Dp(720)
	navRowHeight     = unit.Dp(32)
	agentRefresh     = 3 * time.Second
)

var settingsPages = []struct {
	title string
	icon  *icons.Icon
}{
	pageProfile:    {"Profile", icons.LucideUser},
	pageAppearance: {"Appearance", icons.Palette},
	pageTerminal:   {"Terminal", icons.Terminal},
	pageTriggers:   {"Triggers", icons.LucideBell},
	pageShortcuts:  {"Keyboard shortcuts", icons.Keyboard},
	pagePlugins:    {"Plugins", icons.Plugin},
	pageSSH:        {"SSH", icons.LucideCable},
	pageSecurity:   {"Security", icons.ShieldPlain},
	pageMCP:        {"MCP", icons.Sparkles},
	pageData:       {"Data", icons.Disk},
	pageAbout:      {"About", icons.Info},
}

var settingsGroups = []struct {
	title string
	pages []int
}{
	{"Account", []int{pageProfile}},
	{"General", []int{pageAppearance, pageTerminal, pageTriggers, pageShortcuts, pagePlugins}},
	{"SSH and security", []int{pageSSH, pageSecurity, pageMCP}},
	{"Windgate", []int{pageData, pageAbout}},
}

func (dialog *Dialog) sidebar(app base.Host, gtx Context) Dimensions {
	ui := app.Kit()
	th := ui.Th
	width := gtx.Dp(sidebarWidth)

	if dialog.compact {
		width = gtx.Dp(compactNavWidth)
	}

	gtx.Constraints.Min.X, gtx.Constraints.Max.X = width, width

	var children []layout.FlexChild
	top, chosen := 0, 0

	for gi, settingsGroup := range settingsGroups {
		children = append(children, layout.Rigid(func(gtx Context) Dimensions {
			above := unit.Dp(18)

			if gi == 0 {
				above = 0
			}

			if dialog.compact {
				dims := Dimensions{Size: image.Pt(width, gtx.Dp(above/2))}
				top += dims.Size.Y
				return dims
			}

			dims := layout.Inset{Top: above, Left: 10, Bottom: 6}.Layout(gtx, func(gtx Context) Dimensions {
				return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextFaint, Weight: font.Medium}, settingsGroup.title)
			})
			top += dims.Size.Y
			return dims
		}))

		for _, page := range settingsGroup.pages {
			children = append(children, layout.Rigid(func(gtx Context) Dimensions {
				if page == dialog.page {
					chosen = top
				}

				dims := dialog.navItem(app, gtx, page, width)
				top += dims.Size.Y
				return dims
			}))
		}
	}

	macro := op.Record(gtx.Ops)
	dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	call := macro.Stop()
	pill := int(dialog.pill.Animate(gtx, float32(chosen), kit.Slow))
	kit.RRect(gtx, image.Rect(0, pill, width, pill+gtx.Dp(navRowHeight)), gtx.Dp(th.RadiusSmall), th.Selection)
	call.Add(gtx.Ops)
	return dims
}

func (dialog *Dialog) navItem(app base.Host, gtx Context, index, width int) Dimensions {
	ui := app.Kit()
	th := ui.Th
	pg := settingsPages[index]
	click := &dialog.pages[index]
	on := ui.Animated(gtx, kit.Key(click, navChosen), kit.B2F(dialog.page == index), kit.Normal)
	hover := ui.Hover(gtx, kit.Key(click, navHover), click.Hovered())

	return click.Layout(gtx, func(gtx Context) Dimensions {
		size := image.Pt(width, gtx.Dp(navRowHeight))

		kit.RRect(gtx, image.Rectangle{Max: size}, gtx.Dp(th.RadiusSmall), kit.Fade(th.Hover, hover*(1-on)))

		gtx.Constraints = layout.Exact(size)

		if dialog.compact {
			tint := kit.Lerp(kit.Lerp(th.TextFaint, th.TextMuted, hover), th.Accent, on)
			layout.Center.Layout(gtx, func(gtx Context) Dimensions { return pg.icon.Layout(gtx, 16, tint) })
			kit.Cursor(gtx, size, pointer.CursorPointer)
			return Dimensions{Size: size}
		}

		layout.Inset{Left: 10}.Layout(gtx, func(gtx Context) Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx Context) Dimensions {
					return pg.icon.Layout(gtx, 16, kit.Lerp(kit.Lerp(th.TextFaint, th.TextMuted, hover), th.Accent, on))
				}),
				layout.Rigid(kit.Gap(10)),
				layout.Rigid(func(gtx Context) Dimensions {
					gtx.Constraints.Min.Y = size.Y
					return layout.W.Layout(gtx, func(gtx Context) Dimensions {
						return ui.Label(gtx, kit.TextStyle{Color: kit.Lerp(th.TextMuted, th.Text, max(hover, on))}, pg.title)
					})
				}),
			)
		})
		kit.Cursor(gtx, size, pointer.CursorPointer)
		return Dimensions{Size: size}
	})
}

func (dialog *Dialog) content(app base.Host, gtx Context) Dimensions {
	section := page{ui: app.Kit()}
	var children []layout.FlexChild

	switch dialog.page {
	case pageProfile:
		children = dialog.profilePage(app, section)
	case pageAppearance:
		children = dialog.appearancePage(app, section)
	case pageTerminal:
		children = dialog.terminalPage(app, section)
	case pageTriggers:
		children = append([]layout.FlexChild{section.header(settingsPages[pageTriggers].title)}, dialog.triggersPage(app, gtx)...)
	case pageShortcuts:
		children = dialog.shortcutsPage(section)
	case pagePlugins:
		children = dialog.pluginsPage(app, section)
	case pageSSH:
		children = dialog.sshPage(section, gtx.Now)
	case pageSecurity:
		children = dialog.securityPage(app, section)
	case pageMCP:
		children = dialog.mcpPage(app, section)
	case pageData:
		children = dialog.dataPage(app, section)
	case pageAbout:
		children = append([]layout.FlexChild{section.header(settingsPages[pageAbout].title)}, dialog.aboutPage(app, section)...)
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (dialog *Dialog) appearancePage(app base.Host, page page) []layout.FlexChild {
	glass := backdrop.Supported() && backdropKinds[dialog.backdrop.Value] != config.BackdropNone

	window := []layout.Widget{
		page.item("Density", "", page.segmented(&dialog.density, []string{"Compact", "Normal", "Comfortable"})),
		page.item("Corners", "", page.segmented(&dialog.corners, []string{"Sharp", "Normal", "Round"})),
		page.item("App icon", "", page.segmented(&dialog.appIcon, []string{"Dark", "Light"})),
	}

	if backdrop.Supported() {
		window = append(window, page.item("Background", "Let the desktop show through, blurred, behind the app.", page.segmented(&dialog.backdrop, []string{"Solid", "Mica", "Acrylic"})))
	}

	if glass {
		window = append(window, page.item("Frame opacity", "Sidebar, icon bar and tab bar.", dialog.slider(page, &dialog.frameOpacity, percentSlider)))
	}

	terminal := []layout.Widget{
		page.item("Font", "", page.choose(&dialog.termFont, dialog.fontNames)),
		page.item("Size", "", dialog.slider(page, &dialog.fontSize, fontSizeSlider)),
		page.item("Line height", "", dialog.slider(page, &dialog.lineHeight, lineHeightSlider)),
		page.item("Ligatures", "Join character pairs like -> and != in fonts that support it.", page.toggle(&dialog.ligs)),
		page.item("Color scheme", "The theme's palette, a classic scheme or one you imported.", nil),
		dialog.schemeGrid(page),
		dialog.schemeTools(page),
	}

	terminal = append(terminal, dialog.termImageRows(page)...)

	if glass {
		terminal = append(terminal, page.item("Terminal opacity", "100 % keeps the terminal solid. Lower it to see the blur behind the text.", dialog.slider(page, &dialog.termOpacity, percentSlider)))
	}

	terminal = append(terminal,
		page.item("Cursor", "", page.segmented(&dialog.cur, []string{"Block", "Bar", "Underline"})),
		page.item("Blinking cursor", "", page.toggle(&dialog.blink)),
	)

	hosts := []layout.Widget{
		page.item("Icons", "", page.segmented(&dialog.hostIcon, []string{"Operating system", "Terminal"})),
	}

	if hostIconModes[dialog.hostIcon.Value] == config.HostIconsOS {
		hosts = append(hosts, page.item("Icon colors", "", page.segmented(&dialog.hostTint, []string{"Color", "Monochrome"})))
	}

	hosts = append(hosts, page.item("Hide IP addresses", "Blur addresses on screen, for screenshots and streaming.", page.toggle(&dialog.hideIPs)))

	return []layout.FlexChild{
		page.group("Theme",
			page.block(func(gtx Context) Dimensions {
				if name, clicked := dialog.themes.Clicked(gtx); clicked {
					dialog.theme = name
				}

				return dialog.themes.Layout(gtx, page.ui, dialog.theme)
			}),
			page.item("Accent color", "", func(gtx Context) Dimensions { return dialog.swatches(app, gtx) }),
		),
		page.group("Window", window...),
		page.group("Terminal", terminal...),
		page.group("Tabs",
			page.item("Style", "", page.segmented(&dialog.tabStyle, []string{"Classic", "Pill", "Underline"})),
			page.item("Icons", "", page.toggle(&dialog.tabIcons)),
			page.item("Activity", "Brighten a background tab when its terminal prints something new.", page.toggle(&dialog.tabActivity)),
		),
		page.group("Hosts", hosts...),
	}
}

func (dialog *Dialog) terminalPage(app base.Host, page page) []layout.FlexChild {
	names := make([]string, len(app.Profiles()))

	for index, pr := range app.Profiles() {
		names[index] = pr.Name
	}

	return []layout.FlexChild{
		page.header(settingsPages[pageTerminal].title),
		page.group("Shell",
			page.item("Default shell", "", page.choose(&dialog.shell, names)),
			page.item("Reopen tabs on start", "", page.toggle(&dialog.restore)),
		),
		page.group("Output",
			page.item("Highlight", "Color IPs, URLs, paths, dates and errors.", page.toggle(&dialog.hl)),
			page.item("Scrollback", "", dialog.slider(page, &dialog.scrollback, scrollbackSlider)),
		),
		page.group("Clipboard",
			page.item("Copy on select", "", page.toggle(&dialog.copySel)),
			page.item("Programs can copy", "When a program in the terminal asks to set the clipboard.", page.segmented(&dialog.clip, []string{"Ask", "Allow", "Block"})),
		),
		page.group("Broadcast",
			page.item("Leave out", "Hosts with these tags start excluded when you type into every pane. Click a pane's label to include it anyway.", page.field(&dialog.skipTags, "prod, production", wideField)),
		),
	}
}

func (dialog *Dialog) agentStatus(now time.Time) string {
	if now.Sub(dialog.agentAt) < agentRefresh && dialog.agent != "" {
		return dialog.agent
	}

	dialog.agent, dialog.agentAt = "Not detected. Start the “OpenSSH Authentication Agent” service, Pageant, 1Password or Bitwarden.", now

	if path, ok := sshx.AgentPath(""); ok {
		dialog.agent = "Found " + sshx.AgentName(path) + "."
	}

	return dialog.agent
}

func (dialog *Dialog) sshPage(page page, now time.Time) []layout.FlexChild {
	agent := dialog.agentStatus(now)

	children := []layout.FlexChild{
		page.header(settingsPages[pageSSH].title),
		page.group("Connections",
			page.item("Keep-alive", "Seconds between keep-alive messages, so idle sessions stay open. 0 turns them off.", page.field(&dialog.keepAlive, "30", fieldWidth)),
			page.item("Confirm on quit", "Ask before closing Windgate while SSH sessions or tunnels are open.", page.toggle(&dialog.confirm)),
			page.item("SSH agent", agent, nil),
		),
		page.group("Files",
			page.item("Open SFTP on connect", "Show the server's files when you connect to a host. Each host can choose otherwise in its options.", page.toggle(&dialog.sftpOpen)),
			page.item("Upload animation", "", page.choose(&dialog.uploadEffect, effectLabels())),
			page.block(func(gtx Context) Dimensions { return dialog.effectPreview(page.ui, gtx) }),
		),
		page.group("Known hosts",
			page.item("Read known_hosts", "Trust servers already in ~/.ssh/known_hosts and respect its @revoked lines.", page.toggle(&dialog.sec.readKnown)),
			page.item("Write known_hosts", "Add the server keys you accept to ~/.ssh/known_hosts too.", page.toggle(&dialog.sec.writeKnown)),
		),
	}

	if urlhandler.Supported {
		children = append(children, page.group("Links",
			page.item("Open ssh:// links", "ssh:// and sftp:// links open in Windgate. "+urlhandler.Hint, page.toggle(&dialog.links)),
		))
	}

	return children
}

func (dialog *Dialog) shortcutsPage(page page) []layout.FlexChild {
	ui := page.ui
	rows := make([]layout.Widget, len(keymap))

	for index, km := range keymap {
		rows[index] = page.item(km[0], "", func(gtx Context) Dimensions {
			return shortcutChoices(gtx, ui, strings.Split(km[1], shortcutBetween))
		})
	}

	return []layout.FlexChild{page.header(settingsPages[pageShortcuts].title), page.group("", rows...)}
}

const shortcutBetween = " / "

func shortcutChoices(gtx Context, ui *kit.Kit, choices []string) Dimensions {
	children := make([]layout.FlexChild, 0, 2*len(choices))

	for index, choice := range choices {
		if index > 0 {
			children = append(children, layout.Rigid(func(gtx Context) Dimensions {
				return layout.Inset{Left: 8, Right: 8}.Layout(gtx, func(gtx Context) Dimensions {
					return ui.Label(gtx, kit.TextStyle{Size: ui.Th.TextSizeSmall, Color: ui.Th.TextFaint}, "/")
				})
			}))
		}

		children = append(children, layout.Rigid(func(gtx Context) Dimensions { return ui.Shortcut(gtx, choice) }))
	}

	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
}

const (
	navChosen uint8 = iota + 100
	navHover
)
