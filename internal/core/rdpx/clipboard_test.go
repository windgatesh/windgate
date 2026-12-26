package rdpx

import "testing"

func TestPasteOnlyOffersWhatTheServerLacks(t *testing.T) {
	var clip shared

	if !clip.offer("local") || clip.offer("local") {
		t.Fatal("want a local copy offered once")
	}

	clip.received("remote", false)

	if clip.offer("local") || clip.offer("remote") {
		t.Fatal("want the server's own copy kept when it couldn't reach the local clipboard")
	}

	clip.received("remote", true)

	if clip.offer("remote") {
		t.Fatal("want a server copy not sent back to it")
	}

	if !clip.offer("local") {
		t.Fatal("want text copied again after the server's offered")
	}
}

func TestWindowsLinesDoNotDouble(t *testing.T) {
	if got := windowsLines("a\nb\r\nc"); got != "a\r\nb\r\nc" {
		t.Fatalf("got %q", got)
	}
}
