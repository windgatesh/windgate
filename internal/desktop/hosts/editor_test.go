package hosts

import (
	"testing"

	"github.com/windgatesh/windgate/internal/core/vault"
	"github.com/windgatesh/windgate/internal/desktop/base"
)

type vaultOnly struct {
	base.Host
	store *vault.Vault
}

func (host vaultOnly) Vault() *vault.Vault { return host.store }

func TestSwitchingToRDPDropsTheSSHOptions(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AppData", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)
	store, err := vault.Open()

	if err != nil {
		t.Fatal(err)
	}

	editor := NewEditor(vaultOnly{store: store}, vault.Host{ID: "a", Address: "pc", Port: 22, Username: "ana", Auth: vault.AuthAgent, StartupCommand: "htop", ForwardAgent: true})
	editor.protocol.Value = 1
	editor.switchProtocol()
	editor.domain.SetText(" CORP ")
	editor.clipboard.Value = false
	host, ok := editor.collect()

	if !ok || !host.RDP() || host.ID != "a" || host.Port != 3389 || host.Domain != "CORP" || !host.KeepClipboard {
		t.Fatalf("got %+v %v, want an RDP host", host, ok)
	}

	if host.StartupCommand != "" || host.ForwardAgent || host.Auth != vault.AuthPassword {
		t.Fatalf("got %+v, want no SSH options left", host)
	}

	editor.protocol.Value = 0
	editor.switchProtocol()

	if host, _ = editor.collect(); host.RDP() || host.Port != 22 || host.Domain != "" || host.KeepClipboard {
		t.Fatalf("got %+v, want the SSH host back", host)
	}
}
