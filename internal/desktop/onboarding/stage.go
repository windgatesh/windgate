package onboarding

import (
	"image"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/op/clip"

	"github.com/windgatesh/windgate/internal/common/kit"
)

const (
	scrollStep = 70
	scrollRest = 220 * time.Millisecond
	scrollMost = 1 << 20
	dragStep   = 130
)

type target struct {
	area   image.Rectangle
	owner  any
	typing bool
	act    func(gtx Context, across float32)
}

type stage struct {
	targets  []target
	over     any
	pointer  image.Point
	inside   bool
	pressed  bool
	dragged  bool
	from     float32
	scrolled float32
	rolledAt time.Time
}

func (stage *stage) under() (found target, ok bool) {
	if !stage.inside {
		return target{}, false
	}

	for index := len(stage.targets) - 1; index >= 0; index-- {
		if stage.pointer.In(stage.targets[index].area) {
			return stage.targets[index], true
		}
	}

	return target{}, false
}

func (stage *stage) hovers(owner any) bool {
	return stage.over != nil && stage.over == owner
}

func (stage *stage) begin() {
	stage.over = nil

	if found, ok := stage.under(); ok {
		stage.over = found.owner
	}

	stage.targets = stage.targets[:0]
}

func (stage *stage) offer(live bool, offered target) {
	if live {
		stage.targets = append(stage.targets, offered)
	}
}

func (stage *stage) point(position f32.Point) {
	stage.pointer, stage.inside = position.Round(), true
}

func (stage *stage) roll(now time.Time, distance float32) (direction int) {
	if now.Sub(stage.rolledAt) > scrollRest {
		stage.scrolled = 0
	}

	stage.rolledAt = now
	stage.scrolled += distance

	if stage.scrolled < scrollStep && stage.scrolled > -scrollStep {
		return 0
	}

	direction = 1

	if stage.scrolled < 0 {
		direction = -1
	}

	stage.scrolled = 0
	return direction
}

func (stage *stage) drag(position f32.Point, reach float32) (direction int) {
	away := position.Y - stage.from

	if !stage.pressed || (away < reach && away > -reach) {
		return 0
	}

	stage.from, stage.dragged = position.Y, true

	if away > 0 {
		return -1
	}

	return 1
}

func (intro *Intro) readStage(gtx Context) {
	stage := &intro.stage
	area := clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops)
	event.Op(gtx.Ops, stage)

	if found, ok := stage.under(); ok && found.typing {
		pointer.CursorText.Add(gtx.Ops)
	} else if ok {
		pointer.CursorPointer.Add(gtx.Ops)
	}

	area.Pop()

	for {
		ev, ok := gtx.Event(pointer.Filter{
			Target:  stage,
			Kinds:   pointer.Press | pointer.Drag | pointer.Release | pointer.Move | pointer.Enter | pointer.Leave | pointer.Cancel | pointer.Scroll,
			ScrollY: pointer.ScrollRange{Min: -scrollMost, Max: scrollMost},
		})

		if !ok {
			return
		}

		if moved, isPointer := ev.(pointer.Event); isPointer {
			intro.pointed(gtx, moved)
		}
	}
}

func (intro *Intro) pointed(gtx Context, moved pointer.Event) {
	stage := &intro.stage
	stage.point(moved.Position)

	switch moved.Kind {
	case pointer.Leave, pointer.Cancel:
		stage.inside, stage.pressed = false, false
	case pointer.Press:
		stage.pressed, stage.dragged, stage.from = true, false, moved.Position.Y
	case pointer.Drag:
		intro.turn(gtx.Now, stage.drag(moved.Position, dragStep*intro.page.giant))
	case pointer.Scroll:
		intro.turn(gtx.Now, stage.roll(gtx.Now, moved.Scroll.Y))
	case pointer.Release:
		found, ok := stage.under()

		if clicked := stage.pressed && !stage.dragged; clicked && ok {
			found.act(gtx, moved.Position.X-float32(found.area.Min.X))
		}

		stage.pressed, intro.refocus = false, true
	}
}

func (intro *Intro) turn(now time.Time, direction int) {
	if direction == 0 {
		return
	}

	switch intro.step {
	case stepTheme:
		intro.pickTheme(now, intro.themes.at+direction)
	case stepBackground:
		intro.pickGlass(intro.glass.wheel.at + direction)
	case stepFont:
		intro.pickFace(now, intro.faces.at+direction)
	case stepServers:
		intro.servers.scroll(direction)
	case stepPassword:
		intro.pickLock(now, intro.password.wheel.at+direction)
	}
}

func (intro *Intro) keyFilters() []event.Filter {
	var focused event.Tag

	switch intro.step {
	case stepServers:
		focused = &intro.servers.line.editor
	case stepPassword:
		focused = &intro.password.line.editor
	}

	names := []key.Name{key.NameUpArrow, key.NameDownArrow, key.NameReturn, key.NameEnter, key.NameEscape}

	if intro.step == stepHome {
		names = append(names, key.NameSpace, key.NameRightArrow)
	}

	filters := make([]event.Filter, 0, 2*len(names))

	for _, name := range names {
		filters = append(filters, key.Filter{Name: name})

		if focused != nil {
			filters = append(filters, key.Filter{Focus: focused, Name: name})
		}
	}

	return filters
}

func (intro *Intro) readKeys(gtx Context) {
	for !intro.Leaving() {
		ev, ok := gtx.Event(intro.keyFilters()...)

		if !ok {
			return
		}

		pressed, isKey := ev.(key.Event)

		if !isKey || pressed.State != key.Press {
			continue
		}

		switch pressed.Name {
		case key.NameUpArrow:
			intro.turn(gtx.Now, -1)
		case key.NameDownArrow:
			intro.turn(gtx.Now, 1)
		case key.NameEscape:
			intro.back(gtx.Now)
		default:
			intro.advance(gtx)
		}
	}
}

func (intro *Intro) readClicks(gtx Context) {
	for index := range intro.corner.names {
		if intro.corner.names[index].Clicked(gtx) && !intro.Leaving() {
			intro.goTo(index+1, gtx.Now)
			intro.refocus = true
		}
	}

	for index := range intro.aside.styles {
		if intro.aside.styles[index].Clicked(gtx) {
			intro.pickCaret(index)
			intro.refocus = true
		}
	}

	if intro.aside.peek.Clicked(gtx) {
		intro.password.seen = !intro.password.seen
		intro.refocus = true
	}

	if intro.forward.click.Clicked(gtx) && !intro.Leaving() {
		intro.refocus = true
		intro.advance(gtx)
	}
}

func (intro *Intro) lit(gtx Context, owner any, kind uint8, on bool) float32 {
	return intro.app.Kit().Animated(gtx, kit.Key(owner, kind), kit.B2F(on), kit.Normal)
}
