package desktop

import (
	"image"
	"testing"
)

func TestArrangeMatchesTheSplits(t *testing.T) {
	left, top, bottom := &Pane{}, &Pane{}, &Pane{}
	root := &node{vertical: true, ratio: 0.25, first: &node{pane: left}, second: &node{ratio: 0.5, first: &node{pane: top}, second: &node{pane: bottom}}}
	rects := map[*Pane]image.Rectangle{}
	root.arrange(rects, image.Rect(0, 0, 400, 200))

	want := map[*Pane]image.Rectangle{left: image.Rect(0, 0, 100, 200), top: image.Rect(100, 0, 400, 100), bottom: image.Rect(100, 100, 400, 200)}

	for pane, area := range want {
		if rects[pane] != area {
			t.Errorf("got %v, want %v", rects[pane], area)
		}
	}
}
