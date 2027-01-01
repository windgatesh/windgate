package sshx

import (
	"testing"

	"github.com/windgatesh/windgate/internal/core/vault"
)

func TestLoginWithoutUsername(t *testing.T) {
	t.Setenv("USERNAME", "")
	t.Setenv("USER", "")

	if got := Login(vault.Host{Address: "10.0.0.1"}); got != "10.0.0.1" {
		t.Fatalf("got %q, want the address alone", got)
	}

	if got := Login(vault.Host{Address: "10.0.0.1", Username: "root"}); got != "root@10.0.0.1" {
		t.Fatalf("got %q, want root@10.0.0.1", got)
	}
}
