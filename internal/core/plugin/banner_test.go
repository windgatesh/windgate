package plugin

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"testing"
)

func TestBanner(t *testing.T) {
	encode := func(width, height int) []byte {
		var out bytes.Buffer

		if err := png.Encode(&out, image.NewGray(image.Rect(0, 0, width, height))); err != nil {
			t.Fatal(err)
		}

		return out.Bytes()
	}

	cases := map[string]struct {
		files map[string][]byte
		found bool
		want  error
	}{
		"none":      {files: map[string][]byte{"main.lua": nil}},
		"good":      {files: map[string][]byte{"Banner.png": encode(1600, 400)}, found: true},
		"not image": {files: map[string][]byte{"banner.jpg": []byte("hello")}, want: ErrBanner},
		"huge":      {files: map[string][]byte{"banner.png": encode(20000, 500)}, want: ErrBanner},
	}

	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			picture, err := Package{Files: test.files}.Banner()

			if !errors.Is(err, test.want) || (picture != nil) != test.found {
				t.Fatalf("got %v and %v, want %v", picture != nil, err, test.want)
			}
		})
	}
}
