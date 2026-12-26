package onboarding

import (
	"image"
	"image/color"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/windgatesh/windgate/internal/common/block"
	"github.com/windgatesh/windgate/internal/common/keys"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/common/theme"
)

const (
	blockCount = 3

	frameWidth  = 540
	frameHeight = 366
	frameRadius = 4
	keyRadius   = 9
	frameRise   = 26
	frameHide   = 260 * time.Millisecond
	frameShow   = 640 * time.Millisecond
	frameFade   = 1.8
	frameSmall  = 0.94
	keysLift    = 56
	keysDrop    = 178
	keyHeight   = 58

	pressDepth = 5
	keyTurn    = 0.3
	keySide    = 0.07
	keyFace    = 0.15
	keyRim     = 0.3
	settleTime = block.MoveTime

	importTime    = 420 * time.Millisecond
	importStagger = 110 * time.Millisecond
	ghostShare    = 0.35

	rowKey  uint8 = 120
	heldKey uint8 = 110
)

var paletteNames = [blockCount]key.Name{key.NameCtrl, key.NameShift, "P"}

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
	fit := min(float32(area.Dx())/float32(gtx.Dp(frameWidth)), float32(area.Dy())/float32(gtx.Dp(sceneHeight)), 1.15)
	return stage{center: layout.FPt(area.Min.Add(area.Max)).Div(2), unit: fit * gtx.Metric.PxPerDp}
}

func (intro *Intro) frameShape(gtx Context, stage stage, shown float32) block.Shape {
	up := intro.raised.Animate(gtx, kit.B2F(intro.step == stepDone), block.MoveTime)
	scale := frameSmall + (1-frameSmall)*shown
	return stage.shape(frameWidth*scale, frameHeight*scale, frameRadius, 0, frameRise*(1-shown)-keysLift*up)
}

func (intro *Intro) shapes(gtx Context, stage stage) [blockCount]block.Shape {
	all := func(shape block.Shape) [blockCount]block.Shape {
		return [blockCount]block.Shape{shape, shape, shape}
	}

	switch intro.step {
	case stepLook, stepWindow, stepTerminal:
		return all(intro.caretShape(gtx))
	case stepSecurity:
		return all(intro.lockCaret())
	case stepHosts:
		at := intro.replica.place(0, 57)
		scale := intro.replica.scale()
		return all(block.Shape{X: at.X, Y: at.Y, Width: 3 * scale, Height: 20 * scale, Radius: 1.5 * scale})
	case stepDone:
		return intro.keycaps(gtx, stage)
	}

	return all(intro.caretShape(gtx))
}

func (intro *Intro) keycaps(gtx Context, stage stage) (caps [blockCount]block.Shape) {
	caps = [blockCount]block.Shape{
		stage.shape(80, keyHeight, keyRadius, -84, keysDrop),
		stage.shape(88, keyHeight, keyRadius, 8, keysDrop),
		stage.shape(64, keyHeight, keyRadius, 92, keysDrop),
	}

	for index := range caps {
		caps[index].Y += intro.pressed(gtx, index) * pressDepth * stage.unit
	}

	return caps
}

func (intro *Intro) pressed(gtx Context, index int) float32 {
	held := intro.app.Kit().Animated(gtx, kit.Key(&intro.held, heldKey+uint8(index)), kit.B2F(intro.held[index]), kit.Fast)

	if intro.pressedKeys || kit.Still() {
		return held
	}

	since := gtx.Now.Sub(intro.demo.from)

	if since < 0 {
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(-since)})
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

func (intro *Intro) readKeys(gtx Context) {
	const any = key.ModCtrl | key.ModShift | key.ModAlt | key.ModCommand | key.ModSuper

	for {
		ev, ok := gtx.Event(key.Filter{Name: key.NameCtrl, Optional: any}, key.Filter{Name: key.NameShift, Optional: any}, key.Filter{Name: "P", Optional: key.ModShift | key.ModCtrl})

		if !ok {
			return
		}

		if keyEvent, isKey := ev.(key.Event); isKey {
			intro.Pressed(keyEvent)
		}
	}
}

func (intro *Intro) Pressed(event key.Event) {
	if intro.step != stepDone || intro.Leaving() {
		return
	}

	for index, name := range paletteNames {
		if event.Name == name {
			intro.held[index] = event.State == key.Press
			intro.pressedKeys = true
		}
	}

	if event.Name == paletteNames[blockCount-1] && event.State == key.Press && event.Modifiers.Contain(key.ModCtrl|key.ModShift) {
		intro.held = [blockCount]bool{true, true, true}
		intro.openPalette = true
		intro.leave(time.Now())
	}
}

func (intro *Intro) scene(gtx Context) {
	size := gtx.Constraints.Max
	stage := intro.stageOf(gtx, size)
	step, leaving := intro.shownStep(gtx.Now)

	if intro.step == stepDone {
		intro.followDemo(gtx)
	}

	since := intro.since(gtx.Now)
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

	present, moveTime := intro.step != stepHome && step != stepHome, frameShow

	if !present {
		moveTime = frameHide
	}

	visible := intro.visible.Animate(gtx, kit.B2F(present), moveTime)
	intro.drawReplica(gtx, intro.frameShape(gtx, stage, visible), intro.step, min(visible*frameFade, 1))
	intro.fadeHome(gtx, step, shown)

	targets := intro.shapes(gtx, stage)

	if intro.step == stepHome {
		for index := range intro.blocks {
			intro.blocks[index].Set(targets[index])
		}

		return
	}

	tint := intro.blockTint(visible)

	if intro.former == stepHome {
		tint = kit.Fade(tint, visible)
	}

	if intro.resting(gtx, since) {
		tint = color.NRGBA{}
	}

	held := clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops)

	if insideReplica(intro.former) && insideReplica(intro.step) {
		held.Pop()
		held = clip.Rect(intro.replica.frame.Area()).Push(gtx.Ops)
	}

	for index := blockCount - 1; index >= 0; index-- {
		shape, _ := intro.blocks[index].Move(gtx, targets[index], block.MoveTime)

		if since > settleTime || intro.former == stepHome {
			shape = targets[index]
			intro.blocks[index].Set(shape)
		}

		if intro.step == stepDone {
			intro.drawKey(gtx, stage, index, shape)
			continue
		}

		shape.Draw(gtx, tint)
	}

	held.Pop()

	if shown <= 0 || step != stepDone {
		return
	}

	intro.keyNames(gtx, stage, shown)
}

func (intro *Intro) blockTint(visible float32) color.NRGBA {
	tint := paper(intro.app.Kit().Th)

	switch intro.step {
	case stepLook, stepWindow, stepTerminal:
		return kit.Lerp(tint, intro.replica.theme.Cursor, visible)
	case stepSecurity:
		return theme.Solid(intro.replica.theme.Text)
	}

	return tint
}

func (intro *Intro) keyNames(gtx Context, stage stage, shown float32) {
	for index := range intro.blocks {
		intro.keycap(gtx, stage, index, shown)
	}
}

func (intro *Intro) keyLight(gtx Context, index int) float32 {
	raised := intro.raised.Value(gtx.Now)
	return max(1-raised, intro.pressed(gtx, index))
}

func (intro *Intro) drawKey(gtx Context, stage stage, index int, shape block.Shape) {
	th := intro.normal
	lit, raised := intro.keyLight(gtx, index), intro.raised.Value(gtx.Now)
	base := shape
	base.Y += (1 - intro.pressed(gtx, index)) * pressDepth * stage.unit
	window, ink := theme.Solid(th.Window), paper(th)
	base.Draw(gtx, kit.Fade(kit.Lerp(window, ink, keySide), raised))
	shape.Draw(gtx, kit.Lerp(kit.Lerp(window, ink, keyFace), ink, lit))
	kit.Border(gtx, shape.Area(), shape.Corner(), gtx.Metric.PxPerDp, kit.Fade(kit.Lerp(window, ink, keyRim), raised*(1-lit)))
}

func insideReplica(step int) bool {
	return step != noStep && step != stepHome && step != stepDone
}

func (intro *Intro) resting(gtx Context, since time.Duration) bool {
	if kit.Still() || since < settleTime || intro.step == stepHosts || intro.step == stepDone {
		return false
	}

	if intro.step == stepTerminal && gtx.Now.Sub(intro.replica.typedAt) < 2*typeWait+typeWait {
		return false
	}

	beat := since % caretBeat
	gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(caretBeat/2 - beat%(caretBeat/2))})
	return beat >= caretBeat/2
}

func (intro *Intro) keycap(gtx Context, stage stage, index int, shown float32) {
	shape := intro.blocks[index].Shape()
	area := shape.Area()

	if area.Empty() {
		return
	}

	defer clip.UniformRRect(area, shape.Corner()).Push(gtx.Ops).Pop()
	defer paint.PushOpacity(gtx.Ops, shown).Pop()
	size := image.Pt(stage.size(90), stage.size(64))
	defer op.Offset(area.Min.Add(area.Max).Sub(size).Div(2)).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(size)
	tint := kit.Lerp(paper(intro.normal), theme.Solid(intro.normal.Window), (intro.keyLight(gtx, index)-keyTurn)/keyTurn)
	label := func(gtx Context, value string) {
		layout.Center.Layout(gtx, func(gtx Context) Dimensions {
			return intro.app.Kit().Label(gtx, kit.TextStyle{Size: stageText(gtx, stage, 17), Weight: font.Medium, Color: tint}, value)
		})
	}

	if index == blockCount-1 {
		intro.lastKey(gtx, image.Rectangle{Max: size}, label)
		return
	}

	label(gtx, heldKeys()[index])
}

func stageText(gtx Context, stage stage, size float32) unit.Sp {
	return unit.Sp(size * stage.unit / gtx.Metric.PxPerSp)
}

func heldKeys() [blockCount - 1]string {
	if keys.Command != 0 {
		return [blockCount - 1]string{"⌃", "⇧"}
	}

	return [blockCount - 1]string{"Ctrl", "Shift"}
}

var unbounded = layout.Constraints{Max: image.Pt(1<<16, 1<<16)}
