package onboarding

import (
	"image"
	"image/color"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/common/theme"
	"github.com/windgatesh/windgate/internal/platform/backdrop"
)

const (
	windowTaken = unit.Dp(86)
	windowCard  = unit.Dp(104)
	windowTall  = unit.Dp(164)

	frostInk  = 0.14
	deskInk   = 0.62
	glassInk  = 0.5
	miniLeft  = 0.17
	miniTop   = 0.2
	miniSide  = 0.32
	miniRound = unit.Dp(6)
	miniBar   = unit.Dp(4)
	miniGap   = unit.Dp(11)
	miniInset = unit.Dp(10)
	nameRoom  = unit.Dp(34)
)

var backdropNames = []string{"Solid", "Acrylic"}

func (intro *Intro) window(gtx Context) Dimensions {
	height := intro.stretched(gtx, windowTaken, 2, windowCard, windowTall)
	rows := []layout.Widget{intro.labelled("App icon", func(gtx Context) Dimensions {
		return intro.cards(gtx, &intro.appIcon, len(appIcons), height, func(gtx Context, index int, _ float32) {
			layout.Center.Layout(gtx, func(gtx Context) Dimensions { return appTile(gtx, index == 1) })
		})
	})}

	if backdrop.Supported() {
		rows = append(rows, intro.labelled("Background", func(gtx Context) Dimensions {
			return intro.cards(gtx, &intro.backdrop, len(backdropKinds), height, intro.windowCard)
		}))
	}

	return intro.group(gtx, rows...)
}

func frost(gtx Context, area image.Rectangle, tint color.NRGBA, ink float32) {
	size := layout.FPt(area.Size())
	wash := func(from, to f32.Point, share float32) {
		paint.LinearGradientOp{Stop1: from, Color1: kit.Fade(theme.Solid(tint), ink*share), Stop2: to, Color2: kit.Fade(theme.Solid(tint), 0)}.Add(gtx.Ops)
		paint.PaintOp{}.Add(gtx.Ops)
	}
	defer clip.Rect(area).Push(gtx.Ops).Pop()
	wash(f32.Point{}, f32.Pt(size.X*0.6, size.Y*0.8), 1)
	wash(size, f32.Pt(size.X*0.6, size.Y*0.4), 0.6)
}

func (intro *Intro) windowCard(gtx Context, index int, lit float32) {
	ui := intro.app.Kit()
	th := ui.Th
	size := gtx.Constraints.Max
	desk := image.Rect(0, 0, size.X, size.Y-gtx.Dp(nameRoom))
	round := clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(th.Radius)).Push(gtx.Ops)
	frost(gtx, desk, th.Text, deskInk)
	kit.Rect(gtx, image.Rect(0, desk.Max.Y, size.X, desk.Max.Y+1), th.FieldLine)
	left, top := int(float32(desk.Dx())*miniLeft), int(float32(desk.Dy())*miniTop)
	mini := image.Rect(left, top, desk.Max.X-left, desk.Max.Y)
	intro.miniature(gtx, mini, index == 1)
	round.Pop()

	defer op.Offset(image.Pt(0, desk.Max.Y)).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(image.Pt(size.X, size.Y-desk.Max.Y))
	layout.Center.Layout(gtx, func(gtx Context) Dimensions {
		return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: kit.Lerp(th.TextMuted, th.Text, lit)}, backdropNames[index])
	})
}

func (intro *Intro) miniature(gtx Context, area image.Rectangle, glass bool) {
	th := intro.themeOf(intro.app.Settings().Theme)
	corner := gtx.Dp(miniRound)
	shape := clip.RRect{Rect: area, NW: corner, NE: corner}
	fill := theme.Solid(th.Window)

	if glass {
		fill = kit.Fade(fill, glassInk)
	}

	paint.FillShape(gtx.Ops, fill, shape.Op(gtx.Ops))
	inside := shape.Push(gtx.Ops)
	pane := area
	pane.Min.X += int(float32(area.Dx()) * miniSide)
	kit.Rect(gtx, pane, theme.Solid(th.Background))
	bar, gap, inset := gtx.Dp(miniBar), gtx.Dp(miniGap), gtx.Dp(miniInset)

	for row, share := range []float32{0.7, 0.9, 0.5, 0.75} {
		down := area.Min.Y + inset + row*gap
		side := int(float32(pane.Min.X-area.Min.X-2*inset) * share)
		kit.RRect(gtx, image.Rect(area.Min.X+inset, down, area.Min.X+inset+side, down+bar), bar/2, kit.Fade(theme.Solid(th.Text), 0.45))
		line := int(float32(pane.Dx()-2*inset) * share)
		kit.RRect(gtx, image.Rect(pane.Min.X+inset, down, pane.Min.X+inset+line, down+bar), bar/2, th.ANSI[ansiRed+row])
	}

	inside.Pop()
	paint.FillShape(gtx.Ops, kit.Fade(theme.Solid(th.Text), 0.2), clip.Stroke{Path: shape.Path(gtx.Ops), Width: 1}.Op())
}
