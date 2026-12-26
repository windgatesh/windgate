package onboarding

import (
	"image"
	"image/color"
	"runtime"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/windgatesh/windgate/internal/common/block"
	"github.com/windgatesh/windgate/internal/common/icons"
	"github.com/windgatesh/windgate/internal/common/keys"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/core/config"
	"github.com/windgatesh/windgate/internal/core/sshconfig"
)

const (
	blockCount = 3

	previewInset = 14
	typeEvery    = 34 * time.Millisecond
	typeWait     = 520 * time.Millisecond
	caretBeat    = 1100 * time.Millisecond
	pressEvery   = 2600 * time.Millisecond
	pressWait    = 1300 * time.Millisecond
	pressTime    = 460 * time.Millisecond
	pressStagger = 90 * time.Millisecond
	pressDepth   = 8
	lampEvery    = 1600 * time.Millisecond

	shackleShut   = 126
	shackleOpen   = 162
	shackleHidden = 20
	shackleEnd    = 100
	arcRound      = 4.0 / 3
	arcControl    = 0.5523
	lockDrop      = 60
)

type stage struct {
	center f32.Point
	unit   float32
}

func (stage stage) shape(width, height, radius, offsetX, offsetY float32) block.Shape {
	center := stage.center.Add(f32.Pt(offsetX, offsetY).Mul(stage.unit))
	return block.Around(center, width*stage.unit, height*stage.unit, radius*stage.unit)
}

func (stage stage) size(value float32) int {
	return int(value*stage.unit + 0.5)
}

func (intro *Intro) stageOf(gtx Context, size image.Point) stage {
	area, _ := intro.places(gtx, size)
	fit := min(float32(area.Dx())/float32(gtx.Dp(sceneWidth)), float32(area.Dy())/float32(gtx.Dp(sceneHeight)), 1)
	return stage{center: layout.FPt(area.Min.Add(area.Max)).Div(2), unit: fit * gtx.Metric.PxPerDp}
}

func (intro *Intro) shapes(gtx Context, size image.Point) [blockCount]block.Shape {
	stage := intro.stageOf(gtx, size)
	all := func(shape block.Shape) [blockCount]block.Shape {
		return [blockCount]block.Shape{shape, shape, shape}
	}

	switch intro.step {
	case stepLook:
		return all(stage.shape(520, 354, 22, 0, 0))
	case stepTerminal:
		return all(stage.shape(520, 264, 22, 0, 0))
	case stepSecurity:
		return all(stage.shape(230, 184, 34, 0, lockDrop))
	case stepHosts:
		return [blockCount]block.Shape{stage.shape(460, 84, 20, 0, -100), stage.shape(460, 84, 20, 0, 0), stage.shape(460, 84, 20, 0, 100)}
	case stepDone:
		return intro.keycaps(gtx, stage)
	}

	return all(block.Of(image.Rectangle{Max: size}, 0))
}

func (intro *Intro) keycaps(gtx Context, stage stage) (caps [blockCount]block.Shape) {
	caps = [blockCount]block.Shape{stage.shape(116, 116, 24, -142, 0), stage.shape(144, 116, 24, 0, 0), stage.shape(116, 116, 24, 142, 0)}

	for index := range caps {
		caps[index].Y += intro.pressed(gtx, index) * pressDepth * stage.unit
	}

	return caps
}

func (intro *Intro) pressed(gtx Context, index int) float32 {
	since := gtx.Now.Sub(intro.stepAt) - pressWait

	if since < 0 || kit.Still() {
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(max(-since, time.Millisecond))})
		return 0
	}

	at := since%pressEvery - time.Duration(index)*pressStagger

	if at < 0 || at >= pressTime {
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(frameWait(at, pressEvery))})
		return 0
	}

	gtx.Execute(op.InvalidateCmd{})
	progress := float32(at.Seconds() / pressTime.Seconds())
	return 4 * progress * (1 - progress)
}

func frameWait(at, every time.Duration) time.Duration {
	if at < 0 {
		return max(-at, time.Millisecond)
	}

	return max(every-at, time.Millisecond)
}

func (intro *Intro) scene(gtx Context) {
	size := gtx.Constraints.Max
	stage := intro.stageOf(gtx, size)
	targets := intro.shapes(gtx, size)
	tint := paper(intro.app.Kit().Th)
	intro.shackle.draw(gtx, stage, tint, intro.step == stepSecurity, intro.secured())
	step, leaving := intro.shownStep(gtx.Now)
	since := gtx.Now.Sub(intro.stepAt)
	shown := kit.EaseOut(float32(clamp01((since - sceneIn).Seconds() / sceneFade.Seconds())))

	if leaving {
		shown = 1 - kit.EaseIn(float32(clamp01(since.Seconds()/stepExit.Seconds())))
	}

	if step == stepHome && !leaving || kit.Still() {
		shown = 1
	}

	if shown < 1 {
		gtx.Execute(op.InvalidateCmd{})
	}

	for index := blockCount - 1; index >= 0; index-- {
		shape, _ := intro.blocks[index].Move(gtx, targets[index], block.MoveTime)

		if intro.step == stepDone && gtx.Now.Sub(intro.stepAt) > pressWait {
			shape = targets[index]
			intro.blocks[index].Set(shape)
		}

		shape.Draw(gtx, tint)
	}

	if shown <= 0 {
		return
	}

	intro.app.Kit().Inverted(func() {
		for index := range intro.blocks {
			intro.inside(gtx, stage, step, index, shown)
		}
	})
}

func (intro *Intro) inside(gtx Context, stage stage, step, index int, shown float32) {
	shape := intro.blocks[index].Shape()
	area := shape.Area()

	if area.Empty() || (index > 0 && step != stepHosts && step != stepDone) {
		return
	}

	defer clip.UniformRRect(area, shape.Corner()).Push(gtx.Ops).Pop()
	defer paint.PushOpacity(gtx.Ops, shown).Pop()
	draw := func(width, height float32, content func(gtx Context, size image.Point)) {
		size := image.Pt(stage.size(width), stage.size(height))
		defer op.Offset(area.Min.Add(area.Max).Sub(size).Div(2)).Push(gtx.Ops).Pop()
		gtx.Constraints = layout.Exact(size)
		content(gtx, size)
	}

	switch step {
	case stepHome:
		window := gtx.Constraints.Max
		defer op.Offset(area.Min.Add(area.Max).Sub(window).Div(2)).Push(gtx.Ops).Pop()
		intro.home(gtx, window)
	case stepLook:
		draw(520, 354, func(gtx Context, size image.Point) { intro.preview(gtx, stage, size) })
	case stepTerminal:
		draw(520, 264, func(gtx Context, size image.Point) { intro.prompt(gtx, stage, size) })
	case stepSecurity:
		draw(230, 184, func(gtx Context, size image.Point) {
			wide, high := stage.size(22), stage.size(54)
			hole := image.Rect(0, 0, wide, high).Add(size.Sub(image.Pt(wide, high)).Div(2))
			kit.RRect(gtx, hole, wide/2, intro.app.Kit().Th.Text)
		})
	case stepHosts:
		draw(460, 84, func(gtx Context, size image.Point) { intro.server(gtx, stage, size, index) })
	case stepDone:
		draw(116, 116, func(gtx Context, _ image.Point) {
			layout.Center.Layout(gtx, func(gtx Context) Dimensions {
				return intro.app.Kit().Label(gtx, kit.TextStyle{Size: stageText(gtx, stage, 24), Weight: font.Medium}, paletteKeys()[index])
			})
		})
	}
}

func stageText(gtx Context, stage stage, size float32) unit.Sp {
	return unit.Sp(size * stage.unit / gtx.Metric.PxPerSp)
}

func paletteKeys() [blockCount]string {
	if keys.Command != 0 {
		return [blockCount]string{"⌃", "⇧", "P"}
	}

	return [blockCount]string{"Ctrl", "Shift", "P"}
}

func (intro *Intro) preview(gtx Context, stage stage, size image.Point) {
	inverted := intro.app.Kit().Th
	ink, sheet := inverted.Text, inverted.Window
	line := func(left, top, width float32, opacity float32) {
		kit.RRect(gtx, image.Rect(stage.size(left), stage.size(top), stage.size(left+width), stage.size(top+7)), stage.size(3.5), kit.Fade(sheet, opacity))
	}

	frame := image.Rectangle{Min: image.Pt(stage.size(previewInset), stage.size(previewInset)), Max: size.Sub(image.Pt(stage.size(previewInset), stage.size(previewInset)))}
	defer clip.UniformRRect(frame, stage.size(12)).Push(gtx.Ops).Pop()
	kit.Rect(gtx, frame, ink)
	editor := intro.normal.Editor
	editor.A = 0xff
	left, top := stage.size(170), stage.size(42)
	kit.RRect(gtx, image.Rect(left, top, size.X+stage.size(12), size.Y+stage.size(12)), stage.size(12), editor)
	line(32, 36, 54, 0.95)

	for index, width := range [4]float32{104, 82, 94, 70} {
		line(32, 82+float32(index)*22, width, 0.4)
	}

	kit.RRect(gtx, image.Rect(stage.size(194), stage.size(68), stage.size(330), stage.size(75)), stage.size(3.5), intro.normal.Accent)

	for index, width := range [4]float32{230, 188, 212, 96} {
		line(194, 94+float32(index)*22, width, 0.4)
	}
}

func promptLines() string {
	if runtime.GOOS == "windows" {
		return "PS C:\\> ssh web-01\nWelcome to web-01\nroot@web-01:~# "
	}

	return "~ $ ssh web-01\nWelcome to web-01\nroot@web-01:~# "
}

func (intro *Intro) prompt(gtx Context, stage stage, _ image.Point) {
	ui := intro.app.Kit()
	whole := promptLines()
	since := gtx.Now.Sub(intro.stepAt) - typeWait
	count := min(max(int(since/typeEvery), 0), len(whole))

	if kit.Still() {
		count = len(whole)
	}

	if count < len(whole) {
		gtx.Execute(op.InvalidateCmd{})
	}

	style := kit.TextStyle{Size: stageText(gtx, stage, 16), Mono: true}
	margin, step := stage.size(36), stage.size(34)
	lines := strings.Split(whole[:count], "\n")
	defer op.Offset(image.Pt(margin, margin)).Push(gtx.Ops).Pop()
	gtx.Constraints = unbounded

	for index, written := range lines {
		row := op.Offset(image.Pt(0, index*step)).Push(gtx.Ops)

		if written != "" {
			ui.Label(gtx, style, written)
		}

		row.Pop()
	}

	last := lines[len(lines)-1]
	high := measure(gtx, ui, style, "M")
	left := float32(measure(gtx, ui, style, last+"|").X - measure(gtx, ui, style, "|").X)
	top := float32((len(lines) - 1) * step)
	caret := block.Shape{X: left, Y: top, Width: float32(high.X), Height: float32(high.Y), Radius: 2 * stage.unit}

	switch intro.app.Settings().CursorStyle {
	case config.CursorBar:
		caret.Width = max(2*stage.unit, 1)
	case config.CursorUnderline:
		caret.Y += caret.Height - 3*stage.unit
		caret.Height = max(3*stage.unit, 1)
	}

	shape, _ := intro.caret.Move(gtx, caret, kit.Slow)
	shape.X, shape.Y = caret.X, max(shape.Y, 0)

	if count == len(whole) && !kit.Still() {
		beat := gtx.Now.Sub(intro.stepAt) % caretBeat
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(caretBeat/2 - beat%(caretBeat/2))})

		if beat >= caretBeat/2 {
			return
		}
	}

	shape.Draw(gtx, ui.Th.Text)
}

func (intro *Intro) server(gtx Context, stage stage, size image.Point, index int) {
	ui := intro.app.Kit()
	inset := stage.size(26)
	defer op.Offset(image.Pt(inset, 0)).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(image.Pt(size.X-2*inset, size.Y))

	layout.Flex{Alignment: layout.Middle, Spacing: layout.SpaceBetween}.Layout(gtx,
		layout.Rigid(func(gtx Context) Dimensions {
			gtx.Constraints.Min = image.Point{}

			if index >= len(intro.found) {
				bar := image.Rect(0, 0, stage.size([blockCount]float32{150, 110, 180}[index]), stage.size(9))
				kit.RRect(gtx, bar, stage.size(4.5), kit.Fade(ui.Th.Text, 0.22))
				return Dimensions{Size: bar.Max}
			}

			entry := intro.found[index]
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx Context) Dimensions {
					return ui.Label(gtx, kit.TextStyle{Size: stageText(gtx, stage, 18), Weight: font.Medium, MaxLines: 1}, entry.Alias)
				}),
				layout.Rigid(func(gtx Context) Dimensions {
					return ui.Label(gtx, kit.TextStyle{Size: stageText(gtx, stage, 13), Color: ui.Th.TextMuted, MaxLines: 1}, address(ui, entry))
				}),
			)
		}),
		layout.Rigid(func(gtx Context) Dimensions {
			side := stage.size(18)
			gtx.Constraints = layout.Exact(image.Pt(side, side))

			if intro.imported && index < len(intro.found) {
				return icons.Check.Layout(gtx, unit.Dp(float32(side)/gtx.Metric.PxPerDp), ui.Th.Text)
			}

			dot := stage.size(9)
			at := (side - dot) / 2
			kit.RRect(gtx, image.Rect(at, at, at+dot, at+dot), stage.size(3), kit.Fade(ui.Th.Text, intro.lamp(gtx, index)))
			return Dimensions{Size: gtx.Constraints.Max}
		}),
	)
}

func address(ui *kit.Kit, entry sshconfig.Entry) string {
	name := entry.HostName

	if name == "" {
		name = entry.Alias
	}

	if ui.Redact != nil {
		return ui.Redact(name)
	}

	return name
}

func (intro *Intro) lamp(gtx Context, index int) float32 {
	if kit.Still() {
		return 1
	}

	gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(33 * time.Millisecond)})
	at := (gtx.Now.Sub(intro.stepAt) + time.Duration(index)*lampEvery/5) % lampEvery
	progress := float32(at.Seconds() / lampEvery.Seconds())
	return 1 - 2.6*progress*(1-progress)
}

type shackle struct {
	lift, shown kit.Anim
}

func (shackle *shackle) draw(gtx Context, stage stage, tint color.NRGBA, visible, shut bool) {
	lift := float32(shackleHidden)

	if visible {
		lift = shackleOpen
	}

	if visible && shut {
		lift = shackleShut
	}

	lift = shackle.lift.Animate(gtx, lift, block.MoveTime)
	shown := shackle.shown.Animate(gtx, kit.B2F(visible), kit.Normal)

	if shown <= 0 {
		return
	}

	defer op.Affine(f32.AffineId().Scale(f32.Point{}, f32.Pt(stage.unit, stage.unit)).Offset(stage.center.Sub(f32.Pt(0, lift*stage.unit)))).Push(gtx.Ops).Pop()
	const outer, inner = 74, 48
	const half = (outer - inner) / 2
	var path clip.Path
	path.Begin(gtx.Ops)
	path.MoveTo(f32.Pt(-outer, 132))
	path.LineTo(f32.Pt(-outer, 0))
	path.CubeTo(f32.Pt(-outer, -outer*arcControl), f32.Pt(-outer*arcControl, -outer), f32.Pt(0, -outer))
	path.CubeTo(f32.Pt(outer*arcControl, -outer), f32.Pt(outer, -outer*arcControl), f32.Pt(outer, 0))
	path.LineTo(f32.Pt(outer, shackleEnd))
	path.CubeTo(f32.Pt(outer, shackleEnd+half*arcRound), f32.Pt(inner, shackleEnd+half*arcRound), f32.Pt(inner, shackleEnd))
	path.LineTo(f32.Pt(inner, 0))
	path.CubeTo(f32.Pt(inner, -inner*arcControl), f32.Pt(inner*arcControl, -inner), f32.Pt(0, -inner))
	path.CubeTo(f32.Pt(-inner*arcControl, -inner), f32.Pt(-inner, -inner*arcControl), f32.Pt(-inner, 0))
	path.LineTo(f32.Pt(-inner, 132))
	path.Close()
	paint.FillShape(gtx.Ops, kit.Fade(tint, shown), clip.Outline{Path: path.End()}.Op())
}

func (intro *Intro) secured() bool {
	password := intro.password.Text()
	return intro.app.Vault().HasPassword() || (len([]rune(password)) >= minPassword && password == intro.confirm.Text())
}

var unbounded = layout.Constraints{Max: image.Pt(1<<16, 1<<16)}

func measure(gtx Context, ui *kit.Kit, style kit.TextStyle, text string) image.Point {
	macro := op.Record(gtx.Ops)
	defer macro.Stop()
	gtx.Constraints = unbounded
	return ui.Label(gtx, style, text).Size
}
