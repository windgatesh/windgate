package rdpx

import (
	"strings"
	"sync"
	"time"
)

type shared struct {
	mu     sync.Mutex
	local  string
	remote string
}

func (shared *shared) offer(text string) bool {
	shared.mu.Lock()
	defer shared.mu.Unlock()

	if text == "" || text == shared.local || text == shared.remote {
		return false
	}

	shared.local, shared.remote = text, ""
	return true
}

func (shared *shared) received(text string, taken bool) {
	shared.mu.Lock()
	defer shared.mu.Unlock()

	shared.remote = text

	if taken {
		shared.local = ""
	}
}

func (conn *Conn) remoteCopied(text string) {
	taken := conn.options.OnClipboard != nil && conn.options.OnClipboard(text)
	conn.shared.received(plainLines(text), taken)
}

func (conn *Conn) OfferClipboard(text string) {
	if !conn.shared.offer(plainLines(text)) {
		return
	}

	conn.schedule(func() { conn.client.SetClipboard(windowsLines(text)) })
}

func (conn *Conn) OfferThen(text string, then func()) {
	if !conn.shared.offer(plainLines(text)) {
		then()
		return
	}

	conn.schedule(func() {
		var once sync.Once
		paste := func() { once.Do(then) }

		if conn.client.SetClipboard(windowsLines(text)) != nil {
			paste()
			return
		}

		conn.offered = paste
		time.AfterFunc(pasteWait, paste)
	})
}

func (conn *Conn) clipboardOffered() {
	if conn.offered == nil {
		return
	}

	conn.offered()
	conn.offered = nil
}

func plainLines(text string) string {
	return strings.ReplaceAll(text, "\r\n", "\n")
}

func windowsLines(text string) string {
	return strings.ReplaceAll(plainLines(text), "\n", "\r\n")
}
