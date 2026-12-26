package onboarding

import (
	"fmt"
	"image"
	"slices"
	"time"

	"gioui.org/font"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/windgatesh/windgate/internal/common/icons"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/core/sshx"
	"github.com/windgatesh/windgate/internal/core/vault"
	"github.com/windgatesh/windgate/internal/desktop/hosts"
)

const (
	serverRow  = unit.Dp(46)
	leastRows  = 3
	mostRows   = 8
	ghostName  = unit.Dp(92)
	ghostPlace = unit.Dp(64)
	ghostLine  = unit.Dp(8)
	ghostInk   = 0.07
	addedTime  = 480 * time.Millisecond

	addKey uint8 = 160
)

type server struct {
	name, address string
	saved         bool
	order         int
	at            time.Time
	place         kit.Anim
}

func (intro *Intro) listFound() {
	for index, entry := range intro.found {
		address := entry.HostName

		if entry.User != "" && address != "" {
			address = entry.User + "@" + address
		}

		intro.servers = append(intro.servers, &server{name: entry.Alias, address: address, order: index})
	}
}

func (intro *Intro) parsedServer() (vault.Host, bool) {
	host, ok := sshx.ParseQuickConnect(intro.address.Text())

	if !ok {
		return host, false
	}

	saved := hosts.Defaults()
	saved.Address, saved.Port, saved.Username = host.Address, host.Port, sshx.User(host)
	return saved, true
}

func (intro *Intro) readServer(gtx Context) {
	submitted := entered(gtx, &intro.address)

	if !intro.addServer.Clicked(gtx) && !submitted {
		return
	}

	host, ok := intro.parsedServer()

	if !ok {
		return
	}

	intro.address.SetText("")
	target := host.Target()

	if slices.ContainsFunc(intro.servers, func(listed *server) bool { return listed.saved && listed.address == target }) {
		return
	}

	if _, err := intro.app.Vault().SaveHost(host); err != nil {
		intro.app.Toasts().Error("Couldn't save the host", err.Error())
		return
	}

	intro.servers = slices.Insert(intro.servers, 0, &server{name: host.Address, address: target, saved: true, at: gtx.Now})
}

func (intro *Intro) settled(gtx Context, listed *server, step int) float32 {
	if !listed.saved {
		return intro.arrived(gtx, listed.order, step)
	}

	return glided(gtx, gtx.Now.Sub(listed.at), addedTime)
}

func (intro *Intro) addServers(gtx Context) Dimensions {
	return intro.group(gtx, intro.serverPanel)
}

func (intro *Intro) serverPanel(gtx Context) Dimensions {
	th := intro.app.Kit().Th
	head, row, line := gtx.Dp(entryRow), gtx.Dp(serverRow), max(gtx.Dp(1), 1)
	foot := 0

	if intro.sshHosts > 0 {
		foot = head
	}

	rows := min(max((intro.room-head-foot)/row, leastRows), mostRows)
	size := image.Pt(gtx.Constraints.Max.X, max(head+rows*row+foot, min(intro.room, head+mostRows*row+foot)))

	return intro.panel(gtx, size, intro.lit(gtx, &intro.address), func(gtx Context) {
		intro.entry(gtx, &intro.address, icons.PlusOutline, "root@example.com", intro.addButton)
		list := clip.Rect(image.Rect(0, head, size.X, size.Y-foot)).Push(gtx.Ops)
		lowered(gtx, head, func(gtx Context) { intro.serverRows(gtx, rows, row) })
		list.Pop()
		kit.Rect(gtx, image.Rect(0, head, size.X, head+line), th.FieldLine)

		if foot == 0 {
			return
		}

		lowered(gtx, size.Y-foot, func(gtx Context) { intro.importRow(gtx, image.Pt(size.X, foot)) })
		kit.Rect(gtx, image.Rect(0, size.Y-foot, size.X, size.Y-foot+line), th.FieldLine)
	})
}

func (intro *Intro) addButton(gtx Context) Dimensions {
	ui := intro.app.Kit()
	_, ready := intro.parsedServer()
	shown := ui.Animated(gtx, kit.Key(&intro.addServer, addKey), kit.B2F(ready), kit.Normal)

	if !ready {
		gtx = gtx.Disabled()
	}

	return slideAcross(gtx, shown, float32(gtx.Dp(comboReach))*(1-shown), func(gtx Context) Dimensions {
		return ui.Button(gtx, &intro.addServer, kit.Primary, nil, "Add")
	})
}

func (intro *Intro) serverRows(gtx Context, rows, height int) {
	for index := range rows {
		lowered(gtx, index*height, func(gtx Context) { intro.ghostRow(gtx, index, rows, height) })
	}

	for index, listed := range intro.servers[:min(len(intro.servers), rows+1)] {
		down := int(listed.place.Animate(gtx, float32(index*height), kit.Slow))
		lowered(gtx, down, func(gtx Context) { intro.serverRow(gtx, listed, height) })
	}
}

func (intro *Intro) ghostRow(gtx Context, index, rows, height int) {
	filled := intro.app.Kit().Animated(gtx, kit.Key(&intro.servers, addKey+uint8(index)), kit.B2F(index < len(intro.servers)), kit.Slow)
	tint := kit.Fade(intro.app.Kit().Th.Text, ghostInk*(1-filled)*(1-float32(index)/float32(rows)))
	pad, icon, line := gtx.Dp(cardPad), gtx.Dp(entryIcon), gtx.Dp(ghostLine)
	middle, right := height/2, gtx.Constraints.Max.X-pad
	kit.RRect(gtx, image.Rect(pad, middle-icon/2, pad+icon, middle+icon/2), icon/4, tint)
	name := image.Rect(0, middle-line/2, gtx.Dp(ghostName), middle+line/2).Add(image.Pt(2*pad+icon, 0))
	kit.RRect(gtx, name, line/2, tint)
	kit.RRect(gtx, image.Rect(right-gtx.Dp(ghostPlace), middle-line/2, right, middle+line/2), line/2, tint)
}

func (intro *Intro) serverRow(gtx Context, listed *server, height int) {
	ui := intro.app.Kit()
	th := ui.Th
	held := intro.settled(gtx, listed, stepHosts)
	present := float32(1)

	if listed.saved {
		present = held
	}

	gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, height))

	slide(gtx, present, 0, func(gtx Context) Dimensions {
		return layout.Inset{Left: cardPad, Right: cardPad}.Layout(gtx, func(gtx Context) Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx Context) Dimensions {
					return icons.Server.Layout(gtx, entryIcon, kit.Lerp(th.TextFaint, th.Text, held))
				}),
				layout.Rigid(kit.Gap(cardPad)),
				layout.Rigid(func(gtx Context) Dimensions {
					gtx.Constraints.Min.Y = 0
					gtx.Constraints.Max.X /= 2
					return ui.Label(gtx, kit.TextStyle{Color: kit.Lerp(th.TextMuted, th.Text, held)}, listed.name)
				}),
				layout.Rigid(kit.Gap(cardPad)),
				layout.Flexed(1, func(gtx Context) Dimensions {
					gtx.Constraints.Min.Y = 0
					return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextFaint, Align: text.End}, listed.address)
				}),
				layout.Rigid(func(gtx Context) Dimensions {
					width := int(float32(gtx.Dp(26)) * held)
					defer op.Offset(image.Pt(width-gtx.Dp(18), 0)).Push(gtx.Ops).Pop()
					dims := kit.Tick(gtx, 18, th.Text, held)
					return Dimensions{Size: image.Pt(width, dims.Size.Y)}
				}),
			)
		})
	})
}

func (intro *Intro) importRow(gtx Context, size image.Point) {
	ui := intro.app.Kit()
	th := ui.Th
	click := &intro.importSSH
	hover := ui.Hover(gtx, kit.Key(click, cardKey), click.Hovered())
	done := ui.Animated(gtx, kit.Key(click, chosenKey), kit.B2F(intro.imported), kit.Normal)
	gtx.Constraints = layout.Exact(size)

	click.Layout(gtx, func(gtx Context) Dimensions {
		kit.Rect(gtx, image.Rectangle{Max: size}, kit.Fade(th.Hover, hover*(1-done)))

		if !intro.imported {
			kit.Cursor(gtx, size, pointer.CursorPointer)
		}

		return layout.Inset{Left: cardPad, Right: cardPad}.Layout(gtx, func(gtx Context) Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx Context) Dimensions {
					return icons.DownloadOutline.Layout(gtx, entryIcon, kit.Lerp(th.TextMuted, th.Text, max(hover, done)))
				}),
				layout.Rigid(kit.Gap(cardPad)),
				layout.Flexed(1, func(gtx Context) Dimensions {
					gtx.Constraints.Min.Y = 0
					return ui.Label(gtx, kit.TextStyle{Weight: font.Medium}, importLabel(intro.sshHosts, intro.imported))
				}),
				layout.Rigid(func(gtx Context) Dimensions {
					if intro.imported {
						return kit.Tick(gtx, 20, th.Text, done)
					}

					return slideAcross(gtx, 1, float32(gtx.Dp(arrowReach))*(hover-1), func(gtx Context) Dimensions {
						return icons.ArrowRight.Layout(gtx, 18, kit.Lerp(th.TextFaint, th.Text, hover))
					})
				}),
			)
		})
	})
}

func importLabel(count int, done bool) string {
	verb, noun := "Import", "hosts"

	if done {
		verb = "Imported"
	}

	if count == 1 {
		noun = "host"
	}

	return fmt.Sprintf("%s %d %s from ~/.ssh/config", verb, count, noun)
}
