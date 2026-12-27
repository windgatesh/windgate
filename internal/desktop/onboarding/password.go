package onboarding

import (
	"image/color"
	"strconv"
	"time"

	"gioui.org/f32"

	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/core/vault"
)

const (
	withoutPassword = 0
	withPassword    = 1

	askAgain = "Type it again"
	askWrong = "Not the same, try again"
)

var (
	askFirst  = "At least " + strconv.Itoa(vault.MinPassword) + " characters"
	lockNames = [...]string{withoutPassword: "No password", withPassword: "Master password"}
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
	password.line.editor.Mask = '•'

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
		password.say(askWrong, now)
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
	password, page := &intro.password, intro.page
	hand := intro.giant(wheelText)

	intro.roll(gtx, &password.wheel, withPassword+1, false, ink, live, func(index int) { intro.pickLock(time.Now(), index) }, func(gtx Context, spoke spoke) float32 {
		if spoke.index == withoutPassword && password.required {
			return 0
		}

		return hand.fitted(lockNames[spoke.index], page.room()).write(gtx, lockNames[spoke.index], f32.Point{}, spoke.ink)
	})

	live = live && password.wheel.at == withPassword
	spot := password.wheel.glide.Value(gtx.Now)
	shown := float32(clamp01(float64(2*spot - 1)))

	if shown <= 0 {
		if live {
			password.line.listen(gtx, intro.app.Kit())
		}

		return
	}

	center := page.center() + (withPassword+1-spot)*wheelRow*page.giant
	action := action{name: "Show", act: func(Context) { password.seen = !password.seen }}

	if password.seen {
		action.name = "Hide"
	}

	right := intro.drawField(gtx, field{
		line:   &password.line,
		hint:   password.ask,
		hintAt: password.askedAt,
		masked: true,
		seen:   password.seeing.Animate(gtx, kit.B2F(password.seen), kit.Normal),
		action: action,
	}, center, kit.Fade(ink, shown), live)

	if missing := password.missing(); missing > 0 {
		small := intro.actionHand()
		small.write(gtx, strconv.Itoa(missing)+" more", f32.Pt(right+actionPad*page.giant, center), kit.Fade(ink, shown*actionQuiet))
	}
}
