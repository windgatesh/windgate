package desktop

import (
	"image"
	"sync/atomic"
	"time"

	"gioui.org/widget"

	"github.com/windgatesh/windgate/internal/common/deskview"
	"github.com/windgatesh/windgate/internal/common/icons"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/core/config"
	"github.com/windgatesh/windgate/internal/core/session"
	"github.com/windgatesh/windgate/internal/core/vault"
	"github.com/windgatesh/windgate/internal/platform/keyboard"
)

const (
	desktopDropTitle = "Files can't be dropped here"
	desktopDropHint  = "Remote Desktop only shares text through the clipboard."
	remoteKeysWidth  = 230
)

func (app *App) newHostPane(host vault.Host) *Pane {
	return app.newHostPaneIn(host, "")
}

func (app *App) newHostPaneIn(host vault.Host, dir string) *Pane {
	if host.RDP() {
		return app.newDesktopPane(host)
	}

	return app.newSSHPaneIn(host, dir)
}

func (app *App) newDesktopPane(host vault.Host) *Pane {
	go app.vault.TouchHost(host.ID)
	asker := new(int)
	shownAt := new(atomic.Uint64)

	layout := keyboard.Current()
	sess := session.New(session.Options{
		Kind:           session.RDP,
		Target:         app.target(host, 0),
		Vault:          app.vault,
		Hooks:          app.hooksFor(asker),
		KeepAlive:      time.Duration(app.keepAlive.Load()) * time.Second,
		Title:          host.Title(),
		OnChange:       app.Invalidate,
		OnOutput:       app.redrawOnOutput(shownAt),
		OnDesktopCopy:  app.desktopCopy(host),
		KeyboardLayout: layout.ID,
	})

	pane := &Pane{sess: sess, icon: icons.LucideMonitor, color: app.th().TextMuted, asker: asker, shownAt: shownAt, origin: hostOrigin(host)}
	pane.desk = deskview.New(sess)
	pane.desk.ShareClipboard = !host.KeepClipboard
	pane.desk.Scancode = layout.Scancode
	pane.desk.OnFocus = func() { app.focusPane(pane) }
	pane.view = pane.desk
	return pane
}

func (app *App) desktopCopy(host vault.Host) func(string) bool {
	return func(text string) bool {
		if host.KeepClipboard || len(text) > maxServerCopy || app.clipMode.Load() == config.ClipboardBlock {
			return false
		}

		select {
		case app.clips <- serverClip{from: host.Title(), text: text, desktop: true}:
			app.Invalidate()
			return true
		default:
			return false
		}
	}
}

const (
	remoteCtrlAltDel = iota
	remoteStart
	remoteTasks
)

type remoteKeys struct {
	button widget.Clickable
	menu   kit.Menu
	pane   *Pane
}

func (remote *remoteKeys) layout(app *App, gtx Context, pane *Pane) Dimensions {
	if index, ok := remote.menu.Chosen(); ok && remote.pane != nil && remote.pane.desk != nil {
		remote.send(index)
	}

	if remote.button.Clicked(gtx) {
		remote.pane = pane
		remote.menu.Width = remoteKeysWidth
		remote.menu.Open([]kit.MenuItem{
			remoteCtrlAltDel: {Label: "Ctrl+Alt+Del", Icon: icons.Lock, Shortcut: "Ctrl+Alt+End"},
			remoteStart:      {Label: "Start menu", Icon: icons.LucideMonitor},
			remoteTasks:      {Label: "Task Manager", Icon: icons.Gauge},
		}, image.Pt(0, gtx.Dp(titleButton)+gtx.Dp(4)))
	}

	dims := app.kit.IconButtonSized(gtx, &remote.button, icons.Keyboard, remote.menu.IsOpen(), titleButton, titleIcon, app.th().TextMuted)

	if !remote.menu.IsOpen() {
		app.chrome.buttonTip(app, gtx, &remote.button, dims.Size, "Send keys", "", kit.TipBelowEnd)
	}

	app.kit.Menu(gtx, &remote.menu)
	return dims
}

func (remote *remoteKeys) send(index int) {
	switch index {
	case remoteCtrlAltDel:
		remote.pane.desk.CtrlAltDel()
	case remoteStart:
		remote.pane.desk.StartMenu()
	case remoteTasks:
		remote.pane.desk.TaskManager()
	}

	remote.pane.view.Focus()
}
