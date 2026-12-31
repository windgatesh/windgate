package kit

import (
	"image"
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
}

type Rows struct {
	rows    []*rowMotion
	started bool
}

func (rows *Rows) sync(gtx Context, keys []string) {
	known := make(map[string]*rowMotion, len(rows.rows))
	wanted := make(map[string]struct{}, len(keys))
	changes := 0

	for _, key := range keys {
		wanted[key] = struct{}{}
	}

	for _, row := range rows.rows {
		known[row.key] = row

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
			row.shown.Set(B2F(!animate))
		}

		row.gone = false
		merged = append(merged, row)
	}

	leave(nil)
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

		dims := Unfold(gtx, row.shown.Animate(gtx, 1, Slow), func(gtx Context) Dimensions { return content(gtx, places[index]) })
		row.height = dims.Size.Y
		return dims
	})
}
