package session

import (
	"errors"
	"testing"

	"github.com/windgatesh/windgate/internal/core/rdpx"
	"github.com/windgatesh/windgate/internal/core/sshx"
	"github.com/windgatesh/windgate/internal/core/vault"
)

func TestChangedCertificateAsksAgain(t *testing.T) {
	t.Setenv("AppData", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	store, err := vault.Open()

	if err != nil {
		t.Fatal(err)
	}

	var asked []sshx.HostKeyInfo
	answer := true
	confirm := func(info sshx.HostKeyInfo) bool {
		asked = append(asked, info)
		return answer
	}

	for range 2 {
		if err := trustDesktop(store, "server:3389", "aa11", confirm); err != nil {
			t.Fatal(err)
		}
	}

	if len(asked) != 1 || asked[0].Changed {
		t.Fatalf("got %+v, want one first-time question", asked)
	}

	answer = false

	if err := trustDesktop(store, "server:3389", "bb22", confirm); !errors.Is(err, rdpx.ErrCertRejected) {
		t.Fatalf("got %v, want the certificate rejected", err)
	}

	if len(asked) != 2 || !asked[1].Changed || asked[1].OldFingerprint != "SHA256 AA:11" {
		t.Fatalf("got %+v, want the change shown", asked)
	}

	if known, _ := store.KnownHost(desktopHostPrefix + "server:3389"); known.Key != "aa11" {
		t.Fatalf("got %q saved, want the trusted one kept", known.Key)
	}

	if err := trustDesktop(store, "other:3389", "cc33", nil); !errors.Is(err, rdpx.ErrCertRejected) {
		t.Fatalf("got %v with nobody to ask, want a rejection", err)
	}
}

func TestSplitDomain(t *testing.T) {
	tests := []struct {
		host           vault.Host
		domain, wanted string
	}{
		{vault.Host{Username: `CORP\ana`}, "CORP", "ana"},
		{vault.Host{Username: "ana", Domain: "CORP"}, "CORP", "ana"},
		{vault.Host{Username: "ana@corp.example"}, "", "ana@corp.example"},
	}

	for _, test := range tests {
		if domain, user := SplitDomain(test.host); domain != test.domain || user != test.wanted {
			t.Errorf("got %q %q for %+v", domain, user, test.host)
		}
	}
}
