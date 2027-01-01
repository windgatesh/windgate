package keychain

import (
	"io"
	"strings"

	"gioui.org/font"
	"gioui.org/io/clipboard"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/windgatesh/windgate/internal/common/icons"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/core/sshx"
	"github.com/windgatesh/windgate/internal/core/vault"
	"github.com/windgatesh/windgate/internal/desktop/base"
)

const (
	detailWidth      = 460
	detailCardPad    = unit.Dp(14)
	detailRowGap     = unit.Dp(12)
	detailGroupGap   = unit.Dp(20)
	detailLabelWidth = unit.Dp(96)
	detailKeyLines   = 8
	detailDateLayout = "2 Jan 2006, 15:04"
)

type KeyDetail struct {
	app    base.Host
	key    vault.Key
	dlg    kit.Dialog
	copy   widget.Clickable
	remove widget.Clickable
	cert   widget.Clickable
	rev    uint64
	users  []string
	gone   bool
	team   string
	locked bool
}

func NewKeyDetail(app base.Host, key vault.Key) *KeyDetail {
	return &KeyDetail{app: app, key: key}
}

func (detail *KeyDetail) Dialog() *kit.Dialog {
	return &detail.dlg
}

func (detail *KeyDetail) Layout(gtx Context) bool {
	app := detail.app
	ui := app.Kit()

	detail.refresh()

	if detail.copy.Clicked(gtx) {
		gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(detail.key.Public))})
		app.Toasts().Info("Public key copied", "Paste it into ~/.ssh/authorized_keys on the server.")
	}

	if detail.cert.Clicked(gtx) {
		detail.toggleCertificate(app)
	}

	if detail.remove.Clicked(gtx) {
		confirmDelete(app, detail.key)
	}

	return ui.Dialog(gtx, &detail.dlg, kit.DialogOpts{
		Title:    detail.key.Label,
		Subtitle: keyKind(detail.key),
		Width:    detailWidth,
		Body: func(gtx Context) Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx Context) Dimensions { return detail.facts(ui, gtx) }),
				layout.Rigid(kit.Gap(detailGroupGap)),
				layout.Rigid(func(gtx Context) Dimensions { return detail.publicKey(ui, gtx) }),
				layout.Rigid(kit.Gap(detailGroupGap)),
				layout.Rigid(func(gtx Context) Dimensions { return detail.usedBy(app, ui, gtx) }),
			)
		},
		Footer: detail.footer(ui),
	}) || detail.gone
}

func (detail *KeyDetail) footer(ui *kit.Kit) layout.Widget {
	copyKey := func(gtx Context) Dimensions {
		return ui.Button(gtx, &detail.copy, kit.Primary, icons.Copy, "Copy public key")
	}

	if detail.locked {
		return kit.Buttons(copyKey)
	}

	return kit.Buttons(
		func(gtx Context) Dimensions { return ui.Button(gtx, &detail.remove, kit.Ghost, icons.Delete, "Delete") },
		copyKey,
	)
}

func (detail *KeyDetail) refresh() {
	store := detail.app.Vault()
	rev := store.Revision()

	if rev == detail.rev && detail.rev != 0 {
		return
	}

	detail.rev = rev
	snapshot := store.Snapshot()
	detail.gone = true

	for _, key := range snapshot.Keys {
		if key.ID == detail.key.ID {
			detail.key, detail.gone = key, false
		}
	}

	detail.team, detail.locked = snapshot.TeamName(detail.key.Team), !snapshot.CanEditKey(detail.key)
	detail.users = detail.users[:0]

	for _, host := range snapshot.Hosts {
		if host.KeyID != detail.key.ID {
			continue
		}

		name := host.Label

		if name == "" {
			name = host.Address
		}

		detail.users = append(detail.users, name)
	}
}

func (detail *KeyDetail) toggleCertificate(app base.Host) {
	if detail.key.Certificate == "" {
		go attachCertificate(app, detail.key)
		return
	}

	removeCertificate(app, detail.key)
}

func (detail *KeyDetail) facts(ui *kit.Kit, gtx Context) Dimensions {
	th := ui.Th
	certificate := "None"
	certAction := "Attach…"

	if detail.key.Certificate != "" {
		certificate, certAction = "Attached", "Remove"
	}

	created := "Unknown"

	if !detail.key.Created.IsZero() {
		created = detail.key.Created.Local().Format(detailDateLayout)
	}

	rows := []layout.Widget{
		detailRow(ui, "Type", func(gtx Context) Dimensions { return ui.Badge(gtx, keyKind(detail.key), th.TextMuted) }),
		detailRow(ui, "Fingerprint", func(gtx Context) Dimensions {
			return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Mono: true, MaxLines: 2}, sshx.Fingerprint(detail.key.Public))
		}),
		detailRow(ui, "Created", func(gtx Context) Dimensions { return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall}, created) }),
		detailRow(ui, "Certificate", func(gtx Context) Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx Context) Dimensions { return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall}, certificate) }),
				layout.Rigid(func(gtx Context) Dimensions {
					if detail.locked {
						return Dimensions{}
					}

					return ui.Button(gtx, &detail.cert, kit.Ghost, nil, certAction)
				}),
			)
		}),
	}

	if detail.team != "" {
		rows = append(rows, detailRow(ui, "Team", func(gtx Context) Dimensions { return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall}, detail.team) }))
	}

	return detailCard(ui, gtx, "Details", rows...)
}

func (detail *KeyDetail) publicKey(ui *kit.Kit, gtx Context) Dimensions {
	th := ui.Th

	return detailCard(ui, gtx, "Public key", func(gtx Context) Dimensions {
		return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Mono: true, MaxLines: detailKeyLines, Color: th.TextMuted}, detail.key.Public)
	})
}

func (detail *KeyDetail) usedBy(app base.Host, ui *kit.Kit, gtx Context) Dimensions {
	th := ui.Th
	var rows []layout.Widget

	for _, name := range detail.users {
		rows = append(rows, func(gtx Context) Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx Context) Dimensions { return icons.LucideMonitor.Layout(gtx, 14, th.TextMuted) }),
				layout.Rigid(kit.Gap(8)),
				layout.Rigid(func(gtx Context) Dimensions {
					return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, MaxLines: 1}, name)
				}),
			)
		})
	}

	if len(rows) == 0 {
		rows = append(rows, func(gtx Context) Dimensions {
			return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextFaint}, "No host signs in with this key yet.")
		})
	}

	return detailCard(ui, gtx, "Used by", rows...)
}

func detailCard(ui *kit.Kit, gtx Context, title string, rows ...layout.Widget) Dimensions {
	th := ui.Th
	children := []layout.FlexChild{
		layout.Rigid(func(gtx Context) Dimensions {
			return layout.Inset{Left: 2, Bottom: 8}.Layout(gtx, func(gtx Context) Dimensions {
				return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted, Weight: font.Medium}, title)
			})
		}),
	}

	children = append(children, layout.Rigid(func(gtx Context) Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return ui.Raised(gtx, func(gtx Context) Dimensions {
			return layout.UniformInset(detailCardPad).Layout(gtx, func(gtx Context) Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				items := make([]layout.FlexChild, 0, 2*len(rows))

				for index, row := range rows {
					if index > 0 {
						items = append(items, layout.Rigid(kit.Gap(detailRowGap)))
					}

					items = append(items, layout.Rigid(row))
				}

				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, items...)
			})
		})
	}))

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func detailRow(ui *kit.Kit, label string, value layout.Widget) layout.Widget {
	th := ui.Th

	return func(gtx Context) Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx Context) Dimensions {
				gtx.Constraints.Min.X = gtx.Dp(detailLabelWidth)
				gtx.Constraints.Max.X = gtx.Constraints.Min.X
				return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted}, label)
			}),
			layout.Flexed(1, func(gtx Context) Dimensions {
				gtx.Constraints.Min.X = 0
				return value(gtx)
			}),
		)
	}
}

func keyKind(key vault.Key) string {
	return strings.ToUpper(strings.TrimPrefix(key.Type, "ssh-"))
}
