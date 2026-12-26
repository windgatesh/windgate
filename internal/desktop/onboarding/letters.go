package onboarding

import (
	"image"
	"math"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"github.com/windgatesh/windgate/internal/common/block"
	"github.com/windgatesh/windgate/internal/common/kit"
)

const (
	letterTime  = 640 * time.Millisecond
	letterEvery = 16 * time.Millisecond
	letterReach = 0.75

	writeAt     = 320 * time.Millisecond
	writeLine   = 560 * time.Millisecond
	writeFold   = 90 * time.Millisecond
	writeEvery  = writeLine + 2*writeFold
	writeLength = writeAt + writeEvery + writeLine
)

type line struct {
	from float32
	end  block.Shape
}

func (intro *Intro) letters(gtx Context, style kit.TextStyle, value string, shown func(order int, along float32) float32) Dimensions {
	ui := intro.app.Kit()
	macro := op.Record(gtx.Ops)
	dims := ui.Label(gtx, style, value)
	whole := macro.Stop()
	letters := []rune(value)
	left, settled := 0, true

	for order := range letters {
		settled = settled && shown(order, 0) >= 1 && shown(order, 1) >= 1
	}

	if settled {
		whole.Add(gtx.Ops)
		return dims
	}

	gtx.Execute(op.InvalidateCmd{})

	for order := range letters {
		right := intro.widthOf(gtx, style, string(letters[:order+1]))
		raised := shown(order, float32(left)/float32(max(dims.Size.X, 1)))

		if raised > 0 {
			column := clip.Rect(image.Rect(left, 0, right, dims.Size.Y)).Push(gtx.Ops)
			moved := op.Affine(f32.AffineId().Offset(f32.Pt(0, (1-raised)*letterReach*float32(dims.Size.Y)))).Push(gtx.Ops)
			faded := paint.PushOpacity(gtx.Ops, min(raised*1.4, 1))
			whole.Add(gtx.Ops)
			faded.Pop()
			moved.Pop()
			column.Pop()
		}

		left = right
	}

	return dims
}

func (intro *Intro) widthOf(gtx Context, style kit.TextStyle, value string) int {
	defer op.Record(gtx.Ops).Stop()
	gtx.Constraints.Min = image.Point{}
	style.MaxLines = 1
	return intro.app.Kit().Label(gtx, style, strings.ReplaceAll(value, " ", "\u00a0")).Size.X
}

func (intro *Intro) title(gtx Context, value string, style kit.TextStyle) Dimensions {
	if _, leaving := intro.shownStep(gtx.Now); leaving {
		return intro.rise(0, func(gtx Context) Dimensions { return intro.app.Kit().Label(gtx, style, value) })(gtx)
	}

	return intro.letters(gtx, style, value, staggered(gtx.Now.Sub(intro.stepAt)-stepExit))
}

func staggered(since time.Duration) func(order int, along float32) float32 {
	return func(order int, _ float32) float32 {
		return landed(since - time.Duration(order)*letterEvery)
	}
}

func written(since time.Duration, row int) func(order int, along float32) float32 {
	return func(_ int, along float32) float32 {
		passed := time.Duration(unease(float64(along)) * float64(writeLine))
		return landed(since - writeAt - time.Duration(row)*writeEvery - passed)
	}
}

func landed(since time.Duration) float32 {
	if kit.Still() {
		return 1
	}

	return kit.EaseOut(float32(clamp01(since.Seconds() / letterTime.Seconds())))
}

func unease(share float64) float64 {
	return 0.5 - math.Sin(math.Asin(1-2*clamp01(share))/3)
}

func (intro *Intro) phrase(gtx Context, style kit.TextStyle, since time.Duration, arriving bool) Dimensions {
	width := gtx.Constraints.Max.X
	gtx.Constraints.Min = image.Point{}
	style.MaxLines = 1
	down := 0

	for row, value := range homePhrase {
		shown := staggered(since - stepExit - time.Duration(row)*homeStagger)

		if arriving {
			shown = written(since, row)
		}

		left := (width - intro.widthOf(gtx, style, value)) / 2
		moved := op.Offset(image.Pt(left, down)).Push(gtx.Ops)
		dims := intro.letters(gtx, style, value, shown)
		moved.Pop()

		tall := float32(dims.Size.Y)
		intro.lines[row] = line{from: float32(left), end: block.Shape{
			X:      float32(left+dims.Size.X) + tall*phraseGap,
			Y:      float32(down) + tall*(1-phraseHeight)/2,
			Width:  tall * phraseWidth,
			Height: tall * phraseHeight,
			Radius: tall * phraseRound,
		}}
		down += dims.Size.Y
	}

	return Dimensions{Size: image.Pt(width, down)}
}

func (intro *Intro) writing(since time.Duration) block.Shape {
	since -= writeAt
	row := 0

	if since >= writeLine+writeFold {
		row, since = 1, since-writeEvery
	}

	unfolded := share(since+writeFold, writeFold)

	if row == 0 {
		unfolded *= 1 - share(since-writeLine, writeFold)
	}

	line := intro.lines[row]
	shape := line.end
	shape.X = line.from + (line.end.X-line.from)*share(since, writeLine)
	shape.Y += shape.Height * (1 - unfolded) / 2
	shape.Height *= unfolded
	return shape
}
