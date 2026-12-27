package desktop

import (
	"errors"
	"image"
	"image/color"
	"math"
	"time"

	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/windgatesh/windgate/internal/common/block"
	"github.com/windgatesh/windgate/internal/common/icons"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/common/mark"
	"github.com/windgatesh/windgate/internal/common/theme"
	"github.com/windgatesh/windgate/internal/core/vault"
	"github.com/windgatesh/windgate/internal/desktop/base"
	"github.com/windgatesh/windgate/internal/platform/hello"
)

const (
	lockWidth     = 360
	lockRise      = unit.Dp(12)
	assembleTime  = 850 * time.Millisecond
	lockRiseTime  = 420 * time.Millisecond
	lockStagger   = 45 * time.Millisecond
	lockWaitTime  = 130 * time.Millisecond
	lockSpinner   = unit.Dp(16)
	shakeTime     = 420 * time.Millisecond
	shakeReach    = unit.Dp(9)
	shakeTurns    = 3
	idleLockGrace = time.Second
)

type lockScreen struct {
	password widget.Editor
	unlock   widget.Clickable
	hello    widget.Clickable
	focused  bool
	busy     bool
	viaHello bool
	err      string
	problem  string
	result   chan error
	shownAt  time.Time
	deniedAt time.Time
	awaiting bool
	landed   bool
}

func (app *App) LockVault() {
	if !app.CanLock() {
		msg := "Set one in Settings → Security to lock Windgate."

		if app.HelloAvailable() {
			msg = "Set one in Settings → Security, or set up " + hello.Name + ", to lock Windgate."
		}

		app.toasts.Info("No master password", msg)
		return
	}

	if err := app.vault.Lock(); err != nil {
		app.toasts.Error("Couldn't lock Windgate", err.Error())
		return
	}

	app.passes.clear()
	app.palette.Close()
	app.modal = nil
	app.docked = [2]base.Modal{}
	app.lock = lockScreen{}
	app.Invalidate()
}

func (app *App) lockInstantly() {
	app.LockVault()
	app.dissolve.instant = app.vault.Locked()
}

func (app *App) unlocked() {
	app.lock = lockScreen{}

	if app.modal == nil {
		app.ws.focusActive()
	}
}

func (app *App) idleLock(gtx Context) {
	if app.settings.LockAfter <= 0 || !app.CanLock() {
		return
	}

	last := app.started

	if moment := app.kit.LastActive(); moment.After(last) {
		last = moment
	}

	for _, tab := range app.ws.tabs {
		for _, pane := range tab.root.panes(nil) {
			if in := pane.view.LastInput(); in.After(last) {
				last = in
			}
		}
	}

	deadline := last.Add(time.Duration(app.settings.LockAfter) * time.Minute)

	if gtx.Now.After(deadline.Add(idleLockGrace)) {
		app.lockInstantly()
		return
	}

	if gtx.Now.After(deadline) {
		app.LockVault()
		return
	}

	gtx.Execute(op.InvalidateCmd{At: deadline})
}

func (app *App) lockLayout(gtx Context) {
	lockScreen := &app.lock
	ui := app.kit
	th := app.th()
	lockScreen.password.SingleLine = true
	lockScreen.password.Submit = true
	lockScreen.password.Mask = '•'

	select {
	case err := <-lockScreen.result:
		lockScreen.busy, lockScreen.viaHello = false, false

		switch {
		case err == nil:
			lockScreen.password.SetText("")
			lockScreen.err = ""
		case errors.Is(err, vault.ErrWrongPassword):
			lockScreen.err = "That isn't the master password."
			lockScreen.deniedAt = gtx.Now
			lockScreen.password.SetCaret(0, lockScreen.password.Len())
		case errors.Is(err, hello.ErrCanceled):
			lockScreen.err = ""
		default:
			lockScreen.err = err.Error()
		}
	default:
	}

	submit := lockScreen.unlock.Clicked(gtx)

	for {
		ev, ok := lockScreen.password.Update(gtx)

		if !ok {
			break
		}

		switch ev.(type) {
		case widget.SubmitEvent:
			submit = true
		case widget.ChangeEvent:
			lockScreen.err = ""
		}
	}

	if submit && !lockScreen.busy && lockScreen.password.Text() != "" {
		lockScreen.busy, lockScreen.err = true, ""
		lockScreen.result = make(chan error, 1)
		pass, result := lockScreen.password.Text(), lockScreen.result

		go func() {
			result <- app.vault.Unlock(pass)
			app.Invalidate()
		}()
	}

	hasPassword, canHello := app.vault.HasPassword(), app.canHello()

	if canHello && lockScreen.hello.Clicked(gtx) {
		app.unlockWithHello()
	}

	if !lockScreen.focused {
		gtx.Execute(key.FocusCmd{Tag: &lockScreen.password})
		lockScreen.focused = true
	}

	size := gtx.Constraints.Max
	opaque := th.Window
	opaque.A = 0xff
	kit.Rect(gtx, image.Rectangle{Max: size}, opaque)

	app.TitleBar(gtx)
	width := min(size.X-gtx.Dp(32), gtx.Dp(lockWidth))
	content := gtx
	content.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, size.Y)}

	if lockScreen.shownAt.IsZero() {
		lockScreen.shownAt = gtx.Now
	}

	lockScreen.await(!app.entrance.done && !kit.Still())
	macro := op.Record(gtx.Ops)
	dims := layout.UniformInset(lockPadding).Layout(content, func(gtx Context) Dimensions {
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx, lockContent(ui, lockScreen, hasPassword, canHello)...)
	})
	call := macro.Stop()
	corner := size.Sub(dims.Size).Div(2)
	logo := mark.Size(gtx, th.Name, lockLogo)
	area, radius := mark.Block(logo)
	app.lockLogo = block.Of(area, radius).Move(image.Pt((size.X-logo.X)/2, corner.Y+gtx.Dp(lockPadding)))
	defer op.Offset(corner).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
}

const (
	lockPadding = unit.Dp(32)
	lockLogo    = unit.Dp(32)
)

func lockContent(ui *kit.Kit, lockScreen *lockScreen, hasPassword, canHello bool) []layout.FlexChild {
	th := ui.Th
	hint := "Enter your master password to continue."

	if canHello {
		hint = "Confirm it's you to continue."
	}

	step := 0
	rise := func(content layout.Widget) layout.FlexChild {
		step++
		return layout.Rigid(lockScreen.rise(step, content))
	}
	wide := func(content layout.Widget) layout.FlexChild {
		return rise(func(gtx Context) Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return content(gtx)
		})
	}

	children := []layout.FlexChild{
		layout.Rigid(func(gtx Context) Dimensions { return lockScreen.logo(gtx, th.Name) }),
		layout.Rigid(kit.Gap(20)),
		rise(func(gtx Context) Dimensions {
			return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeLarge + 1, Weight: font.SemiBold, Align: text.Middle}, "Windgate is locked")
		}),
		layout.Rigid(kit.Gap(6)),
		rise(func(gtx Context) Dimensions {
			return ui.Label(gtx, kit.TextStyle{Color: th.TextMuted, Align: text.Middle, MaxLines: 2}, hint)
		}),
		layout.Rigid(kit.Gap(24)),
	}

	if canHello {
		label := "Unlock with " + hello.Name

		if lockScreen.viaHello {
			label = "Waiting for " + hello.Name + "…"
		}

		children = append(children, wide(func(gtx Context) Dimensions {
			return ui.Button(gtx, &lockScreen.hello, kit.Primary, icons.LucideFingerprint, label)
		}))
	}

	if canHello && hasPassword {
		children = append(children, layout.Rigid(kit.Gap(16)), wide(func(gtx Context) Dimensions { return lockDivider(gtx, ui) }), layout.Rigid(kit.Gap(16)))
	}

	if hasPassword {
		children = append(children, wide(func(gtx Context) Dimensions {
			fieldOpts := kit.FieldOpts{Icon: icons.Lock, Hint: "Master password", Invalid: lockScreen.err != ""}

			switch {
			case lockScreen.busy && !lockScreen.viaHello:
				fieldOpts.Trailing = func(gtx Context) Dimensions { return lockWait(gtx, th.TextMuted) }
			case canHello:
				fieldOpts.Trailing = func(gtx Context) Dimensions {
					return ui.IconButtonSized(gtx, &lockScreen.unlock, icons.ArrowRight, false, 22, 16, th.TextMuted)
				}
			}

			defer op.Offset(image.Pt(lockScreen.shake(gtx), 0)).Push(gtx.Ops).Pop()
			return ui.Field(gtx, &lockScreen.password, fieldOpts)
		}))
	}

	if hasPassword && !canHello {
		label := "Unlock"

		if lockScreen.busy {
			label = "Unlocking…"
		}

		children = append(children, layout.Rigid(kit.Gap(12)), wide(func(gtx Context) Dimensions {
			return ui.Button(gtx, &lockScreen.unlock, kit.Primary, nil, label)
		}))
	}

	return append(children, layout.Rigid(func(gtx Context) Dimensions {
		if lockScreen.err != "" {
			lockScreen.problem = lockScreen.err
		}

		return ui.Reveal(gtx, lockScreen, lockScreen.err != "", func(gtx Context) Dimensions {
			return layout.Inset{Top: 12}.Layout(gtx, func(gtx Context) Dimensions {
				return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.Danger, Align: text.Middle, MaxLines: 2}, lockScreen.problem)
			})
		})
	}))
}

func (lockScreen *lockScreen) await(awaiting bool) {
	lockScreen.landed = lockScreen.landed || (lockScreen.awaiting && !awaiting)
	lockScreen.awaiting = awaiting
}

func (lockScreen *lockScreen) logo(gtx Context, themeName string) Dimensions {
	progress := portion(float32(gtx.Now.Sub(lockScreen.shownAt)-lockWaitTime), 0, float32(assembleTime))

	switch {
	case lockScreen.landed || kit.Still():
		progress = 1
	case lockScreen.awaiting:
		progress = min(progress, mark.Blockless)
	}

	if progress < 1 {
		gtx.Execute(op.InvalidateCmd{})
	}

	return mark.Assemble(gtx, themeName, lockLogo, theme.MarkColor(themeName), progress, 1)
}

func (lockScreen *lockScreen) rise(step int, content layout.Widget) layout.Widget {
	return func(gtx Context) Dimensions {
		elapsed := gtx.Now.Sub(lockScreen.shownAt) - lockWaitTime - time.Duration(step)*lockStagger
		shown := kit.EaseOut(portion(float32(elapsed), 0, float32(lockRiseTime)))

		if kit.Still() {
			shown = 1
		}

		if shown < 1 {
			gtx.Execute(op.InvalidateCmd{})
		}

		return kit.Rise(gtx, shown, image.Pt(0, gtx.Dp(lockRise)), content)
	}
}

func (lockScreen *lockScreen) shake(gtx Context) int {
	progress := portion(float32(gtx.Now.Sub(lockScreen.deniedAt)), 0, float32(shakeTime))

	if lockScreen.deniedAt.IsZero() || progress >= 1 || kit.Still() {
		return 0
	}

	gtx.Execute(op.InvalidateCmd{})
	swing := math.Sin(float64(progress) * shakeTurns * 2 * math.Pi)
	return int(float32(gtx.Dp(shakeReach)) * (1 - progress) * float32(swing))
}

func lockWait(gtx Context, tint color.NRGBA) Dimensions {
	side := gtx.Dp(lockSpinner)
	spinner(gtx, side, tint, gtx.Now)
	gtx.Execute(op.InvalidateCmd{})
	return layout.Inset{Right: 4}.Layout(gtx, func(gtx Context) Dimensions { return Dimensions{Size: image.Pt(side, side)} })
}

func lockDivider(gtx Context, ui *kit.Kit) Dimensions {
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, func(gtx Context) Dimensions { return ui.Divider(gtx, false) }),
		layout.Rigid(func(gtx Context) Dimensions {
			return layout.Inset{Left: 12, Right: 12}.Layout(gtx, func(gtx Context) Dimensions {
				return ui.Label(gtx, kit.TextStyle{Size: ui.Th.TextSizeSmall, Color: ui.Th.TextFaint}, "or")
			})
		}),
		layout.Flexed(1, func(gtx Context) Dimensions { return ui.Divider(gtx, false) }),
	)
}

func (app *App) TitleBar(gtx Context) Dimensions {
	app.chrome.handleHeader(app, gtx)

	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(headerHeight))
	gtx.Constraints = layout.Exact(size)
	moveArea(gtx, size)
	layout.Inset{Right: 8, Top: headerHeight - tabHeight}.Layout(gtx, func(gtx Context) Dimensions {
		return layout.E.Layout(gtx, func(gtx Context) Dimensions { return app.chrome.windowControls(app, gtx) })
	})

	return Dimensions{Size: size}
}
