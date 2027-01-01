//go:build !android

package mobile

import (
	"gioui.org/io/event"

	"github.com/windgatesh/windgate/internal/core/accountsync"
	"github.com/windgatesh/windgate/internal/core/signin"
	"github.com/windgatesh/windgate/internal/platform/open"
)

func browser() signin.Browser {
	return signin.Browser{Open: func(link string) { open.URL(link) }, Listen: signin.Loopback}
}

func deviceName() string {
	return accountsync.DeviceName()
}

func (app *App) platformEvent(received event.Event) {}

func (app *App) keepSessions(count int) {}
