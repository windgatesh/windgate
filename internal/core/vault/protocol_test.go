package vault

import "testing"

func TestRemoteDesktopHostsStayOutOfSSHFeatures(t *testing.T) {
	desktop := Host{ID: "a", Address: "pc", Protocol: ProtocolRDP, SFTP: SFTPAlways}
	server := Host{ID: "b", Address: "web"}

	if got := SSHHosts([]Host{desktop, server}); len(got) != 1 || got[0].ID != "b" {
		t.Fatalf("got %+v, want only the SSH host", got)
	}

	if (MCPPolicy{Enabled: true, AllHosts: true}).Allows(desktop) {
		t.Fatal("want a Remote Desktop host kept from MCP")
	}

	if desktop.OpensSFTP(true) || desktop.EffectivePort() != 3389 || server.EffectivePort() != 22 {
		t.Fatalf("got SFTP %v and ports %d, %d", desktop.OpensSFTP(true), desktop.EffectivePort(), server.EffectivePort())
	}
}
