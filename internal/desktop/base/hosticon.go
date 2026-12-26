package base

import (
	"image/color"

	"github.com/windgatesh/windgate/internal/common/icons"
	"github.com/windgatesh/windgate/internal/core/config"
	"github.com/windgatesh/windgate/internal/core/vault"
)

func HostIcon(settings config.Settings, host vault.Host) (*icons.Icon, color.NRGBA) {
	if host.RDP() {
		return icons.LucideMonitor, color.NRGBA{}
	}

	if settings.HostIcons == config.HostIconsTerminal {
		return icons.Terminal, color.NRGBA{}
	}

	brand, ok := icons.OS(host.OS)

	if !ok {
		return icons.Terminal, color.NRGBA{}
	}

	if settings.HostIconTint == config.HostIconTintMono {
		return brand.Icon, color.NRGBA{}
	}

	return brand.Icon, brand.Color
}
