package settings

import (
	"strings"

	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/core/plugin"
	"github.com/windgatesh/windgate/internal/desktop/base"
	"github.com/windgatesh/windgate/internal/desktop/dialogs"
)

const permissionBullet = "•  "

func (section *pluginsPage) offer(app base.Host, pack plugin.Package, market bool) {
	manifest := pack.Manifest

	install := func() {
		section.apply(app, manifest.ID, func() error { return app.Plugins().Install(pack, manifest.Access(), market) }, func() { announce(app, manifest) })
	}

	if len(manifest.Permissions) == 0 || allowed(app, manifest) {
		install()
		return
	}

	askAccess(app, manifest, "Install", install)
}

func allowed(app base.Host, manifest plugin.Manifest) bool {
	for _, item := range app.Plugins().Items() {
		if item.Manifest.ID == manifest.ID {
			return item.Enabled && item.Approved && item.Manifest.Access().Covers(manifest.Access())
		}
	}

	return false
}

func announce(app base.Host, manifest plugin.Manifest) {
	for _, item := range app.Plugins().Items() {
		if item.Manifest.ID != manifest.ID || len(item.Themes) == 0 {
			continue
		}

		name := item.Themes[0].ID
		app.Toasts().SuccessAction(manifest.Name+" installed", "Its themes are in Appearance.", "Use "+item.Themes[0].Name, func() { app.UseTheme(name) })
		return
	}

	app.Toasts().Success(manifest.Name+" installed", "Version "+manifest.Version+".")
}

func askAccess(app base.Host, manifest plugin.Manifest, action string, accept func()) {
	message := "By " + manifest.Author + ". It will be able to:\n" + permissionBullet + strings.Join(manifest.Access().Describe(), "\n"+permissionBullet)
	confirm := dialogs.NewConfirm(app.Kit(), "Allow "+manifest.Name+"?", message, action, accept)
	confirm.Kind = kit.Primary
	confirm.Lines = len(manifest.Permissions)*2 + 2
	app.Open(confirm)
}
