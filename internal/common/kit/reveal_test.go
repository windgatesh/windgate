package kit

import (
	"slices"
	"testing"
	"time"

	"gioui.org/op"
)

func TestRowsKeepARemovedRowUntilItCloses(t *testing.T) {
	var rows Rows
	now := time.Now()
	sync := func(elapsed time.Duration, keys ...string) []string {
		now = now.Add(elapsed)
		rows.sync(Context{Ops: new(op.Ops), Now: now}, keys)
		var shown []string

		for _, row := range rows.rows {
			row.height = 30
			name := row.key

			if row.gone {
				name += " gone"
			}

			shown = append(shown, name)
		}

		return shown
	}

	sync(0, "a", "b", "c")

	if got := sync(0, "a", "c", "d"); !slices.Equal(got, []string{"a", "b gone", "c", "d"}) {
		t.Fatalf("got %v, want the removed row still in its place", got)
	}

	if got := sync(0, "c", "a", "b", "d"); !slices.Equal(got, []string{"c", "a", "b", "d"}) {
		t.Fatalf("got %v, want the row back and the new order", got)
	}

	sync(0, "a")

	for range 40 {
		sync(16*time.Millisecond, "a")
	}

	if got := sync(0, "a"); !slices.Equal(got, []string{"a"}) {
		t.Fatalf("got %v, want the closed rows dropped", got)
	}
}
