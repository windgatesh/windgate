package sso

import "testing"

func TestDeviceIsOnlyToldToTheServer(t *testing.T) {
	device := Device{Name: "Ana's laptop", System: "Windows", Version: "1.2.0"}

	if got := device.describe("https://sync.acme.com", Provider{Issuer: "https://sync.acme.com"}); len(got) != 3 {
		t.Fatalf("got %d fields for the server, want 3", len(got))
	}

	if got := device.describe("https://sync.acme.com", Provider{Issuer: "https://accounts.google.com"}); len(got) != 0 {
		t.Fatalf("got %d fields for another issuer, want none", len(got))
	}
}
