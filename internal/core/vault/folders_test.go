package vault

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestCollapsedFoldersFollowTheirFolder(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	store, err := OpenAt(path)

	if err != nil {
		t.Fatal(err)
	}

	for _, folder := range []string{"Clients/Acme", "Work"} {
		store.CreateFolder(folder)
		store.CollapseFolder(folder, true)
	}

	store.RenameFolder("Clients", "Customers")
	store.DeleteFolder("Work")
	reopened, err := OpenAt(path)

	if err != nil {
		t.Fatal(err)
	}

	if got := reopened.Snapshot().Collapsed; !slices.Equal(got, []string{"Customers/Acme"}) {
		t.Fatalf("got %v, want only Customers/Acme", got)
	}

	reopened.CollapseFolder("Customers/Acme", false)

	if got := reopened.Snapshot().Collapsed; len(got) != 0 {
		t.Fatalf("got %v, want none", got)
	}
}
