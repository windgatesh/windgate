package onboarding

import (
	"image"
	"image/color"
	"time"

	"gioui.org/f32"
	"gioui.org/op"
	"gioui.org/op/clip"

	"github.com/windgatesh/windgate/internal/common/block"
	"github.com/windgatesh/windgate/internal/common/kit"
)

const (
	fieldWide    = 720
	fieldTall    = 100
	fieldText    = 46
	fieldPad     = 32
	fieldInset   = 10
	fieldCorner  = 20
	fieldSpill   = 8
	fieldFill    = 0.07
	fieldRim     = 0.2
	fieldLit     = 0.55
	fieldHint    = 0.42
	fieldHintGap = 0.14
	fieldTracked = -0.02

	actionText  = 30
	actionPad   = 30
	actionQuiet = 0.6

	letterShown = 650 * time.Millisecond
	letterHide  = 170 * time.Millisecond
	letterPut   = 260 * time.Millisecond
	letterReach = 0.3
	dotPitch    = 0.52
	dotSide     = 0.26
	hintTime    = 420 * time.Millisecond
)

type action struct {
	name   string
	filled bool
	act    func(gtx Context)
}

type field struct {
	line   *line
	hint   string
	hintAt time.Time
	masked bool
	seen   float32
	action action
}

type cell struct {
	letters        []letter
	width          float32
	hidden, placed float32
}

func (intro *Intro) fieldHand() hand {
	hand := intro.giant(fieldText)
	hand.tracking = fieldTracked
	return hand
}

func (field field) cells(gtx Context, hand hand) []cell {
	line := field.line
	typed := []rune(line.text())
	since := gtx.Now.Sub(line.typedAt)
	cells := make([]cell, len(typed))

	for index, value := range typed {
		letters, width := hand.spell(string(value))
		hidden, placed := kit.B2F(field.masked), float32(1)

		if line.grew && index == len(typed)-1 && !kit.Still() {
			hidden *= share(since-letterShown, letterHide)
			placed = kit.EaseOut(float32(clamp01(since.Seconds() / letterPut.Seconds())))

			if placed < 1 || (field.masked && hidden < 1) {
				gtx.Execute(op.InvalidateCmd{})
			}
		}

		hidden = min(hidden, 1-field.seen)
		cells[index] = cell{letters: letters, width: mix(width, dotPitch*hand.size, hidden), hidden: hidden, placed: placed}
	}

	return cells
}

func (cell cell) paint(gtx Context, hand hand, across float32, ink color.NRGBA) {
	down := letterReach * hand.size * (1 - cell.placed)

	for _, letter := range cell.letters {
		hand.paint(gtx, letter, f32.Pt(across+letter.left, down+baseline*hand.size), kit.Fade(ink, cell.placed*(1-cell.hidden)))
	}

	side := dotSide * hand.size * cell.hidden
	shape := block.Shape{X: across + (cell.width-side)/2, Y: -side / 2, Width: side, Height: side, Radius: side / 2}
	paintShape(gtx, shape, kit.Fade(ink, cell.hidden))
}

func placeOf(cells []cell, rune int) (across float32) {
	for _, cell := range cells[:min(rune, len(cells))] {
		across += cell.width
	}

	return across
}

func runeAt(cells []cell, across float32) int {
	for index, cell := range cells {
		if across < cell.width/2 {
			return index
		}

		across -= cell.width
	}

	return len(cells)
}

func (intro *Intro) drawField(gtx Context, field field, center float32, ink color.NRGBA, live bool) (right float32) {
	line, page := field.line, intro.page

	if live {
		line.listen(gtx, intro.app.Kit())
	}

	giant := page.giant
	shape := block.Shape{X: page.left + line.shaken(gtx, page), Y: center - fieldTall*giant/2, Width: min(fieldWide*giant, page.room()), Height: fieldTall * giant, Radius: fieldCorner * giant}
	lit := intro.lit(gtx, line, hoverKey, gtx.Focused(&line.editor))
	paintShape(gtx, shape, kit.Fade(ink, fieldFill))
	kit.Border(gtx, shape.Area(), shape.Corner(), gtx.Metric.PxPerDp, soft(kit.Fade(ink, mix(fieldRim, fieldLit, lit))))

	hand := intro.fieldHand()
	cells := field.cells(gtx, hand)
	actionWide := intro.actionWidth(field.action)
	room := shape.Width - 2*fieldPad*giant - actionWide
	caret, _ := line.editor.Selection()
	hidden := max(placeOf(cells, caret)+thinCaret*hand.size-room, 0)

	intro.stage.offer(live, target{area: shape.Area(), owner: line, typing: true, act: func(gtx Context, across float32) {
		rune := runeAt(cells, across-fieldPad*giant+hidden)
		line.editor.SetCaret(rune, rune)
	}})

	left := shape.X + fieldPad*giant
	window := clip.Rect(image.Rect(int(left-fieldSpill*giant), shape.Area().Min.Y, int(left+room+fieldSpill*giant), shape.Area().Max.Y)).Push(gtx.Ops)
	intro.drawFieldText(gtx, field, hand, cells, f32.Pt(left-hidden, center), room, ink)
	window.Pop()
	intro.drawAction(gtx, field, shape, actionWide, ink, live)
	return shape.X + shape.Width
}

func (intro *Intro) drawFieldText(gtx Context, field field, hand hand, cells []cell, place f32.Point, room float32, ink color.NRGBA) {
	line := field.line
	defer op.Affine(f32.AffineId().Offset(place)).Push(gtx.Ops).Pop()

	if len(cells) == 0 {
		shown := glided(gtx, gtx.Now.Sub(field.hintAt), hintTime)
		hand.fitted(field.hint, room).write(gtx, field.hint, f32.Pt(fieldHintGap*hand.size, 0), kit.Fade(ink, fieldHint*shown))
	}

	line.drawSelection(gtx, hand.size, func(rune int) float32 { return placeOf(cells, rune) }, ink)

	for index, cell := range cells {
		cell.paint(gtx, hand, placeOf(cells, index), ink)
	}

	caret, _ := line.editor.Selection()
	line.drawCaret(gtx, hand.size, placeOf(cells, caret), ink)
}

func (intro *Intro) actionHand() hand {
	hand := intro.giant(actionText)
	hand.tracking = 0
	return hand
}

func (intro *Intro) actionWidth(action action) float32 {
	_, width := intro.actionHand().spell(action.name)
	return width + 2*actionPad*intro.page.giant
}

func (intro *Intro) drawAction(gtx Context, field field, shape block.Shape, width float32, ink color.NRGBA, live bool) {
	present := field.line.editor.Len() > 0
	shown := intro.lit(gtx, field.line, chosenKey, present)

	if shown <= 0 {
		return
	}

	inset := fieldInset * intro.page.giant
	owner := &field.line.editor
	hover := intro.lit(gtx, owner, hoverKey, live && intro.stage.hovers(owner))
	button := block.Shape{X: shape.X + shape.Width - inset - width, Y: shape.Y + inset, Width: width, Height: shape.Height - 2*inset, Radius: shape.Radius - inset}
	tint := kit.Fade(ink, shown*mix(actionQuiet, 1, hover))

	if field.action.filled {
		tint = kit.Fade(intro.tones(gtx.Now).dye.Base, shown*float32(ink.A)/0xff)
		paintShape(gtx, button, kit.Fade(ink, shown*mix(0.88, 1, hover)))
	}

	intro.actionHand().write(gtx, field.action.name, f32.Pt(button.X+actionPad*intro.page.giant, shape.Y+shape.Height/2), tint)
	intro.stage.offer(live && present, target{area: button.Area(), owner: owner, act: func(gtx Context, _ float32) { field.action.act(gtx) }})
}
