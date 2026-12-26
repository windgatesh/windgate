package deskview

import (
	"image"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
)

func TestScreenKeepsItsProportions(t *testing.T) {
	tests := []struct {
		screen, size, offset image.Point
		scale                float32
	}{
		{image.Pt(1280, 801), image.Pt(1281, 801), image.Pt(0, 0), 1},
		{image.Pt(1000, 500), image.Pt(500, 500), image.Pt(0, 125), 0.5},
		{image.Pt(500, 500), image.Pt(2000, 1000), image.Pt(500, 0), 2},
	}

	for _, test := range tests {
		got := placeScreen(test.screen, test.size)

		if got.scale != test.scale || got.offset != test.offset {
			t.Errorf("got %+v for %v in %v, want %v at %v", got, test.screen, test.size, test.scale, test.offset)
		}
	}
}

func TestPointerMapsToTheRemoteScreen(t *testing.T) {
	place := placeScreen(image.Pt(1000, 500), image.Pt(500, 500))

	for given, want := range map[f32.Point]image.Point{
		{X: 250, Y: 250}:  {X: 500, Y: 250},
		{X: 0, Y: 0}:      {X: 0, Y: 0},
		{X: 900, Y: 9000}: {X: 999, Y: 499},
	} {
		if got := place.toScreen(given); got != want {
			t.Errorf("got %v for %v, want %v", got, given, want)
		}
	}
}

func TestTextKeysAreLeftToTheTextEvents(t *testing.T) {
	tests := []struct {
		name key.Name
		mods key.Modifiers
		code byte
		ok   bool
	}{
		{"A", 0, 0, false},
		{"2", key.ModCtrl | key.ModAlt, 0, false},
		{"C", key.ModCtrl, 0x2e, true},
		{"/", key.ModAlt, 0x35, true},
		{"R", key.ModSuper, 0x13, true},
		{key.NameF5, 0, 0x3f, true},
		{key.NameDeleteForward, key.ModCtrl | key.ModAlt, 0x53, true},
	}

	for _, test := range tests {
		code, ok := new(View).scancode(test.name, test.mods)

		if ok != test.ok || code.Code != test.code {
			t.Errorf("got %#x %v for %v+%v, want %#x %v", code.Code, ok, test.mods, test.name, test.code, test.ok)
		}
	}
}
