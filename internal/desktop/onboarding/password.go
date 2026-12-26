package onboarding

import (
	"image"
	"image/color"
	"time"

	"gioui.org/f32"
	"gioui.org/op"

	"github.com/windgatesh/windgate/internal/common/block"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/core/vault"
)

const (
	withoutPassword = 0
	withPassword    = 1

	askFirst = "Master password"
	askAgain = "Once more"
	askWrong = "Not the same"

	letterShown = 650 * time.Millisecond
	letterHide  = 170 * time.Millisecond
	letterPut   = 320 * time.Millisecond
	letterReach = 34
	askTime     = 560 * time.Millisecond
	askReach    = 60
	askInk      = 0.3
	wrongWait   = 400 * time.Millisecond
	dotPitch    = 0.40
	dotSide     = 0.21
)

type password struct {
	wheel    wheel
	line     line
	required bool
	first    string
	ask      string
	askedAt  time.Time
	seen     bool
	seeing   kit.Anim
}

func (password *password) start(required bool) {
	password.required, password.ask = required, askFirst

	if required {
		password.wheel.at = withPassword
	}
}

func (password *password) forget() {
	password.line.clear()
	password.first, password.ask, password.askedAt = "", askFirst, time.Time{}
}

func (password *password) say(ask string, at time.Time) {
	password.line.clear()
	password.ask, password.askedAt = ask, at
}

func (password *password) missing() int {
	typed := password.line.editor.Len()

	if password.first != "" || typed == 0 {
		return 0
	}

	return max(vault.MinPassword-typed, 0)
}

func (password *password) confirm(now time.Time) (chosen string, ok bool) {
	typed := password.line.text()

	switch {
	case password.first == "" && len([]rune(typed)) < vault.MinPassword:
		password.line.shake(now)
	case password.first == "":
		password.first = typed
		password.say(askAgain, now)
	case typed != password.first:
		password.first = ""
		password.line.shake(now)
		password.say(askWrong, now.Add(wrongWait))
	default:
		return typed, true
	}

	return "", false
}

func (intro *Intro) pickLock(now time.Time, index int) {
	password := &intro.password
	index = min(max(index, withoutPassword), withPassword)

	if index == password.wheel.at || password.required {
		return
	}

	password.wheel.at = index
	password.forget()
	password.line.typedAt = now
	intro.refocus = true
}

func (intro *Intro) sealed(now time.Time) bool {
	if intro.password.wheel.at == withoutPassword {
		return true
	}

	chosen, ok := intro.password.confirm(now)
	intro.refocus = true

	if !ok {
		return false
	}

	if err := intro.app.Vault().SetPassword("", chosen); err != nil {
		intro.app.Toasts().Error("Couldn't set the password", err.Error())
		intro.password.forget()
		return false
	}

	intro.password.first = ""
	return true
}

func (intro *Intro) drawPassword(gtx Context, ink color.NRGBA, live bool) {
	password := &intro.password

	if live && password.wheel.at == withPassword {
		password.line.listen(gtx, intro.app.Kit())
	}

	hand := intro.giant(wheelText)

	intro.roll(gtx, &password.wheel, withPassword+1, false, ink, live, func(index int) { intro.pickLock(time.Now(), index) }, func(gtx Context, spoke spoke) float32 {
		if spoke.index == withoutPassword && password.required {
			return 0
		}

		if spoke.index == withoutPassword {
			return hand.fitted("No password", intro.page.room()).write(gtx, "No password", f32.Point{}, spoke.ink)
		}

		return intro.drawSecret(gtx, hand, spoke)
	})
	half := wheelRow * intro.page.giant / 2

	if password.wheel.at == withPassword {
		area := image.Rect(int(intro.page.left), int(intro.page.center()-half), int(intro.page.right), int(intro.page.center()+half))
		intro.stage.offer(live, target{area: area, owner: password, typing: true, act: func(Context, float32) {}})
	}
}

func (intro *Intro) drawSecret(gtx Context, hand hand, spoke spoke) float32 {
	password, page := &intro.password, intro.page
	line := &password.line
	shaken := op.Affine(f32.AffineId().Offset(f32.Pt(line.shaken(gtx, page), 0))).Push(gtx.Ops)
	defer shaken.Pop()
	line.shrinkTo(gtx, hand, password.cells(gtx, hand), page.room())

	if line.editor.Len() == 0 {
		shown := glided(gtx, gtx.Now.Sub(password.askedAt), askTime)
		ask := password.ask

		if gtx.Now.Before(password.askedAt) {
			return 0
		}

		down := askReach * page.giant * (1 - shown)
		tint := kit.Fade(spoke.ink, shown*mix(1, askInk, spoke.near))
		line.drawCaret(gtx, hand.size, 0, spoke.ink)
		return hand.fitted(ask, page.room()).write(gtx, ask, f32.Pt(thinCaret*2*hand.size*spoke.near, down), tint)
	}

	fit := line.fit.Value(gtx.Now)
	defer op.Affine(f32.AffineId().Scale(f32.Point{}, f32.Pt(fit, fit))).Push(gtx.Ops).Pop()
	cells := password.cells(gtx, hand)
	place := func(rune int) (across float32) {
		for _, cell := range cells[:min(rune, len(cells))] {
			across += cell.width
		}

		return across
	}
	line.drawSelection(gtx, hand.size, place, spoke.ink)

	for index, cell := range cells {
		cell.paint(gtx, hand, place(index), page, spoke.ink)
	}

	caret, _ := line.editor.Selection()
	line.drawCaret(gtx, hand.size, place(caret), spoke.ink)
	return place(len(cells)) * fit
}

func (line *line) shrinkTo(gtx Context, hand hand, cells []cell, room float32) {
	width := thinCaret * hand.size

	for _, cell := range cells {
		width += cell.width
	}

	line.shrink(gtx, width, room)
}

type cell struct {
	letters        []letter
	width          float32
	hidden, placed float32
}

func (password *password) cells(gtx Context, hand hand) []cell {
	line := &password.line
	typed := []rune(line.text())
	seen := password.seeing.Animate(gtx, kit.B2F(password.seen), kit.Normal)
	since := gtx.Now.Sub(line.typedAt)
	cells := make([]cell, len(typed))

	for index, value := range typed {
		letters, width := hand.spell(string(value))
		hidden, placed := float32(1), float32(1)

		if line.grew && index == len(typed)-1 && !kit.Still() {
			hidden, placed = share(since-letterShown, letterHide), kit.EaseOut(float32(clamp01(since.Seconds()/letterPut.Seconds())))

			if hidden < 1 {
				gtx.Execute(op.InvalidateCmd{})
			}
		}

		hidden = min(hidden, 1-seen)
		cells[index] = cell{letters: letters, width: mix(width, dotPitch*hand.size, hidden), hidden: hidden, placed: placed}
	}

	return cells
}

func (cell cell) paint(gtx Context, hand hand, across float32, page page, ink color.NRGBA) {
	down := letterReach * page.giant * (1 - cell.placed)

	for _, letter := range cell.letters {
		hand.paint(gtx, letter, f32.Pt(across+letter.left, down+baseline*hand.size), kit.Fade(ink, cell.placed*(1-cell.hidden)))
	}

	side := dotSide * hand.size * cell.hidden
	shape := block.Shape{X: across + (cell.width-side)/2, Y: -side / 2, Width: side, Height: side, Radius: side / 2}
	paintShape(gtx, shape, kit.Fade(ink, cell.hidden))
}
