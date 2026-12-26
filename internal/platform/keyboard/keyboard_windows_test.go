package keyboard

import "testing"

func TestLayoutIDPrefersTheKeyboardOverTheLanguage(t *testing.T) {
	for handle, want := range map[uintptr]uint32{0x040a0c0a: 0x040a, 0x04090409: 0x0409, 0xf0020409: 0x0409, 0x0000040c: 0x040c} {
		if got := layoutID(handle); got != want {
			t.Errorf("got %#x for %#x, want %#x", got, handle, want)
		}
	}
}
