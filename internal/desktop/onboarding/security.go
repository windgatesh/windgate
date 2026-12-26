package onboarding

import (
	"fmt"
	"image"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/windgatesh/windgate/internal/common/icons"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/core/vault"
)

const (
	hiddenLetter = '•'
	openOwner    = 0
	openPassword = 1

	unlockTaken = unit.Dp(240)
	unlockCard  = unit.Dp(84)
	unlockTall  = unit.Dp(150)
	unlockIdle  = 0.45

	meterKey uint8 = 150
)

func (intro *Intro) readPasswords(gtx Context) (submitted bool) {
	if intro.peek.Clicked(gtx) {
		mask := hiddenLetter

		if intro.password.Mask != 0 {
			mask = 0
		}

		intro.password.Mask, intro.confirm.Mask = mask, mask
	}

	if entered(gtx, &intro.password) {
		gtx.Execute(key.FocusCmd{Tag: &intro.confirm})
	}

	return entered(gtx, &intro.confirm) && intro.step == stepSecurity
}

func entered(gtx Context, editor *widget.Editor) (submitted bool) {
	for {
		event, ok := editor.Update(gtx)

		if !ok {
			return submitted
		}

		if _, isSubmit := event.(widget.SubmitEvent); isSubmit {
			submitted = true
		}
	}
}

func (intro *Intro) note(text string) layout.Widget {
	return func(gtx Context) Dimensions {
		th := intro.app.Kit().Th
		return intro.app.Kit().Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted, MaxLines: 3}, text)
	}
}

func (intro *Intro) security(gtx Context) Dimensions {
	if intro.app.Vault().HasPassword() {
		return intro.group(gtx, intro.note("Your vault already has a master password. You can change it in Settings → Security."))
	}

	if !intro.app.Vault().OSUnlock() {
		return intro.group(gtx,
			intro.passwords(fmt.Sprintf("At least %d characters", minPassword)),
			intro.note("There's no system keyring on this "+vault.Device+", so Windgate asks for this password every time it opens. If you forget it, the vault can't be opened again."),
		)
	}

	return intro.group(gtx,
		intro.passwords(fmt.Sprintf("Optional, at least %d characters", minPassword)),
		intro.labelled("Open with", intro.unlockCards),
		intro.note("A forgotten password can't be recovered."),
	)
}

func (intro *Intro) passwords(hint string) layout.Widget {
	return func(gtx Context) Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx Context) Dimensions { return intro.passwordPanel(gtx, hint) }),
			layout.Rigid(intro.passwordTrouble),
		)
	}
}

func (intro *Intro) passwordPanel(gtx Context, hint string) Dimensions {
	ui := intro.app.Kit()
	th := ui.Th
	row, line := gtx.Dp(entryRow), max(gtx.Dp(1), 1)
	size := image.Pt(gtx.Constraints.Max.X, 2*row+line)

	return intro.panel(gtx, size, intro.lit(gtx, &intro.password, &intro.confirm), func(gtx Context) {
		intro.entry(gtx, &intro.password, icons.Lock, hint, func(gtx Context) Dimensions {
			symbol := icons.Visibility

			if intro.password.Mask == 0 {
				symbol = icons.VisibilityOff
			}

			return ui.IconButton(gtx, &intro.peek, symbol, false)
		})
		lowered(gtx, row+line, func(gtx Context) {
			intro.entry(gtx, &intro.confirm, icons.LucideKey, "Repeat it", func(gtx Context) Dimensions {
				secured := ui.Animated(gtx, kit.Key(&intro.confirm, meterKey), kit.B2F(intro.secured()), kit.Slow)
				return kit.Tick(gtx, 20, th.Text, secured)
			})
		})
		intro.meter(gtx, image.Rect(0, row, size.X, row+line))
	})
}

func (intro *Intro) meter(gtx Context, area image.Rectangle) {
	ui := intro.app.Kit()
	th := ui.Th
	length := min(float32(intro.password.Len())/minPassword, 1)
	filled := ui.Animated(gtx, kit.Key(&intro.password, meterKey), length, kit.Slow)
	failed := ui.Animated(gtx, kit.Key(&intro.password, meterKey+1), kit.B2F(intro.passErr != ""), kit.Normal)
	kit.Rect(gtx, area, kit.Lerp(th.FieldLine, th.Danger, failed))
	area.Max.X = area.Min.X + int(float32(area.Dx())*filled)
	paint.FillShape(gtx.Ops, kit.Fade(kit.Lerp(th.TextMuted, th.Text, filled), 1-failed), clip.Rect(area).Op())
}

func (intro *Intro) passwordTrouble(gtx Context) Dimensions {
	ui := intro.app.Kit()

	if intro.passErr != "" {
		intro.lastErr = intro.passErr
	}

	return ui.Reveal(gtx, &intro.passErr, intro.passErr != "", func(gtx Context) Dimensions {
		return layout.Inset{Top: 10}.Layout(gtx, func(gtx Context) Dimensions {
			return ui.Label(gtx, kit.TextStyle{Size: ui.Th.TextSizeSmall, Color: ui.Th.Danger, MaxLines: 3}, intro.lastErr)
		})
	})
}

func (intro *Intro) unlockCards(gtx Context) Dimensions {
	ui := intro.app.Kit()
	typed := intro.password.Len() > 0
	awake := ui.Animated(gtx, kit.Key(&intro.openWith, meterKey), kit.B2F(typed), kit.Slow)

	if !typed {
		intro.openWith.Value = openOwner
		gtx = gtx.Disabled()
	}

	height := intro.stretched(gtx, unlockTaken, 1, unlockCard, unlockTall)

	return slide(gtx, unlockIdle+(1-unlockIdle)*awake, 0, func(gtx Context) Dimensions {
		return intro.cards(gtx, &intro.openWith, 2, height, func(gtx Context, index int, lit float32) {
			tint := kit.Lerp(ui.Th.TextMuted, ui.Th.Text, lit)

			if index == openPassword {
				intro.stacked(gtx, icons.Lock, "Only the password", tint)
				return
			}

			intro.stacked(gtx, icons.LucideFingerprint, "My "+vault.OSOwner+" too", tint)
		})
	})
}
