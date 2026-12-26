package onboarding

import (
	"image"
	"image/color"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/windgatesh/windgate/internal/common/block"
	"github.com/windgatesh/windgate/internal/common/fonts"
	"github.com/windgatesh/windgate/internal/common/icons"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/common/mark"
	"github.com/windgatesh/windgate/internal/common/theme"
	"github.com/windgatesh/windgate/internal/core/config"
)

const (
	replicaDetail = 2
	replicaWidth  = 840
	replicaHeight = 570
	replicaRail   = 48
	replicaSide   = 240
	replicaTop    = 42

	hostTop    = 122
	hostHeight = 36
	termLeft   = 262
	termTop    = 64
	termLine   = 24
	termCell   = 9
	termSize   = 15

	typeEvery = 34 * time.Millisecond
	typeWait  = 620 * time.Millisecond
	caretBeat = 1100 * time.Millisecond
	peekTime  = 180 * time.Millisecond

	ansiRed     = 1
	ansiGreen   = 2
	ansiYellow  = 3
	ansiBlue    = 4
	ansiMagenta = 5
)

var (
	deskBlue   = color.NRGBA{R: 0x3d, G: 0x7b, B: 0xe0, A: 0x90}
	deskViolet = color.NRGBA{R: 0x8a, G: 0x4f, B: 0xd8, A: 0x70}
	deskTeal   = color.NRGBA{R: 0x2f, G: 0xb5, B: 0xa6, A: 0x80}
)

type host struct {
	name, system string
}

var samples = []host{{"web-01", "debian"}, {"db-main", "ubuntu"}, {"backups", "arch"}, {"media", "fedora"}}

type camera struct {
	x, y, width float32
}

var cameras = [steps]camera{
	stepHome:     {0, 0, replicaWidth},
	stepLook:     {0, 0, replicaWidth},
	stepTerminal: {232, 0, 470},
	stepSecurity: {180, 122, 480},
	stepHosts:    {0, 0, 430},
	stepDone:     {0, 0, replicaWidth},
}

type span struct {
	text string
	slot int
}

type replica struct {
	x, y, width, local, locked, search kit.Anim

	seen   camera
	frame  block.Shape
	caret  block.Block
	where  f32.Point
	theme  *theme.Theme
	former *theme.Theme
	swap   kit.Anim
	built  map[string]*theme.Theme
	shaper *text.Shaper

	shell   string
	typedAt time.Time
}

func (replica *replica) scale() float32 {
	return replica.frame.Width / max(replica.seen.width, 1)
}

func (replica *replica) place(x, y float32) f32.Point {
	scale := replica.scale()
	return f32.Pt(replica.frame.X+(x-replica.seen.x)*scale, replica.frame.Y+(y-replica.seen.y)*scale)
}

func (intro *Intro) themeOf(name string) *theme.Theme {
	replica := &intro.replica

	if replica.built == nil {
		replica.built = map[string]*theme.Theme{}
	}

	settings := intro.app.Settings()
	settings.Theme = name
	look := name + settings.Backdrop

	if replica.built[look] == nil {
		replica.built[look] = intro.app.PreviewTheme(settings)
	}

	return replica.built[look]
}

func (intro *Intro) replicaTheme() *theme.Theme {
	if index, hovered := intro.themes.Hovered(); hovered && intro.step == stepLook {
		return intro.themeOf(theme.Names[index])
	}

	return intro.themeOf(intro.app.Settings().Theme)
}

func (intro *Intro) drawReplica(gtx Context, frame block.Shape, step int, opacity float32) {
	replica := &intro.replica
	target := cameras[step]

	if intro.Leaving() {
		target = cameras[stepDone]
	}

	replica.frame = frame
	replica.seen = camera{
		x:     replica.x.Animate(gtx, target.x, block.MoveTime),
		y:     replica.y.Animate(gtx, target.y, block.MoveTime),
		width: replica.width.Animate(gtx, target.width, block.MoveTime),
	}

	if wanted := intro.replicaTheme(); wanted != replica.theme {
		replica.former, replica.theme = replica.theme, wanted
		replica.swap.Set(kit.B2F(replica.former == nil))
	}

	swapped := replica.swap.Animate(gtx, 1, peekTime)
	local := replica.local.Animate(gtx, kit.B2F(step == stepTerminal && !intro.Leaving() || intro.showing(showTerminal)), kit.Slow)
	locked := replica.locked.Animate(gtx, kit.B2F(step == stepSecurity && !intro.Leaving() || intro.showing(showLock)), kit.Slow)
	search := replica.search.Animate(gtx, kit.B2F(intro.showing(showSearch)), kit.Slow)

	if opacity <= 0 {
		return
	}

	area := frame.Area()
	defer clip.UniformRRect(area, frame.Corner()).Push(gtx.Ops).Pop()

	if opacity < 1 {
		defer paint.PushOpacity(gtx.Ops, opacity).Pop()
	}

	paintWith := func(th *theme.Theme, shown float32) {
		if shown < 1 {
			defer paint.PushOpacity(gtx.Ops, shown).Pop()
		}

		intro.app.Kit().With(th, func() { intro.window(gtx, th, local, locked, search, step) })
	}

	if replica.former != nil && swapped < 1 {
		paintWith(replica.former, 1)
	}

	paintWith(replica.theme, swapped)

	kit.Border(gtx, area, frame.Corner(), 1, kit.Fade(intro.normal.Text, 0.14))
}

func box(left, top, width, height float32) image.Rectangle {
	px := func(value float32) int { return int(value*replicaDetail + 0.5) }
	return image.Rect(px(left), px(top), px(left+width), px(top+height))
}

func (intro *Intro) window(gtx Context, th *theme.Theme, local, locked, search float32, step int) {
	replica := &intro.replica
	scale := replica.scale() / replicaDetail
	origin := replica.place(0, 0)
	defer op.Affine(f32.AffineId().Scale(f32.Point{}, f32.Pt(scale, scale)).Offset(origin)).Push(gtx.Ops).Pop()
	gtx.Metric = unit.Metric{PxPerDp: replicaDetail, PxPerSp: replicaDetail}
	gtx.Constraints = unbounded

	intro.turnLetters(gtx.Now)
	intro.windowFill(gtx, th)
	corner := box(0, 0, 5, 0).Dx()
	sheet := clip.RRect{Rect: box(replicaSide, replicaTop, replicaWidth*2, replicaHeight*2), NW: corner}
	paint.FillShape(gtx.Ops, theme.Solid(th.Background), sheet.Op(gtx.Ops))
	paint.FillShape(gtx.Ops, th.Divider, clip.Stroke{Path: sheet.Path(gtx.Ops), Width: replicaDetail}.Op())
	intro.rail(gtx, th)
	intro.sidebar(gtx, th, step)
	intro.tabs(gtx, th, local)
	fadeIn(gtx, 1-local, func() { intro.session(gtx, th) })
	fadeIn(gtx, local, func() { intro.prompt(gtx, th) })
	intro.splitPane(gtx, th)
	intro.hostPanel(gtx, th)
	fadeIn(gtx, search, func() { intro.palette(gtx, th) })
	fadeIn(gtx, locked, func() { intro.lockScreen(gtx, th) })
}

func (intro *Intro) windowFill(gtx Context, th *theme.Theme) {
	area := box(0, 0, replicaWidth, replicaHeight)
	kit.Rect(gtx, box(0, 0, replicaWidth*2, replicaHeight*2), theme.Solid(th.Window))

	if !th.Chrome.Glass {
		return
	}

	defer clip.Rect(area).Push(gtx.Ops).Pop()
	wash := func(from, to f32.Point, tint color.NRGBA) {
		paint.LinearGradientOp{Stop1: from, Color1: tint, Stop2: to, Color2: kit.Fade(tint, 0)}.Add(gtx.Ops)
		paint.PaintOp{}.Add(gtx.Ops)
	}
	corner := layout.FPt(area.Max)
	wash(f32.Point{}, corner.Mul(0.6), deskBlue)
	wash(f32.Pt(0, corner.Y), f32.Pt(corner.X*0.4, corner.Y*0.3), deskViolet)
	wash(f32.Pt(corner.X, 0), f32.Pt(corner.X*0.5, corner.Y*0.5), deskTeal)
	kit.Rect(gtx, area, th.Window)
}

func fadeIn(gtx Context, opacity float32, draw func()) {
	if opacity <= 0 {
		return
	}

	if opacity < 1 {
		defer paint.PushOpacity(gtx.Ops, opacity).Pop()
	}

	draw()
}

func icon(gtx Context, symbol *icons.Icon, left, top float32, size unit.Dp, tint color.NRGBA) {
	defer op.Offset(box(left, top, 0, 0).Min).Push(gtx.Ops).Pop()
	symbol.Layout(gtx, size, tint)
}

func (intro *Intro) words(gtx Context, left, top float32, style kit.TextStyle, value string) {
	defer op.Offset(box(left, top, 0, 0).Min).Push(gtx.Ops).Pop()
	intro.app.Kit().Label(gtx, style, value)
}

func (intro *Intro) rail(gtx Context, th *theme.Theme) {
	logo := op.Offset(box(13, 15, 0, 0).Min).Push(gtx.Ops)
	mark.Paint(gtx, th.Name, 11, th.Text)
	logo.Pop()

	for index, symbol := range []*icons.Icon{icons.LucideServer, icons.LucideFolder, icons.LucideCode, icons.LucideKey, icons.LucideCable, icons.LucideFingerprint} {
		tint := th.TextMuted

		if index == 0 {
			tint = th.Text
		}

		icon(gtx, symbol, 15, 58+float32(index)*38, 18, tint)
	}

	icon(gtx, icons.LucideGear, 15, replicaHeight-34, 18, th.TextMuted)
}

func (intro *Intro) sidebar(gtx Context, th *theme.Theme, step int) {
	field := box(replicaRail+8, 48, replicaSide-replicaRail-16, 32)
	kit.RRect(gtx, field, box(0, 0, 4, 0).Dx(), th.Field)
	kit.Border(gtx, field, box(0, 0, 4, 0).Dx(), replicaDetail, th.FieldLine)
	icon(gtx, icons.Search, replicaRail+16, 56, 16, th.TextFaint)
	intro.words(gtx, replicaRail+38, 55, kit.TextStyle{Color: th.TextFaint}, "Search…")
	intro.words(gtx, replicaRail+14, 96, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted, Weight: font.Medium}, "Hosts")

	for index, entry := range intro.hosts() {
		intro.hostRow(gtx, th, entry, index, step)
	}
}

func (intro *Intro) hosts() []host {
	if len(intro.servers) == 0 {
		return samples
	}

	rows := make([]host, 0, len(intro.servers))

	for _, listed := range intro.servers {
		rows = append(rows, host{name: listed.name})
	}

	return rows
}

func (intro *Intro) arrived(gtx Context, index, step int) float32 {
	if step != stepHosts {
		return 1
	}

	if !intro.imported {
		return 0
	}

	progress := float32(clamp01((gtx.Now.Sub(intro.importedAt) - time.Duration(index)*importStagger).Seconds() / importTime.Seconds()))

	if progress < 1 {
		gtx.Execute(op.InvalidateCmd{})
	}

	return kit.EaseOut(progress)
}

func (intro *Intro) solidAt(gtx Context, index, step int) float32 {
	if index < len(intro.servers) {
		return intro.settled(gtx, intro.servers[index], step)
	}

	return intro.arrived(gtx, index, step)
}

func (intro *Intro) hostRow(gtx Context, th *theme.Theme, entry host, index, step int) {
	key := kit.Key(&intro.replica, rowKey+uint8(index))
	solid, ticked := intro.app.Kit().Animated(gtx, key, intro.solidAt(gtx, index, step), kit.Normal), intro.imported

	if index < len(intro.servers) && intro.servers[index].saved {
		ticked = true
	}

	top := hostTop + float32(index)*hostHeight
	row := box(replicaRail+6, top, replicaSide-replicaRail-12, hostHeight-2)

	if index == 0 {
		kit.RRect(gtx, row, box(0, 0, 4, 0).Dx(), kit.Fade(th.Hover, solid))
	}

	symbol, tint := icons.Terminal, th.TextMuted

	if brand, known := icons.OS(entry.system); known {
		symbol, tint = brand.Icon, brand.Color
	}

	ghost := ghostShare + (1-ghostShare)*solid
	icon(gtx, symbol, replicaRail+15, top+9, 16, kit.Fade(tint, ghost))
	intro.words(gtx, replicaRail+42, top+7, kit.TextStyle{Color: kit.Fade(th.Text, ghost)}, shortName(entry.name))

	if step == stepHosts && ticked {
		tick := op.Offset(box(replicaSide-32, top+9, 0, 0).Min).Push(gtx.Ops)
		kit.Tick(gtx, 16, th.Text, solid)
		tick.Pop()
	}
}

func (intro *Intro) tabs(gtx Context, th *theme.Theme, local float32) {
	corner := box(0, 0, 5, 0).Dx()
	tab := clip.RRect{Rect: box(replicaSide+10, 8, 158, replicaTop-7), NW: corner, NE: corner}
	paint.FillShape(gtx.Ops, theme.Solid(th.Background), tab.Op(gtx.Ops))
	title := func(name string, opacity float32) {
		icon(gtx, icons.Terminal, replicaSide+22, 17, 16, kit.Fade(th.TextMuted, opacity))
		intro.words(gtx, replicaSide+46, 16, kit.TextStyle{Color: kit.Fade(th.Text, opacity)}, name)
	}
	title(shortName(intro.hosts()[0].name), 1-local)
	title(shortName(intro.shellName()), local)
	intro.words(gtx, replicaSide+186, 16, kit.TextStyle{Color: th.TextMuted}, "logs")
	icon(gtx, icons.PlusOutline, replicaSide+236, 17, 16, th.TextMuted)
}

func shortName(name string) string {
	const room = 14
	letters := []rune(name)

	if len(letters) <= room {
		return name
	}

	return string(letters[:room-1]) + "…"
}

func (intro *Intro) shellName() string {
	profiles := intro.app.Profiles()

	if intro.shell.Value < len(profiles) {
		return profiles[intro.shell.Value].Name
	}

	return "Terminal"
}

func shellPrompt(name string) string {
	switch lower := strings.ToLower(name); {
	case strings.Contains(lower, "powershell"):
		return `PS C:\> `
	case strings.Contains(lower, "command") || strings.Contains(lower, "cmd"):
		return `C:\> `
	}

	return "~ $ "
}

func (intro *Intro) termLine(gtx Context, th *theme.Theme, row int, spans ...span) float32 {
	left := float32(termLeft)

	for _, piece := range spans {
		tint := th.Foreground

		if piece.slot > 0 {
			tint = th.ANSI[piece.slot]
		}

		left += intro.termText(gtx, left, termTop+float32(row)*termLine, tint, piece.text)
	}

	return left
}

func (intro *Intro) termText(gtx Context, left, top float32, tint color.NRGBA, value string) (width float32) {
	defer op.Offset(box(left, top, 0, 0).Min).Push(gtx.Ops).Pop()
	value = strings.ReplaceAll(value, " ", "\u00a0")

	if intro.turning(gtx.Now) {
		column, row := int((left-termLeft)/termCell), int((top-termTop)/termLine)
		return intro.rollLetters(gtx, column, row, tint, value) / replicaDetail
	}

	dims := intro.inFont(gtx, intro.letters.family, termSize, tint, value)
	return float32(dims.Size.X) / replicaDetail
}

func (intro *Intro) inFont(gtx Context, family string, size unit.Sp, tint color.NRGBA, value string) Dimensions {
	replica := &intro.replica

	if replica.shaper == nil {
		replica.shaper = fonts.Terminals()
	}

	material := op.Record(gtx.Ops)
	paint.ColorOp{Color: tint}.Add(gtx.Ops)
	filled := material.Stop()
	return widget.Label{MaxLines: 1}.Layout(gtx, replica.shaper, font.Font{Typeface: font.Typeface(family)}, size, value, filled)
}

func (intro *Intro) session(gtx Context, th *theme.Theme) {
	name := shortName(intro.hosts()[0].name)
	prompt := []span{{"deploy@" + name, ansiGreen}, {":", 0}, {"~/app", ansiBlue}, {"$ ", 0}}
	intro.termLine(gtx, th, 0, append(prompt, span{"git status", 0})...)
	intro.termLine(gtx, th, 1, span{"On branch ", 0}, span{"main", ansiMagenta})
	intro.termLine(gtx, th, 2, span{"  modified: ", ansiRed}, span{"config.yaml", 0})
	intro.termLine(gtx, th, 3, span{"  new file: ", ansiGreen}, span{"deploy.sh", 0})
	intro.termLine(gtx, th, 5, append(prompt, span{"./deploy.sh", 0})...)
	intro.termLine(gtx, th, 6, span{"Building ", 0}, span{"3 services", ansiYellow})
	intro.termLine(gtx, th, 7, span{"Done ", ansiGreen}, span{"in 12 s", 0})
	left := intro.termLine(gtx, th, 9, prompt...)

	if intro.step != stepTerminal {
		intro.replica.where = f32.Pt(left, termTop+9*termLine)
	}
}

func (intro *Intro) typed(now time.Time, whole string) (shown string, done bool) {
	replica := &intro.replica
	count := max(int((now.Sub(replica.typedAt)-typeWait)/typeEvery), 0)

	if count >= len(whole) || kit.Still() {
		return whole, true
	}

	return whole[:count], false
}

func (intro *Intro) prompt(gtx Context, th *theme.Theme) {
	replica := &intro.replica

	if shell := intro.shellName(); shell != replica.shell {
		replica.shell, replica.typedAt = shell, gtx.Now
	}

	const command = "ssh deploy@web-01"
	start := shellPrompt(replica.shell)
	written, done := intro.typed(gtx.Now, command)
	left := intro.termLine(gtx, th, 0, span{start, 0}, span{written, ansiYellow})
	row := 0

	if done {
		intro.termLine(gtx, th, 1, span{"Connected to ", 0}, span{"web-01", ansiGreen})
		intro.termLine(gtx, th, 2, span{"Last login: today at 09:41", 0})
		left = intro.termLine(gtx, th, 4, span{"deploy@web-01", ansiGreen}, span{":", 0}, span{"~", ansiBlue}, span{"$ ", 0})
		row = 4
	} else {
		gtx.Execute(op.InvalidateCmd{})
	}

	if intro.step == stepTerminal {
		replica.where = f32.Pt(left, termTop+float32(row)*termLine)
	}
}

func (intro *Intro) palette(gtx Context, th *theme.Theme) {
	panel := box(210, 96, 420, 214)
	corner := box(0, 0, 6, 0).Dx()
	kit.Rect(gtx, box(0, 0, replicaWidth, replicaHeight), kit.Fade(theme.Solid(th.Window), 0.55))
	kit.RRect(gtx, panel, corner, theme.Solid(th.Popup))
	kit.Border(gtx, panel, corner, replicaDetail, th.FieldLine)
	icon(gtx, icons.Search, 228, 114, 18, th.TextMuted)
	intro.words(gtx, 258, 113, kit.TextStyle{Size: 16, Color: th.TextFaint}, "Search everywhere")
	kit.Rect(gtx, box(210, 146, 420, 1), th.Divider)

	rows := []struct {
		symbol *icons.Icon
		name   string
		hint   string
	}{
		{icons.Terminal, "Connect to " + shortName(intro.hosts()[0].name), "Host"},
		{icons.LucideCode, "Restart nginx", "Snippet"},
		{icons.LucideGear, "Change theme", "Settings"},
	}

	for index, row := range rows {
		top := 154 + float32(index)*48

		if index == 0 {
			kit.RRect(gtx, box(218, top, 404, 44), box(0, 0, 4, 0).Dx(), th.Selection)
		}

		icon(gtx, row.symbol, 232, top+13, 18, th.TextMuted)
		intro.words(gtx, 262, top+12, kit.TextStyle{}, row.name)
		intro.words(gtx, 556, top+13, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextFaint}, row.hint)
	}
}

func (intro *Intro) caretShape(gtx Context) block.Shape {
	replica := &intro.replica
	shape := block.Shape{Width: 9, Height: 19, Radius: 1.5}

	switch intro.app.Settings().CursorStyle {
	case config.CursorBar:
		shape.Width = 2
	case config.CursorUnderline:
		shape.Y, shape.Height = 17, 2
	}

	shape, _ = replica.caret.Move(gtx, shape, kit.Slow)
	scale := replica.scale()
	at := replica.place(replica.where.X+shape.X, replica.where.Y+shape.Y)
	return block.Shape{X: at.X, Y: at.Y, Width: max(shape.Width*scale, 1), Height: max(shape.Height*scale, 1), Radius: shape.Radius * scale}
}
