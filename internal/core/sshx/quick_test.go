package sshx

import (
	"testing"

	"github.com/windgatesh/windgate/internal/core/vault"
)

func TestQuickConnectPicksTheProtocol(t *testing.T) {
	tests := []struct {
		text, address, user, protocol string
		port                          int
	}{
		{"root@web", "web", "root", vault.ProtocolSSH, 22},
		{"ssh root@web -p 2222", "web", "root", vault.ProtocolSSH, 2222},
		{"rdp://ana@office", "office", "ana", vault.ProtocolRDP, 3389},
		{"rdp://office:3390", "office", "", vault.ProtocolRDP, 3390},
	}

	for _, test := range tests {
		host, ok := ParseQuickConnect(test.text)

		if !ok || host.Address != test.address || host.Username != test.user || host.Protocol != test.protocol || host.Port != test.port {
			t.Errorf("got %+v %v for %q", host, ok, test.text)
		}
	}

	if _, ok := ParseQuickConnect("rdp://"); ok {
		t.Error("want an address required")
	}
}
