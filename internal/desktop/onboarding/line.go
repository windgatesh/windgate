package onboarding

import (
	"image"
	"image/color"
	"math"
	"time"

	"gioui.org/font"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/windgatesh/windgate/internal/common/block"
	"github.com/windgatesh/windgate/internal/common/kit"
)

const (
	shakeTime  = 420 * time.Millisecond
	shakeReach = 24
	shakeTurns = 1.5
	selectInk  = 0.22
	hiddenSize = unit.Sp(12)
)

type line struct {
	editor   widget.Editor
	typedAt  time.Time
	shakenAt time.Time
	count    int
	grew     bool
	fit      kit.Anim
}

func (line *line) text() string {
	return line.editor.Text()
}

func (line *line) clear() {
	line.editor.SetText("")
	line.count, line.grew = 0, false
}

func (line *line) shake(now time.Time) {
	line.shakenAt = now
}

func (line *line) shaken(gtx Context, page page) float32 {
	progress := float32(gtx.Now.Sub(line.shakenAt).Seconds() / shakeTime.Seconds())

	if progress >= 1 || kit.Still() {
		return 0
	}

	gtx.Execute(op.InvalidateCmd{})
	return -shakeReach * page.giant * (1 - progress) * float32(math.Sin(float64(progress*shakeTurns*2*math.Pi)))
}

func (line *line) listen(gtx Context, ui *kit.Kit) {
	hidden := clip.Rect(image.Rectangle{}).Push(gtx.Ops)
	macro := op.Record(gtx.Ops)
	nothing := macro.Stop()
	gtx.Constraints.Min = image.Point{}
	line.editor.SingleLine = true
	line.editor.Layout(gtx, ui.Shaper, font.Font{Typeface: giantFace}, hiddenSize, nothing, nothing)
	hidden.Pop()
	count := line.editor.Len()

	if count != line.count {
		line.grew = count == line.count+1
		line.count, line.typedAt = count, gtx.Now
	}
}

func (line *line) shrink(gtx Context, width, room float32) float32 {
	fit := float32(1)

	if width > room && width > 0 {
		fit = room / width
	}

	return line.fit.Animate(gtx, fit, kit.Fast)
}

func (line *line) drawCaret(gtx Context, size, across float32, ink color.NRGBA) {
	if !gtx.Focused(&line.editor) {
		return
	}

	wide := thinCaret * size
	shape := block.Shape{X: across, Y: -thinHeight * size / 2, Width: wide, Height: thinHeight * size, Radius: wide / 4}
	paintShape(gtx, shape, kit.Fade(ink, blink(gtx, line.typedAt)))
}

func (line *line) drawSelection(gtx Context, size float32, place func(rune int) float32, ink color.NRGBA) {
	start, end := line.editor.Selection()

	if start == end {
		return
	}

	left, right := place(min(start, end)), place(max(start, end))
	paintShape(gtx, block.Shape{X: left, Y: -thinHeight * size / 2, Width: right - left, Height: thinHeight * size, Radius: 0.04 * size}, kit.Fade(ink, selectInk))
}
