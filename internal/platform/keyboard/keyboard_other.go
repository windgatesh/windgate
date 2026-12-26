//go:build !windows

package keyboard

type Layout struct {
	ID uint32
}

func Current() Layout {
	return Layout{}
}

func (Layout) Scancode(string) (byte, bool) {
	return 0, false
}
