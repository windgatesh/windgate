package onboarding

import (
	"image"
	"image/color"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"github.com/windgatesh/windgate/internal/common/block"
	"github.com/windgatesh/windgate/internal/common/fonts"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/common/theme"
	"github.com/windgatesh/windgate/internal/core/config"
)

const (
	turnTime  = 620 * time.Millisecond
	turnStep  = 22 * time.Millisecond
	turnReach = 90

	blinkEvery = 1150 * time.Millisecond
	blinkOn    = 632 * time.Millisecond
	blinkInk   = 0.12

	caretGap    = 0.12
	caretWidth  = 0.56
	caretHeight = 0.98
	caretThin   = 0.07
	caretLine   = 0.09
	caretTime   = 400 * time.Millisecond
	thinCaret   = 0.045
	thinHeight  = 0.86
)

var (
	cursorStyles = []string{config.CursorBlock, config.CursorBar, config.CursorUnderline}
	cursorNames  = []string{"Block", "Bar", "Underline"}
)

type turned struct {
	at      time.Time
	heading float32
}

type caret struct {
	style               int
	width, height, down kit.Anim
	since               time.Time
}

func (intro *Intro) pickTheme(now time.Time, index int) {
	index = min(max(index, 0), len(theme.Names)-1)

	if index == intro.themes.at {
		return
	}

	intro.themes.at = index
	intro.repaint(now, func() {
		intro.apply(func(settings *config.Settings) { settings.Theme = theme.Names[index] })
	})
}

func (intro *Intro) drawThemes(gtx Context, ink color.NRGBA, live bool) {
	hand := intro.giant(wheelText)

	intro.roll(gtx, &intro.themes, len(theme.Labels), true, ink, live, func(index int) { intro.pickTheme(time.Now(), index) }, func(gtx Context, spoke spoke) float32 {
		return hand.fitted(theme.Labels[spoke.index], intro.page.room()).write(gtx, theme.Labels[spoke.index], spoke.place, spoke.ink)
	})
}

func (intro *Intro) pickFace(now time.Time, index int) {
	index = min(max(index, 0), len(fonts.TerminalFonts)-1)

	if index == intro.faces.at {
		return
	}

	intro.turned = turned{at: now, heading: 1}

	if index < intro.faces.at {
		intro.turned.heading = -1
	}

	intro.faces.at = index
	intro.apply(func(settings *config.Settings) { settings.TerminalFont = fonts.TerminalFonts[index] })
}

func (intro *Intro) pickCaret(index int) {
	intro.caret.style, intro.caret.since = index, time.Now()
	intro.apply(func(settings *config.Settings) { settings.CursorStyle = cursorStyles[index] })
}

func (intro *Intro) mono(family string) hand {
	if intro.terminals == nil {
		intro.terminals = fonts.Terminals()
	}

	return hand{shaper: intro.terminals, face: font.Font{Typeface: font.Typeface(family)}, size: wheelMono * intro.page.giant, tracking: monoTracking}
}

func (intro *Intro) drawFaces(gtx Context, ink color.NRGBA, live bool) {
	families := fonts.TerminalFonts

	intro.roll(gtx, &intro.faces, len(families), false, ink, live, func(index int) { intro.pickFace(time.Now(), index) }, func(gtx Context, spoke spoke) float32 {
		family := families[spoke.index]
		hand := intro.mono(family).fitted(family, intro.page.room()*0.9)
		letters, width := hand.spell(family)

		for index, letter := range letters {
			shown := float32(1)

			if spoke.index == intro.faces.at {
				shown = glided(gtx, gtx.Now.Sub(intro.turned.at)-time.Duration(index)*turnStep, turnTime)
			}

			down := intro.turned.heading * turnReach * intro.page.giant * (1 - shown)
			hand.paint(gtx, letter, f32.Pt(letter.left, down+baseline*hand.size), kit.Fade(spoke.ink, shown))
		}

		intro.drawCaret(gtx, hand.size, width, spoke, live)
		return width
	})
}

func (intro *Intro) drawCaret(gtx Context, size, width float32, spoke spoke, live bool) {
	if spoke.index != intro.faces.at {
		return
	}

	caret := &intro.caret
	wide, high, down := float32(caretWidth), float32(caretHeight), float32(0)

	switch cursorStyles[caret.style] {
	case config.CursorBar:
		wide = caretThin
	case config.CursorUnderline:
		high, down = caretLine, (caretHeight-caretLine)/2
	}

	wide, high = caret.width.Animate(gtx, wide, caretTime)*size, caret.height.Animate(gtx, high, caretTime)*size
	center := caret.down.Animate(gtx, down, caretTime) * size
	left := width + caretGap*size
	shape := block.Shape{X: left, Y: center - high/2, Width: wide, Height: high, Radius: 0.02 * size}
	paintShape(gtx, shape, kit.Fade(spoke.ink, spoke.near*blink(gtx, caret.since)))

	page, reach := intro.page, caretWidth*size
	area := image.Rect(int(page.left+left), int(page.center()-size/2), int(page.left+left+reach), int(page.center()+size/2))
	intro.stage.offer(live, target{area: area, owner: caret, act: func(Context, float32) {
		intro.pickCaret((caret.style + 1) % len(cursorStyles))
	}})
}

func blink(gtx Context, since time.Time) float32 {
	if kit.Still() {
		return 1
	}

	beat := gtx.Now.Sub(since) % blinkEvery

	if beat < blinkOn {
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(blinkOn - beat)})
		return 1
	}

	gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(blinkEvery - beat)})
	return blinkInk
}

func paintShape(gtx Context, shape block.Shape, tint color.NRGBA) {
	if shape.Width <= 0 || shape.Height <= 0 || tint.A == 0 {
		return
	}

	defer op.Affine(f32.AffineId().Offset(f32.Pt(shape.X, shape.Y))).Push(gtx.Ops).Pop()
	var path clip.Path
	path.Begin(gtx.Ops)
	radius := min(shape.Radius, shape.Width/2, shape.Height/2)
	arc := radius * 0.4477
	path.MoveTo(f32.Pt(radius, 0))
	path.LineTo(f32.Pt(shape.Width-radius, 0))
	path.CubeTo(f32.Pt(shape.Width-arc, 0), f32.Pt(shape.Width, arc), f32.Pt(shape.Width, radius))
	path.LineTo(f32.Pt(shape.Width, shape.Height-radius))
	path.CubeTo(f32.Pt(shape.Width, shape.Height-arc), f32.Pt(shape.Width-arc, shape.Height), f32.Pt(shape.Width-radius, shape.Height))
	path.LineTo(f32.Pt(radius, shape.Height))
	path.CubeTo(f32.Pt(arc, shape.Height), f32.Pt(0, shape.Height-arc), f32.Pt(0, shape.Height-radius))
	path.LineTo(f32.Pt(0, radius))
	path.CubeTo(f32.Pt(0, arc), f32.Pt(arc, 0), f32.Pt(radius, 0))
	path.Close()
	paint.FillShape(gtx.Ops, soft(tint), clip.Outline{Path: path.End()}.Op())
}
