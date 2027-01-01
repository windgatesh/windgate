package kit

import (
	"testing"
	"time"

	"gioui.org/op"
)

func TestAMovedRowGlidesFromItsOldPlace(t *testing.T) {
	var rows Rows
	now := time.Now()
	sync := func(keys ...string) map[string]int {
		rows.sync(Context{Ops: new(op.Ops), Now: now}, keys)
		offsets := map[string]int{}

		for _, row := range rows.rows {
			offsets[row.key] = row.offset(now).Y
		}

		return offsets
	}

	sync("a", "b", "c")

	for _, row := range rows.rows {
		row.height, row.laid = 30, true
	}

	if got := sync("b", "c", "a"); got["a"] != -60 || got["b"] != 30 || got["c"] != 30 {
		t.Fatalf("got %v, want every row drawn where it was", got)
	}

	if got := sync("b", "c", "a", "d"); got["a"] != -60 || got["d"] != 0 {
		t.Fatalf("got %v, want an added row to leave the others alone", got)
	}

	rows.Rename(func(key string) string {
		if key == "a" {
			return "z"
		}

		return key
	})

	if got := sync("z", "b", "c", "d"); len(got) != 4 || got["z"] != 0 {
		t.Fatalf("got %v, want the renamed row to be the same one", got)
	}
}
