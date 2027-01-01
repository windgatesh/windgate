package plugin

import (
	"bytes"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"slices"
	"strings"
)

const (
	maxBanner       = 2 << 20
	maxBannerPixels = 3840 * 2160
)

var (
	bannerFiles = []string{"banner.png", "banner.jpg", "banner.jpeg"}

	ErrBanner = errors.New("plugin: the banner must be a PNG or JPEG image of up to 2 MB and 3840 x 2160")
)

func (pack Package) Banner() (image.Image, error) {
	names := pack.Names()
	index := slices.IndexFunc(names, func(name string) bool { return slices.Contains(bannerFiles, strings.ToLower(name)) })

	if index < 0 {
		return nil, nil
	}

	data := pack.Files[names[index]]
	config, _, err := image.DecodeConfig(bytes.NewReader(data))

	if err != nil || len(data) > maxBanner || config.Width <= 0 || config.Height <= 0 || config.Width > maxBannerPixels/config.Height {
		return nil, ErrBanner
	}

	picture, _, err := image.Decode(bytes.NewReader(data))

	if err != nil {
		return nil, ErrBanner
	}

	return picture, nil
}
