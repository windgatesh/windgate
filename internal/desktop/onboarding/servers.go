package onboarding

import (
	"image"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/op"

	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/core/sshconfig"
	"github.com/windgatesh/windgate/internal/core/sshx"
	"github.com/windgatesh/windgate/internal/core/vault"
	"github.com/windgatesh/windgate/internal/desktop/hosts"
)

const (
	serverRow   = 136
	serverText  = 104
	serverRows  = 4
	serverLift  = 1.5
	serverOff   = 0.24
	serverHint  = 0.24
	hintLit     = 0.34
	serverHover = 0.5
	addressText = 22
	addressGap  = 28
	addressInk  = 0.6
	addedTime   = 620 * time.Millisecond
	lineWait    = 260 * time.Millisecond
	serverShape = "user@server"
)

type server struct {
	name, address string
	host          vault.Host
	typed, off    bool
	lead          string
	at            time.Time
}

type servers struct {
	list          []*server
	first         int
	line          line
	addedAt       time.Time
	top, scrolled kit.Anim
}

func (servers *servers) find(store *vault.Vault) {
	home, err := os.UserHomeDir()

	if err != nil {
		return
	}

	known := map[string]struct{}{}

	for _, host := range store.Snapshot().Hosts {
		known[host.Label] = struct{}{}
	}

	parsed, _ := sshconfig.Parse(filepath.Join(home, ".ssh", "config"))

	for _, entry := range parsed.Entries {
		if _, saved := known[entry.Alias]; saved {
			continue
		}

		address := entry.HostName

		if entry.User != "" && address != "" {
			address = entry.User + "@" + address
		}

		servers.list = append(servers.list, &server{name: entry.Alias, address: address})
	}

	servers.first = servers.most()
}

func (servers *servers) most() int {
	return max(len(servers.list)-serverRows, 0)
}

func (servers *servers) scroll(direction int) {
	servers.first = min(max(servers.first+direction, 0), servers.most())
}

func (servers *servers) add(typed string, now time.Time) bool {
	parsed, ok := sshx.ParseQuickConnect(typed)

	if !ok || strings.ContainsAny(parsed.Address, "@ ") {
		return false
	}

	host := hosts.Defaults()
	host.Address, host.Port, host.Username = parsed.Address, parsed.Port, sshx.User(parsed)
	target := host.Target()

	if slices.ContainsFunc(servers.list, func(listed *server) bool { return listed.typed && listed.address == target }) {
		return false
	}

	lead, _, _ := strings.Cut(typed, host.Address)
	servers.list = append(servers.list, &server{name: host.Address, address: target, host: host, typed: true, lead: lead, at: now})
	servers.first, servers.addedAt = servers.most(), now
	return true
}

func (servers *servers) coming() (typed []vault.Host, aliases []string) {
	for _, listed := range servers.list {
		switch {
		case listed.off:
		case listed.typed:
			typed = append(typed, listed.host)
		default:
			aliases = append(aliases, listed.name)
		}
	}

	return typed, aliases
}

func (intro *Intro) addServer(now time.Time) {
	if !intro.servers.add(strings.TrimSpace(intro.servers.line.text()), now) {
		intro.servers.line.shake(now)
		return
	}

	intro.servers.line.clear()
	intro.refocus = true
}

func (intro *Intro) saveServers() {
	typed, aliases := intro.servers.coming()

	for _, host := range typed {
		if _, err := intro.app.Vault().SaveHost(host); err != nil {
			intro.app.Toasts().Error("Couldn't save the host", err.Error())
			break
		}
	}

	if len(aliases) > 0 {
		intro.app.ImportSSHHosts(aliases)
	}
}

func (intro *Intro) drawServers(gtx Context, ink color.NRGBA, live bool) {
	servers, page := &intro.servers, intro.page
	row := serverRow * page.giant
	count := min(len(servers.list), serverRows)
	top := page.center() - row*servers.top.Animate(gtx, min(float32(count)/2, serverLift), wheelTime)
	scrolled := servers.scrolled.Animate(gtx, float32(servers.first), wheelTime)

	for index, listed := range servers.list {
		slot := float32(index) - scrolled

		if slot <= -2 || slot >= serverRows {
			continue
		}

		shown := 1 - min(max(slot-serverRows+1, 0), 1)

		if listed.typed && gtx.Now.Sub(listed.at) < wheelTime {
			shown = 1
		}

		if slot < 0 {
			shown = along(1, farInk, 0, 0, -slot)
		}

		intro.drawServer(gtx, listed, top+slot*row, kit.Fade(ink, shown), live && slot > -0.5)
	}

	intro.drawEntry(gtx, top+min(float32(len(servers.list))-scrolled, serverRows)*row, ink, live)
}

func (intro *Intro) drawServer(gtx Context, listed *server, center float32, ink color.NRGBA, live bool) {
	page, half := intro.page, serverRow*intro.page.giant/2
	hovered := live && intro.stage.hovers(listed)
	hover, off := intro.lit(gtx, listed, hoverKey, hovered), intro.lit(gtx, listed, chosenKey, listed.off)
	name := intro.redacted(listed.name)
	hand := intro.giant(serverText).fitted(name, page.room())
	left := page.left

	if listed.lead != "" {
		moved := glided(gtx, gtx.Now.Sub(listed.at), addedTime)
		_, lead := hand.spell(listed.lead)
		left += lead * (1 - moved)
		hand.write(gtx, listed.lead, f32.Pt(page.left-lead*moved/2, center), kit.Fade(ink, 1-min(moved*2, 1)))
	}

	width := hand.write(gtx, name, f32.Pt(left, center), kit.Fade(ink, mix(1, mix(serverOff, serverHover, hover), off)))
	area := image.Rect(int(left), int(center-half), int(left+width), int(center+half))
	intro.stage.offer(live, target{area: area, owner: listed, act: func(Context, float32) { listed.off = !listed.off }})

	if hover <= 0 || listed.address == "" || listed.address == listed.name {
		return
	}

	small := intro.giant(addressText)
	small.size, small.tracking = addressText*page.small, 0
	across := left + width + (addressGap-10*(1-hover))*page.small
	small.write(gtx, intro.redacted(listed.address), f32.Pt(across, center), kit.Fade(ink, addressInk*hover))
}

func (intro *Intro) redacted(value string) string {
	if redact := intro.app.Kit().Redact; redact != nil {
		return redact(value)
	}

	return value
}

func (intro *Intro) drawEntry(gtx Context, center float32, ink color.NRGBA, live bool) {
	line, page := &intro.servers.line, intro.page

	if live {
		line.listen(gtx, intro.app.Kit())
	}

	arrived := glided(gtx, gtx.Now.Sub(intro.servers.addedAt)-lineWait, addedTime)
	room := page.room() - forwardSide*page.small - page.left/2
	value, hand := line.text(), intro.giant(serverText)
	letters, width := hand.spell(value)

	if value == "" {
		letters = nil
		width = 0
	}

	fit := line.shrink(gtx, width, room)
	left := page.left + line.shaken(gtx, page)
	defer op.Affine(f32.AffineId().Scale(f32.Point{}, f32.Pt(fit, fit)).Offset(f32.Pt(left, center))).Push(gtx.Ops).Pop()
	half := serverRow * page.giant / 2
	area := image.Rect(int(page.left), int(center-half), int(page.left+room), int(center+half))
	intro.stage.offer(live, target{area: area, owner: line, typing: true, act: func(gtx Context, across float32) {
		rune := caretRune(letters, line.editor.Len(), across/fit)
		line.editor.SetCaret(rune, rune)
	}})

	if value == "" {
		lit := intro.lit(gtx, line, hoverKey, gtx.Focused(&line.editor))
		hand.write(gtx, serverShape, f32.Point{}, kit.Fade(ink, mix(serverHint, hintLit, lit)*arrived))
	}

	place := func(rune int) float32 { return caretPlace(letters, width, rune) }
	line.drawSelection(gtx, hand.size, place, ink)

	for _, letter := range letters {
		hand.paint(gtx, letter, f32.Pt(letter.left, baseline*hand.size), ink)
	}

	caret, _ := line.editor.Selection()
	line.drawCaret(gtx, hand.size, place(caret), kit.Fade(ink, arrived))
}
