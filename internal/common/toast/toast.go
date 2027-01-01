package toast

import (
	"image"
	"slices"
	"sync"
	"time"

	"gioui.org/font"
	"gioui.org/gesture"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/windgatesh/windgate/internal/common/icons"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/common/theme"
)

const (
	toastLife  = 5 * time.Second
	toastHold  = 2 * time.Second
	toastWidth = unit.Dp(380)
	toastPad   = unit.Dp(14)
	tileSize   = unit.Dp(34)
	tileRadius = unit.Dp(9)
	tileTint   = 0.16
	closeSize  = unit.Dp(20)
	pillLift   = 0.1
	lineLift   = 0.06
	pillHover  = 0.18
	maxToasts  = 4
	keyAction  = 0xf0
	keyClose   = 0xf1
	keyTuck    = 0xf2
)

type toastKind uint8

const (
	toastInfo toastKind = iota
	toastSuccess
	toastError
	toastNotice
)

type (
	Context    = layout.Context
	Dimensions = layout.Dimensions
)

const toastExit = 260 * time.Millisecond

type toast struct {
	kind    toastKind
	title   string
	message string
	until   time.Time
	hover   gesture.Hover
	held    bool
	close   widget.Clickable
	act     widget.Clickable
	label   string
	action  func()
	appear  kit.Anim
	leaving bool
	gone    bool
}

type Stack struct {
	tucked   bool
	mu       sync.Mutex
	items    []*toast
	onChange func()
}

func (stack *Stack) push(it *toast) {
	stack.mu.Lock()
	it.until = time.Now().Add(it.life())
	it.appear.Set(0)
	stack.items = append(stack.items, it)

	if len(stack.items) > maxToasts {
		stack.items = stack.items[len(stack.items)-maxToasts:]
	}

	changed := stack.onChange
	stack.mu.Unlock()

	if changed != nil {
		changed()
	}
}

func (stack *Stack) Info(title, msg string) {
	stack.push(&toast{kind: toastInfo, title: title, message: msg})
}

func (stack *Stack) Notice(title, msg, label string, fn func()) {
	stack.push(&toast{kind: toastNotice, title: title, message: msg, label: label, action: fn})
}

func (stack *Stack) Success(title, msg string) {
	stack.push(&toast{kind: toastSuccess, title: title, message: msg})
}

func (stack *Stack) Error(title, msg string) {
	stack.push(&toast{kind: toastError, title: title, message: msg})
}

func (stack *Stack) SuccessAction(title, msg, label string, fn func()) {
	stack.push(&toast{kind: toastSuccess, title: title, message: msg, label: label, action: fn})
}

func (stack *Stack) ErrorAction(title, msg, label string, fn func()) {
	stack.push(&toast{kind: toastError, title: title, message: msg, label: label, action: fn})
}

func (stack *Stack) Tuck(on bool) {
	stack.tucked = on
}

func (stack *Stack) Layout(gtx Context, ui *kit.Kit) {
	items := stack.step(gtx)

	if len(items) == 0 {
		return
	}

	width := ui.DropWidth(gtx, toastWidth)
	out := ui.Animated(gtx, kit.Key(stack, keyTuck), kit.B2F(!stack.tucked), kit.Normal)
	open, top := float32(0), 0

	macro := op.Record(gtx.Ops)

	for _, it := range items {
		shown := it.shown(gtx)

		if it.leaving && shown <= 0 {
			it.gone = true
			gtx.Execute(op.InvalidateCmd{})
			continue
		}

		shown *= out
		open = max(open, shown)
		top += it.row(gtx, ui, image.Pt(width, gtx.Constraints.Max.Y), top, shown)
	}

	ui.Drop(gtx, image.Pt(width, top), open, macro.Stop())
}

func (it *toast) row(gtx Context, ui *kit.Kit, limit image.Point, top int, shown float32) int {
	macro := op.Record(gtx.Ops)
	nested := gtx
	nested.Constraints = layout.Constraints{Min: image.Pt(limit.X, 0), Max: limit}
	dims := layout.UniformInset(toastPad).Layout(nested, func(gtx Context) Dimensions { return it.layout(gtx, ui) })
	content := macro.Stop()

	height := int(float32(dims.Size.Y) * shown)
	defer op.Offset(image.Pt(0, top)).Push(gtx.Ops).Pop()
	defer clip.Rect{Max: image.Pt(limit.X, height)}.Push(gtx.Ops).Pop()
	it.hover.Add(gtx.Ops)
	defer paint.PushOpacity(gtx.Ops, shown*shown).Pop()
	content.Add(gtx.Ops)
	return height
}

func (stack *Stack) step(gtx Context) []*toast {
	stack.mu.Lock()
	defer stack.mu.Unlock()
	now := time.Now()
	next := time.Time{}
	var live []*toast

	for _, it := range stack.items {
		if it.act.Clicked(gtx) {
			go it.action()
			it.leaving = true
		}

		if it.close.Clicked(gtx) {
			it.leaving = true
		}

		over := it.hover.Update(gtx.Source)

		if stack.tucked || it.held && !over {
			it.until = later(it.until, now.Add(toastHold))
		}

		it.held = over

		if !over && !now.Before(it.until) {
			it.leaving = true
		}

		if it.gone {
			continue
		}

		live = append(live, it)

		if !it.leaving && !over && (next.IsZero() || it.until.Before(next)) {
			next = it.until
		}
	}

	stack.items = live

	if !next.IsZero() {
		gtx.Execute(op.InvalidateCmd{At: next})
	}

	return slices.Clone(live)
}

func later(first, second time.Time) time.Time {
	if first.After(second) {
		return first
	}

	return second
}

func (it *toast) closeButton(gtx Context, ui *kit.Kit) Dimensions {
	th := ui.Th
	size := image.Pt(gtx.Dp(closeSize), gtx.Dp(closeSize))
	shown := ui.Animated(gtx, kit.Key(it, keyClose), kit.B2F(it.held), kit.Fast)
	defer paint.PushOpacity(gtx.Ops, shown).Pop()
	gtx.Constraints = layout.Exact(size)

	return it.close.Layout(gtx, func(gtx Context) Dimensions {
		hover := ui.Hover(gtx, kit.Key(&it.close, keyClose), it.close.Hovered())
		layout.Center.Layout(gtx, func(gtx Context) Dimensions {
			return icons.Close.Layout(gtx, 14, kit.Lerp(th.TextMuted, th.Text, hover))
		})
		kit.Cursor(gtx, size, pointer.CursorPointer)
		return Dimensions{Size: size}
	})
}

func (it *toast) shown(gtx Context) float32 {
	if it.leaving {
		return it.appear.Leave(gtx, 0, toastExit)
	}

	return it.appear.Animate(gtx, 1, kit.Slow)
}

func (it *toast) layout(gtx Context, ui *kit.Kit) Dimensions {
	th := ui.Th
	ic, col := icons.Info, th.TextMuted

	switch it.kind {
	case toastSuccess:
		ic, col = icons.Check, th.Success
	case toastError:
		ic, col = icons.Error, th.Danger
	case toastNotice:
		ic, col = icons.LucideBell, th.Accent
	}

	body := func(gtx Context) Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx Context) Dimensions {
				return ui.Label(gtx, kit.TextStyle{Weight: font.SemiBold, MaxLines: 1}, it.title)
			}),
			layout.Rigid(func(gtx Context) Dimensions {
				if it.message == "" || it.kind == toastNotice {
					return Dimensions{}
				}

				return layout.Inset{Top: 1}.Layout(gtx, func(gtx Context) Dimensions {
					return ui.Label(gtx, kit.TextStyle{Color: th.TextMuted, Size: th.TextSizeSmall, MaxLines: 3}, it.message)
				})
			}),
		)
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx Context) Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx Context) Dimensions {
					size := image.Pt(gtx.Dp(tileSize), gtx.Dp(tileSize))
					kit.RRect(gtx, image.Rectangle{Max: size}, gtx.Dp(tileRadius), theme.Mix(theme.Solid(th.Window), col, tileTint))
					gtx.Constraints = layout.Exact(size)
					return layout.Center.Layout(gtx, func(gtx Context) Dimensions { return ic.Layout(gtx, 18, col) })
				}),
				layout.Rigid(kit.Gap(10)),
				layout.Flexed(1, body),
				layout.Rigid(func(gtx Context) Dimensions {
					if it.action == nil {
						return Dimensions{}
					}

					return layout.Inset{Left: 10}.Layout(gtx, func(gtx Context) Dimensions { return it.pill(gtx, ui) })
				}),
				layout.Rigid(kit.Gap(8)),
				layout.Rigid(func(gtx Context) Dimensions { return it.closeButton(gtx, ui) }),
			)
		}),
		layout.Rigid(func(gtx Context) Dimensions {
			if it.message == "" || it.kind != toastNotice {
				return Dimensions{}
			}

			return layout.Inset{Top: 10}.Layout(gtx, func(gtx Context) Dimensions { return it.line(gtx, ui) })
		}),
	)
}

func (it *toast) pill(gtx Context, ui *kit.Kit) Dimensions {
	th := ui.Th
	hover := ui.Hover(gtx, kit.Key(&it.act, keyAction), it.act.Hovered())

	return it.act.Layout(gtx, func(gtx Context) Dimensions {
		gtx.Constraints.Min = image.Point{}
		tint := kit.Lerp(th.Raised(pillLift), th.Raised(pillHover), hover)
		dims := kit.Background(gtx, tint, th.RadiusSmall, func(gtx Context) Dimensions {
			return layout.Inset{Top: 5, Bottom: 5, Left: 10, Right: 10}.Layout(gtx, func(gtx Context) Dimensions {
				return ui.Label(gtx, kit.TextStyle{Weight: font.Medium, Size: th.TextSizeSmall}, it.label)
			})
		})
		kit.Cursor(gtx, dims.Size, pointer.CursorPointer)
		return dims
	})
}

func (it *toast) line(gtx Context, ui *kit.Kit) Dimensions {
	th := ui.Th
	gtx.Constraints.Min.X = gtx.Constraints.Max.X

	rec := op.Record(gtx.Ops)
	dims := layout.Inset{Top: 7, Bottom: 7, Left: 10, Right: 10}.Layout(gtx, func(gtx Context) Dimensions {
		return ui.Label(gtx, kit.TextStyle{Color: th.Foreground, Size: th.TextSizeSmall, MaxLines: 2, Mono: true}, it.message)
	})
	call := rec.Stop()

	bounds := image.Rectangle{Max: dims.Size}
	area := clip.UniformRRect(bounds, gtx.Dp(6)).Push(gtx.Ops)
	kit.Rect(gtx, bounds, th.Raised(lineLift))
	area.Pop()
	call.Add(gtx.Ops)
	return dims
}

func (stack *Stack) OnChange(fn func()) {
	stack.mu.Lock()
	stack.onChange = fn
	stack.mu.Unlock()
}

func (it *toast) life() time.Duration {
	if it.action != nil {
		return 2 * toastLife
	}

	return toastLife
}
