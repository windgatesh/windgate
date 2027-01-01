package session

import (
	"testing"
)

func TestServersKeepTheirNameInTheTitle(t *testing.T) {
	cases := map[string]struct {
		kind Kind
		want string
	}{
		"server":         {SSH, "Production"},
		"local terminal": {Local, "root@web-01: ~"},
	}

	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			session := New(Options{Kind: test.kind, Title: "Production"})
			defer session.Close()
			session.term.Write([]byte("\x1b]0;root@web-01: ~\a"))

			if got := session.Title(); got != test.want {
				t.Fatalf("got %q, want %q", got, test.want)
			}
		})
	}
}
