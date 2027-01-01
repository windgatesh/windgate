package mobile

import (
	"net/url"

	gioapp "gioui.org/app"
	"gioui.org/io/event"

	"github.com/windgatesh/windgate/internal/core/signin"
	"github.com/windgatesh/windgate/internal/platform/android"
)

var redirects signin.Redirects

func browser() signin.Browser {
	return signin.Browser{Open: func(link string) { android.OpenLink(link) }, Listen: redirects.Listen}
}

func deviceName() string {
	return android.DeviceName()
}

func Receive(link *url.URL) {
	redirects.Deliver(link)
}

func (app *App) platformEvent(received event.Event) {
	if value, ok := received.(gioapp.AndroidViewEvent); ok {
		app.view = value.View
		android.RegisterBack(value.View)
	}
}

func (app *App) keepSessions(count int) {
	if count == 0 {
		android.ReleaseSessions()
		return
	}

	if !app.asked {
		app.asked = true
		android.AskNotifications(app.view)
	}

	android.KeepSessions("Windgate", sessionsText(count))
}
