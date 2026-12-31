package kit

import (
	"image"
	"math"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
)

const (
	revealHidden = 0.002
	revealRise   = unit.Dp(8)
	appearRise   = unit.Dp(10)
	manyRows     = 12
)

const (
	keyReveal uint8 = iota + 240
	keyAppear
	keyProblem
)

func (ui *Kit) Reveal(gtx Context, owner any, open bool, content layout.Widget) Dimensions {
	shown := ui.Animated(gtx, Key(owner, keyReveal), B2F(open), Slow)

	if shown <= revealHidden {
		return Dimensions{}
	}

	if !open {
		gtx = gtx.Disabled()
	}

	return Unfold(gtx, shown, content)
}

func Unfold(gtx Context, shown float32, content layout.Widget) Dimensions {
	if shown >= 1 {
		return content(gtx)
	}

	macro := op.Record(gtx.Ops)
	dims := content(gtx)
	call := macro.Stop()
	height := int(float32(dims.Size.Y) * shown)
	defer clip.Rect{Max: image.Pt(dims.Size.X, height)}.Push(gtx.Ops).Pop()
	defer paint.PushOpacity(gtx.Ops, shown).Pop()
	defer op.Offset(image.Pt(0, int(float32(gtx.Dp(revealRise))*(1-shown)))).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
	return Dimensions{Size: image.Pt(dims.Size.X, height)}
}

func (ui *Kit) Appearing(gtx Context, owner any, dur time.Duration) float32 {
	motion := ui.anim(gtx, Key(owner, keyAppear))

	if motion.seen+1 < ui.frame {
		motion.Set(0)
	}

	motion.seen = ui.frame
	return motion.Animate(gtx, 1, dur)
}

func (ui *Kit) Appear(gtx Context, owner any, content layout.Widget) Dimensions {
	return Rise(gtx, ui.Appearing(gtx, owner, Slow), image.Pt(0, gtx.Dp(appearRise)), content)
}

func Rise(gtx Context, shown float32, from image.Point, content layout.Widget) Dimensions {
	if shown >= 1 {
		return content(gtx)
	}

	left := 1 - shown
	defer paint.PushOpacity(gtx.Ops, max(shown, 0)).Pop()
	defer op.Offset(image.Pt(int(float32(from.X)*left), int(float32(from.Y)*left))).Push(gtx.Ops).Pop()
	return content(gtx)
}

type rowMotion struct {
	key    string
	shown  Anim
	height int
	gone   bool
	laid   bool
	top    int
	slide  Anim
	from   image.Point
}

func (row *rowMotion) extent(now time.Time) int {
	if row.gone {
		return int(float32(row.height) * row.shown.Value(now))
	}

	return row.height
}

func (row *rowMotion) offset(now time.Time) image.Point {
	left := row.slide.Value(now)
	return image.Pt(int(float32(row.from.X)*left), int(float32(row.from.Y)*left))
}

func (row *rowMotion) slideFrom(from image.Point) {
	row.from = from
	row.slide.Set(1)
}

type Rows struct {
	Instant map[string]struct{}

	rows    []*rowMotion
	started bool
}

func (rows *Rows) Carry(key string, from image.Point) {
	for _, row := range rows.rows {
		if row.key == key && !row.gone {
			row.slideFrom(from)
		}
	}
}

func (rows *Rows) Rename(rename func(key string) string) {
	for _, row := range rows.rows {
		if !row.gone {
			row.key = rename(row.key)
		}
	}
}

func (rows *Rows) Top(now time.Time, key string) (int, bool) {
	top := 0

	for _, row := range rows.rows {
		if row.key == key && !row.gone {
			return top, true
		}

		top += row.extent(now)
	}

	return 0, false
}

func (rows *Rows) Scrolled(now time.Time, list *ScrollList) int {
	top := list.Position.Offset

	for _, row := range rows.rows[:min(list.Position.First, len(rows.rows))] {
		top += row.extent(now)
	}

	return top
}

func (rows *Rows) At(now time.Time, below int) (string, int) {
	if below < 0 {
		return "", 0
	}

	last := ""

	for _, row := range rows.rows {
		height := row.extent(now)

		if !row.gone {
			last = row.key
		}

		if below < height {
			return last, below
		}

		below -= height
	}

	return last, math.MaxInt32
}

func (rows *Rows) slideMoved(now time.Time, merged []*rowMotion) {
	top := 0

	for _, row := range merged {
		if moved := row.top - top; moved != 0 && !row.gone && row.laid {
			row.slideFrom(row.offset(now).Add(image.Pt(0, moved)))
		}

		top += row.extent(now)
	}
}

func (rows *Rows) sync(gtx Context, keys []string) {
	known := make(map[string]*rowMotion, len(rows.rows))
	wanted := make(map[string]struct{}, len(keys))
	changes, top := 0, 0

	for _, key := range keys {
		wanted[key] = struct{}{}
	}

	for _, row := range rows.rows {
		known[row.key] = row
		row.top = top
		top += row.extent(gtx.Now)

		if _, kept := wanted[row.key]; !kept && !row.gone {
			changes++
		}
	}

	for _, key := range keys {
		if row := known[key]; row == nil || row.gone {
			changes++
		}
	}

	animate := rows.started && changes <= manyRows
	rows.started = true
	merged := make([]*rowMotion, 0, len(keys)+changes)
	pending := rows.rows

	leave := func(until *rowMotion) {
		for len(pending) > 0 {
			row := pending[0]

			if row == until {
				pending = pending[1:]
				return
			}

			if _, kept := wanted[row.key]; kept {
				return
			}

			pending = pending[1:]
			row.gone = true

			if animate && row.height > 0 && row.shown.Leave(gtx, 0, Normal) > revealHidden {
				merged = append(merged, row)
			}
		}
	}

	for _, key := range keys {
		row := known[key]
		leave(row)

		if row == nil {
			row = &rowMotion{key: key}
			_, instant := rows.Instant[key]
			row.shown.Set(B2F(!animate || instant))
		}

		row.gone = false
		merged = append(merged, row)
	}

	leave(nil)

	if animate {
		rows.slideMoved(gtx.Now, merged)
	}

	rows.rows = merged
}

func (ui *Kit) RowList(gtx Context, list *ScrollList, rows *Rows, keys []string, content layout.ListElement) Dimensions {
	rows.sync(gtx, keys)
	places := make([]int, len(rows.rows))
	next := 0

	for index, row := range rows.rows {
		places[index] = next

		if !row.gone {
			next++
		}
	}

	return ui.List(gtx, list, len(rows.rows), func(gtx Context, index int) Dimensions {
		row := rows.rows[index]

		if row.gone {
			shown := row.shown.Value(gtx.Now)
			return Dimensions{Size: image.Pt(gtx.Constraints.Max.X, int(float32(row.height)*shown))}
		}

		macro := op.Record(gtx.Ops)
		dims := Unfold(gtx, row.shown.Animate(gtx, 1, Slow), func(gtx Context) Dimensions { return content(gtx, places[index]) })
		call := macro.Stop()
		row.height, row.laid = dims.Size.Y, true
		row.slide.Animate(gtx, 0, Slow)
		defer op.Offset(row.offset(gtx.Now)).Push(gtx.Ops).Pop()
		call.Add(gtx.Ops)
		return dims
	})
}
