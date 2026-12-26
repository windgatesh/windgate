package onboarding

import (
	"image"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/windgatesh/windgate/internal/common/icons"
	"github.com/windgatesh/windgate/internal/common/keys"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/common/theme"
)

const (
	showSearch = iota
	showTerminal
	showHost
	showSplit
	showLock
	shows
	nothing = -1
)

const (
	pressEvery   = 3000 * time.Millisecond
	pressWait    = 1500 * time.Millisecond
	pressTime    = 640 * time.Millisecond
	pressStagger = 90 * time.Millisecond
	restTime     = pressTime + blockCount*pressStagger
	turnLead     = 700 * time.Millisecond
	hoverLead    = 260 * time.Millisecond

	shortcutRow = unit.Dp(50)
	comboReach  = unit.Dp(10)
	splitRoom   = 300
	editorRoom  = 260
)

var shortcuts = [shows]struct {
	symbol *icons.Icon
	name   string
	keys   string
}{
	showSearch:   {icons.Search, "Search everywhere", "Ctrl+Shift+P"},
	showTerminal: {icons.Terminal, "New terminal", "Ctrl+Shift+T"},
	showHost:     {icons.PlusOutline, "New host", "Ctrl+Shift+N"},
	showSplit:    {icons.SplitRight, "Split to the right", "Ctrl+Shift+D"},
	showLock:     {icons.Lock, "Lock Windgate", "Ctrl+Shift+L"},
}

type demo struct {
	clicks [shows]widget.Clickable
	from   time.Time
	base   int
	over   int
	shown  int
	letter int
	former int
	turn   kit.Anim
	glide  kit.Anim
	split  kit.Anim
	editor kit.Anim
}

func (demo *demo) restart(now time.Time) {
	demo.from, demo.base, demo.over, demo.shown, demo.letter = now.Add(pressWait), showSearch, nothing, nothing, showSearch
	demo.former = showSearch
	demo.turn.Set(1)
}

func (demo *demo) hovered() int {
	for index := range demo.clicks {
		if demo.clicks[index].Hovered() {
			return index
		}
	}

	return nothing
}

func (demo *demo) follow(now time.Time, held bool) {
	over := demo.hovered()

	if over != demo.over && over != nothing && over != demo.letter {
		demo.base, demo.from = over, now.Add(hoverLead)
	}

	if over != demo.over && over == nothing || over != nothing && now.Sub(demo.from) > restTime {
		demo.base, demo.from = demo.letter, now.Add(-restTime)
	}

	demo.over = over

	if held || kit.Still() {
		demo.base, demo.from = max(over, showSearch), now.Add(-restTime)
	}

	since := now.Sub(demo.from)
	demo.turnTo(demo.at(since + turnLead))

	if since >= pressTime/2 {
		demo.shown = demo.at(since)
	}
}

func (demo *demo) at(since time.Duration) int {
	return (demo.base + int(max(since, 0)/pressEvery)) % shows
}

func (demo *demo) turnTo(letter int) {
	if letter == demo.letter {
		return
	}

	demo.former, demo.letter = demo.letter, letter
	demo.turn.Set(0)
}

func (intro *Intro) followDemo(gtx Context) {
	former := intro.demo.shown
	intro.demo.follow(gtx.Now, intro.pressedKeys)

	if intro.demo.shown == showTerminal && former != showTerminal {
		intro.replica.typedAt = gtx.Now.Add(-typeWait / 2)
	}
}

func (intro *Intro) showing(show int) bool {
	return intro.step == stepDone && !intro.Leaving() && intro.demo.shown == show
}

func (intro *Intro) shortcuts(gtx Context) Dimensions {
	height := gtx.Dp(shortcutRow)
	width := gtx.Constraints.Max.X
	spot := intro.demo.glide.Animate(gtx, float32(intro.demo.letter), kit.Slow)
	th := intro.app.Kit().Th
	marker := image.Rect(0, 0, width, height).Add(image.Pt(0, int(spot*float32(height)+0.5)))

	intro.rise(firstRow+intro.demo.letter, func(gtx Context) Dimensions {
		kit.RRect(gtx, marker, gtx.Dp(th.Radius), th.Selection)
		return Dimensions{}
	})(gtx)

	rows := make([]layout.FlexChild, 0, shows)

	for index := range shortcuts {
		rows = append(rows, layout.Rigid(intro.rise(firstRow+index, func(gtx Context) Dimensions { return intro.shortcut(gtx, index, height) })))
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func (intro *Intro) shortcut(gtx Context, index, height int) Dimensions {
	ui := intro.app.Kit()
	th := ui.Th
	click := &intro.demo.clicks[index]
	lit := ui.Animated(gtx, kit.Key(click, chosenKey), kit.B2F(intro.demo.letter == index), kit.Normal)
	tint := kit.Lerp(th.TextMuted, th.Text, lit)

	return click.Layout(gtx, func(gtx Context) Dimensions {
		gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, height))
		return layout.Inset{Left: 14, Right: 14}.Layout(gtx, func(gtx Context) Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx Context) Dimensions { return shortcuts[index].symbol.Layout(gtx, 18, tint) }),
				layout.Rigid(kit.Gap(14)),
				layout.Flexed(1, func(gtx Context) Dimensions {
					return ui.Label(gtx, kit.TextStyle{Weight: font.Medium, Color: tint}, shortcuts[index].name)
				}),
				layout.Rigid(func(gtx Context) Dimensions { return intro.combination(gtx, shortcuts[index].keys, lit) }),
			)
		})
	})
}

func (intro *Intro) combination(gtx Context, shortcut string, lit float32) Dimensions {
	ui := intro.app.Kit()
	names := strings.Split(keys.Label(shortcut), "+")
	last := len(names) - 1

	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx Context) Dimensions {
			return slideAcross(gtx, lit, float32(gtx.Dp(comboReach))*(1-lit), func(gtx Context) Dimensions { return ui.Keycaps(gtx, names[:last]...) })
		}),
		layout.Rigid(kit.Gap(4)),
		layout.Rigid(func(gtx Context) Dimensions { return ui.Keycaps(gtx, names[last]) }),
	)
}

func (intro *Intro) splitPane(gtx Context, th *theme.Theme) {
	shown := intro.demo.split.Animate(gtx, kit.B2F(intro.showing(showSplit)), kit.Slow)

	if shown <= 0 {
		return
	}

	left := float32(replicaWidth) - splitRoom*shown
	kit.Rect(gtx, box(left, replicaTop, splitRoom, replicaHeight), theme.Solid(th.Background))
	kit.Rect(gtx, box(left, replicaTop, 1, replicaHeight), th.Divider)
	start := left + termLeft - replicaSide
	start += intro.termText(gtx, start, termTop, th.ANSI[ansiGreen], "deploy@"+shortName(intro.hosts()[0].name))
	intro.termText(gtx, start, termTop, th.Foreground, ":~$ ")
}

func (intro *Intro) hostPanel(gtx Context, th *theme.Theme) {
	shown := intro.demo.editor.Animate(gtx, kit.B2F(intro.showing(showHost) || intro.step == stepHosts && intro.seeEditor), kit.Slow)

	if shown <= 0 {
		return
	}

	title := "New host"

	if intro.step == stepHosts && intro.newHost.Value != nothing {
		title = hostKinds[intro.newHost.Value].name
	}

	left := float32(replicaWidth) - editorRoom*shown
	kit.Rect(gtx, box(left, replicaTop, editorRoom, replicaHeight), theme.Solid(th.Window))
	kit.Rect(gtx, box(left, replicaTop, 1, replicaHeight), th.Divider)
	intro.words(gtx, left+20, replicaTop+20, kit.TextStyle{Size: th.TextSizeLarge, Weight: font.SemiBold}, title)
	corner := box(0, 0, lockRound, 0).Dx()

	for index, name := range []string{"Name", "Address", "User"} {
		top := replicaTop + 64 + float32(index)*66
		intro.words(gtx, left+20, top, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted}, name)
		field := box(left+20, top+22, editorRoom-40, 32)
		kit.RRect(gtx, field, corner, th.Field)
		kit.Border(gtx, field, corner, replicaDetail, th.FieldLine)
	}

	kit.RRect(gtx, box(left+20, replicaTop+272, editorRoom-40, 34), corner, th.Accent)
	intro.words(gtx, left+editorRoom/2-16, replicaTop+280, kit.TextStyle{Color: th.OnAccent, Weight: font.Medium}, "Save")
}

func (intro *Intro) lastKey(gtx Context, area image.Rectangle, label func(gtx Context, value string)) {
	demo := &intro.demo
	turned := demo.turn.Animate(gtx, 1, kit.Normal)
	letter := func(index int) string { return shortcuts[index].keys[len(shortcuts[index].keys)-1:] }

	if turned >= 1 {
		label(gtx, letter(demo.letter))
		return
	}

	defer clip.Rect{Max: area.Size()}.Push(gtx.Ops).Pop()
	height := float32(area.Dy()) / 2
	draw := func(index int, opacity, down float32) {
		slide(gtx, opacity, down, func(gtx Context) Dimensions {
			label(gtx, letter(index))
			return Dimensions{}
		})
	}
	draw(demo.former, 1-turned, -height*turned)
	draw(demo.letter, turned, height*(1-turned))
	gtx.Execute(op.InvalidateCmd{})
}
