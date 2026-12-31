package desktop

import (
	"testing"

	"gioui.org/io/key"

	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/desktop/dialogs"
)

func TestQuitMessageSaysWhatCloses(t *testing.T) {
	cases := []struct {
		sessions []string
		tunnels  int
		want     string
	}{
		{[]string{"web"}, 0, "web will disconnect."},
		{[]string{"web", "db", "web"}, 1, "web and db will disconnect. 1\u00a0tunnel will stop."},
		{[]string{"a", "b", "c", "d", "e"}, 0, "a, b, c and 2 more will disconnect."},
		{nil, 2, "2\u00a0tunnels will stop."},
	}

	for _, test := range cases {
		if got := quitMessage(test.sessions, test.tunnels); got != test.want {
			t.Errorf("got %q, want %q", got, test.want)
		}
	}
}

func TestEnterAcceptsOnlyWhereAsked(t *testing.T) {
	for _, enter := range []bool{true, false} {
		screen := newScreen(t)
		accepted := false
		confirm := dialogs.NewConfirm(screen.app.kit, "Sure?", "", "Yes", func() { accepted = true })
		confirm.Kind, confirm.Enter = kit.Primary, enter
		screen.app.Open(confirm)
		screen.modalFrame()
		screen.router.Queue(key.Event{Name: key.NameReturn, State: key.Press})
		screen.modalFrame()

		if accepted != enter {
			t.Errorf("enter %v: got accepted %v", enter, accepted)
		}
	}
}
