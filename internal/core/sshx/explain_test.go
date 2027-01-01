package sshx

import (
	"net"
	"testing"
)

func TestExplainRefusedInAnySystemLanguage(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")

	if err != nil {
		t.Fatal(err)
	}

	address := listener.Addr().String()
	listener.Close()
	_, err = net.Dial("tcp", address)

	if err == nil {
		t.Skip("something else took the port")
	}

	if title, _ := Explain(err, 22); title != "Connection refused" {
		t.Fatalf("got %q for %v, want Connection refused", title, err)
	}
}
