package themegrid

import (
	"image"
	"image/color"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/common/theme"
)

const (
	tileWidth  = unit.Dp(88)
	tileShare  = 0.64
	tileGap    = unit.Dp(12)
	labelGap   = unit.Dp(6)
	labelRoom  = unit.Dp(18)
	ringGap    = unit.Dp(4)
	ringWidth  = 2
	pressScale = 0.05

	chosenKey uint8 = 100
	hoverKey  uint8 = 101
	pressKey  uint8 = 102
)

type Grid struct {
	Tile  unit.Dp
	Share float32

	clicks []widget.Clickable
	themes []*theme.Theme
}

func (grid *Grid) ready() {
	if grid.themes != nil {
		return
	}

	grid.clicks = make([]widget.Clickable, len(theme.Names))

	for _, name := range theme.Names {
		grid.themes = append(grid.themes, theme.New(name))
	}
}

func (grid *Grid) Click(index int) {
	grid.ready()
	grid.clicks[index].Click()
}

func (grid *Grid) Clicked(gtx layout.Context) (index int, clicked bool) {
	grid.ready()

	for index := range grid.clicks {
		if grid.clicks[index].Clicked(gtx) {
			return index, true
		}
	}

	return 0, false
}

func (grid *Grid) Hovered() (index int, hovered bool) {
	for index := range grid.clicks {
		if grid.clicks[index].Hovered() {
			return index, true
		}
	}

	return 0, false
}

func (grid *Grid) Layout(gtx layout.Context, ui *kit.Kit, selected int) layout.Dimensions {
	grid.ready()
	every := make([]int, len(grid.themes))

	for index := range every {
		every[index] = index
	}

	return grid.LayoutOf(gtx, ui, selected, every)
}

func (grid *Grid) Shade(dark bool) (indices []int) {
	grid.ready()

	for index, built := range grid.themes {
		if built.Dark == dark {
			indices = append(indices, index)
		}
	}

	return indices
}

func (grid *Grid) LayoutOf(gtx layout.Context, ui *kit.Kit, selected int, indices []int) layout.Dimensions {
	grid.ready()
	gap, margin := gtx.Dp(tileGap), gtx.Dp(ringGap)
	room := gtx.Constraints.Max.X - 2*margin
	tile := gtx.Dp(max(grid.Tile, 0))

	if tile == 0 {
		tile = gtx.Dp(tileWidth)
	}

	share := grid.Share

	if share == 0 {
		share = tileShare
	}

	columns := max((room+gap)/(tile+gap), 1)
	width := (room - gap*(columns-1)) / columns
	size := image.Pt(width, int(float32(width)*share))
	height := size.Y + gtx.Dp(labelGap) + gtx.Dp(labelRoom)
	rows := (len(indices) + columns - 1) / columns

	for place, index := range indices {
		corner := image.Pt(margin+place%columns*(width+gap), margin+place/columns*(height+gap))
		offset := op.Offset(corner).Push(gtx.Ops)
		grid.tile(gtx, ui, index, size, index == selected)
		offset.Pop()
	}

	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 2*margin+rows*(height+gap)-gap)}
}

func (grid *Grid) tile(gtx layout.Context, ui *kit.Kit, index int, size image.Point, selected bool) {
	click := &grid.clicks[index]
	th := ui.Th
	chosen := ui.Animated(gtx, kit.Key(click, chosenKey), kit.B2F(selected), kit.Slow)
	hover := ui.Hover(gtx, kit.Key(click, hoverKey), click.Hovered())
	press := ui.Animated(gtx, kit.Key(click, pressKey), kit.B2F(click.Pressed()), kit.Fast)
	whole := image.Pt(size.X, size.Y+gtx.Dp(labelGap)+gtx.Dp(labelRoom))
	gtx.Constraints = layout.Exact(whole)
	scale := 1 - pressScale*press
	moved := f32.AffineId().Scale(layout.FPt(size).Div(2), f32.Pt(scale, scale))

	if chosen > 0 {
		gap := gtx.Dp(ringGap)
		ring := op.Affine(moved).Push(gtx.Ops)
		kit.Border(gtx, image.Rectangle{Max: size}.Inset(-gap), gtx.Dp(th.Radius)+gap, float32(gtx.Dp(ringWidth)), kit.Fade(th.Text, chosen))
		ring.Pop()
	}

	click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		transform := op.Affine(moved).Push(gtx.Ops)
		box, radius := image.Rectangle{Max: size}, gtx.Dp(th.Radius)
		thumbnail(gtx, grid.themes[index], size, radius)
		kit.Border(gtx, box, radius, 1, kit.Fade(th.Text, 0.14+0.4*hover))

		transform.Pop()
		return layout.Dimensions{Size: whole}
	})

	spill := 2 * gtx.Dp(tileGap)
	offset := op.Offset(image.Pt(-spill/2, size.Y+gtx.Dp(labelGap))).Push(gtx.Ops)
	gtx.Constraints = layout.Constraints{Min: image.Pt(size.X+spill, 0), Max: image.Pt(size.X+spill, gtx.Dp(labelRoom))}
	ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Align: text.Middle, Color: kit.Lerp(th.TextMuted, th.Text, max(chosen, hover))}, theme.Labels[index])
	offset.Pop()

	area := clip.Rect{Max: whole}.Push(gtx.Ops)
	pass := pointer.PassOp{}.Push(gtx.Ops)
	pointer.CursorPointer.Add(gtx.Ops)
	pass.Pop()
	area.Pop()
}

var lines = [][]struct {
	slot  int
	share float32
}{
	{{2, 0.34}, {4, 0.22}, {7, 0.2}},
	{{5, 0.2}, {7, 0.42}},
	{{3, 0.28}, {1, 0.16}},
}

func thumbnail(gtx layout.Context, th *theme.Theme, size image.Point, radius int) {
	defer clip.UniformRRect(image.Rectangle{Max: size}, radius).Push(gtx.Ops).Pop()
	unit := float32(size.X) / 100
	px := func(value float32) int { return int(value*unit + 0.5) }
	bar := func(left, top, width float32, tint color.NRGBA) {
		kit.RRect(gtx, image.Rect(px(left), px(top), px(left+width), px(top)+max(px(3.6), 2)), max(px(1.8), 1), tint)
	}
	kit.Rect(gtx, image.Rectangle{Max: size}, theme.Solid(th.Window))
	sheet := clip.RRect{Rect: image.Rect(px(32), px(13), size.X+radius, size.Y+radius), NW: radius}
	paint.FillShape(gtx.Ops, theme.Solid(th.Background), sheet.Op(gtx.Ops))
	bar(8, 8, 12, th.Accent)

	for index, width := range [3]float32{16, 13, 15} {
		bar(8, 22+float32(index)*9, width, kit.Fade(th.Text, 0.35))
	}

	for row, line := range lines {
		left := float32(40)

		for _, piece := range line {
			width := piece.share * 56
			bar(left, 23+float32(row)*9, width, th.ANSI[piece.slot])
			left += width + 3
		}
	}

	kit.RRect(gtx, image.Rect(px(40), px(49), px(43.5), px(55)), 1, th.Cursor)
}
