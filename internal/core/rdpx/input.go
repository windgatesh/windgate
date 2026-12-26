package rdpx

import (
	"unicode/utf16"

	"github.com/casvisor/gordp"
)

type Button = gordp.MouseButton

const (
	ButtonLeft   = gordp.ButtonLeft
	ButtonRight  = gordp.ButtonRight
	ButtonMiddle = gordp.ButtonMiddle
)

const maxWheel = 255

type Scancode struct {
	Code     byte
	Extended bool
}

func (conn *Conn) sendInput() {
	for {
		select {
		case <-conn.done:
			return
		case send := <-conn.input:
			if send() != nil {
				conn.Close()
				return
			}
		}
	}
}

func (conn *Conn) queue(send func() error) {
	select {
	case conn.input <- send:
	default:
	}
}

func (conn *Conn) Move(x, y int) {
	conn.queue(func() error { return conn.client.MouseMove(uint16(x), uint16(y)) })
}

func (conn *Conn) Press(button Button, down bool, x, y int) {
	conn.queue(func() error { return conn.client.MouseButton(button, down, uint16(x), uint16(y)) })
}

func (conn *Conn) Wheel(x, y, amount int) {
	amount = min(max(amount, -maxWheel), maxWheel)
	conn.queue(func() error { return conn.client.MouseWheel(uint16(x), uint16(y), int16(amount)) })
}

func (conn *Conn) Key(key Scancode, down bool) {
	conn.queue(func() error { return conn.client.KeyScancode(key.Code, down, key.Extended) })
}

func (conn *Conn) Type(text string) {
	conn.queue(func() error {
		for _, unit := range utf16.Encode([]rune(text)) {
			if err := conn.client.KeyUnicode(rune(unit)); err != nil {
				return err
			}
		}

		return nil
	})
}

func (conn *Conn) Chord(keys ...Scancode) {
	for _, key := range keys {
		conn.Key(key, true)
	}

	for index := len(keys) - 1; index >= 0; index-- {
		conn.Key(keys[index], false)
	}
}
