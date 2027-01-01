package main

import (
	"net/url"

	"github.com/windgatesh/windgate/internal/mobile"
)

func subcommand(args []string) (int, bool) {
	return 0, false
}

func receive(link *url.URL) {
	mobile.Receive(link)
}

func prepare() bool {
	return true
}

func handoff(args []string) bool {
	return false
}

func run(args []string) error {
	return mobile.Run()
}
