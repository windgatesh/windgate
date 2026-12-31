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

	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/core/privacy"
	"github.com/windgatesh/windgate/internal/core/sshconfig"
	"github.com/windgatesh/windgate/internal/core/sshx"
	"github.com/windgatesh/windgate/internal/core/vault"
	"github.com/windgatesh/windgate/internal/desktop/hosts"
)

const (
	serverRow   = 136
	serverText  = 104
	serverRows  = 3
	serverLift  = 1
	entryDrop   = 0.14
	serverOff   = 0.24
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
	at            time.Time
}

type servers struct {
	list          []*server
	first         int
	line          line
	addedAt       time.Time
	top, scrolled kit.Anim
	slot          kit.Anim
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

	servers.list = append(servers.list, &server{name: host.Address, address: target, host: host, typed: true, at: now})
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

func (intro *Intro) addServer(now time.Time) bool {
	if !intro.servers.add(strings.TrimSpace(intro.servers.line.text()), now) {
		intro.servers.line.shake(now)
		return false
	}

	intro.servers.line.clear()
	intro.refocus = true
	return true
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

	slot := servers.slot.Animate(gtx, float32(count), wheelTime)
	intro.drawEntry(gtx, top+(slot+entryDrop*min(slot, 1))*row, ink, live)
}

func (intro *Intro) drawServer(gtx Context, listed *server, center float32, ink color.NRGBA, live bool) {
	page, half := intro.page, serverRow*intro.page.giant/2
	hovered := live && intro.stage.hovers(listed)
	hover, off := intro.lit(gtx, listed, hoverKey, hovered), intro.lit(gtx, listed, chosenKey, listed.off)
	hand := intro.giant(serverText).fitted(intro.disguised(listed.name), page.room())
	left := page.left

	if listed.typed {
		grown := glided(gtx, gtx.Now.Sub(listed.at), addedTime)
		left += fieldPad * page.giant * (1 - grown)
		hand.size *= mix(float32(fieldText)/serverText, 1, grown)
	}

	width := intro.write(gtx, hand, listed.name, f32.Pt(left, center), kit.Fade(ink, mix(1, mix(serverOff, serverHover, hover), off)))
	area := image.Rect(int(left), int(center-half), int(left+width), int(center+half))
	intro.stage.offer(live, target{area: area, owner: listed, act: func(Context, float32) { listed.off = !listed.off }})

	if hover <= 0 || listed.address == "" || listed.address == listed.name {
		return
	}

	small := intro.giant(addressText)
	small.size, small.tracking = addressText*page.small, 0
	across := left + width + (addressGap-10*(1-hover))*page.small
	tint := kit.Fade(ink, addressInk*hover)

	intro.write(gtx, small, listed.address, f32.Pt(across, center), tint)
}

func (intro *Intro) disguised(value string) string {
	if !intro.app.Kit().HideIPs {
		return value
	}

	shown, _ := privacy.Disguise(value)
	return shown
}

func (intro *Intro) write(gtx Context, hand hand, value string, place f32.Point, tint color.NRGBA) (width float32) {
	if !intro.app.Kit().HideIPs {
		return hand.write(gtx, value, place, tint)
	}

	shown, spans := privacy.Disguise(value)
	runes, from, half := []rune(shown), 0, hand.size/2

	for _, span := range spans {
		width += hand.write(gtx, string(runes[from:span.Start]), place.Add(f32.Pt(width, 0)), tint)
		_, covered := hand.spell(string(runes[span.Start:span.End]))
		left := place.X + width
		intro.app.Kit().Cover(gtx, image.Rect(int(left), int(place.Y-half), int(left+covered), int(place.Y+half)), tint)
		width += covered
		from = span.End
	}

	return width + hand.write(gtx, string(runes[from:]), place.Add(f32.Pt(width, 0)), tint)
}

func (intro *Intro) drawEntry(gtx Context, center float32, ink color.NRGBA, live bool) {
	intro.drawField(gtx, field{
		line:   &intro.servers.line,
		hint:   serverShape,
		hintAt: intro.servers.addedAt.Add(lineWait),
		action: action{name: "Add", filled: true, act: func(gtx Context) { intro.addServer(gtx.Now) }},
	}, center, ink, live)
}
