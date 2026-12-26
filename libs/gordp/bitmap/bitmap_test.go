package bitmap

import (
	"encoding/binary"
	"testing"
)

func TestPaddingOutsideTheDestinationIsDropped(t *testing.T) {
	fields := []uint16{1, 1, 10, 20, 10, 21, 4, 2, 32, 0, 4 * 2 * 4}
	var data []byte
	for _, field := range fields {
		data = binary.LittleEndian.AppendUint16(data, field)
	}
	for pixel := range byte(8) {
		data = append(data, pixel, pixel, pixel, 0xff)
	}

	rects, err := ParseBitmapUpdate(data)
	if err != nil {
		t.Fatal(err)
	}
	got := rects[0]
	if got.Width != 1 || got.Height != 2 || len(got.RGBA) != 8 {
		t.Fatalf("got %dx%d with %d bytes, want 1x2 with 8", got.Width, got.Height, len(got.RGBA))
	}
	if got.RGBA[0] != 4 || got.RGBA[4] != 0 {
		t.Fatalf("got rows starting %d and %d, want 4 and 0", got.RGBA[0], got.RGBA[4])
	}
}
