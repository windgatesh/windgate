package vault

import (
	"path/filepath"
	"slices"
	"testing"
)

func titles(store *Vault, folder string) []string {
	hosts := store.Snapshot().Hosts
	SortHosts(hosts)
	var out []string

	for _, host := range hosts {
		if host.Group == folder {
			out = append(out, host.Title())
		}
	}

	return out
}

func TestPlacedHostsKeepTheirOrder(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	store, err := OpenAt(path)

	if err != nil {
		t.Fatal(err)
	}

	ids := map[string]string{}

	for _, name := range []string{"beta", "Alpha", "gamma"} {
		host, err := store.SaveHost(Host{Label: name})

		if err != nil {
			t.Fatal(err)
		}

		ids[name] = host.ID
	}

	check := func(folder string, want ...string) {
		t.Helper()

		if got := titles(store, folder); !slices.Equal(got, want) {
			t.Fatalf("got %v in %q, want %v", got, folder, want)
		}
	}

	check("", "Alpha", "beta", "gamma")
	store.PlaceHost(ids["Alpha"], ids["beta"], false)

	if host, _ := store.Host(ids["Alpha"]); host.Position != 0 {
		t.Fatal("dropping a host where it was fixed the order")
	}

	store.PlaceHost(ids["gamma"], ids["Alpha"], false)
	check("", "gamma", "Alpha", "beta")
	store.PlaceHost(ids["gamma"], ids["beta"], true)
	check("", "Alpha", "beta", "gamma")
	store.PlaceHost(ids["beta"], ids["Alpha"], false)

	edited, _ := store.Host(ids["beta"])
	edited.Label, edited.Position = "zeta", 0
	store.SaveHost(edited)
	store.SaveHost(Host{Label: "aaa"})
	check("", "zeta", "Alpha", "gamma", "aaa")

	store.MoveHost(ids["gamma"], "Work")
	store.PlaceHost(ids["beta"], ids["gamma"], true)
	check("Work", "gamma", "zeta")

	if store, err = OpenAt(path); err != nil {
		t.Fatal(err)
	}

	check("Work", "gamma", "zeta")
	check("", "Alpha", "aaa")
}

func TestPlacedFoldersKeepTheirOrder(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	store, err := OpenAt(path)

	if err != nil {
		t.Fatal(err)
	}

	for _, folder := range []string{"Beta/Two", "Beta/One", "Alpha", "Gamma"} {
		store.CreateFolder(folder)
	}

	check := func(want ...string) {
		t.Helper()

		if got := store.Snapshot().AllFolders(); !slices.Equal(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	}

	check("Alpha", "Beta", "Beta/One", "Beta/Two", "Gamma")
	store.PlaceFolder("Gamma", "Alpha", false)
	store.PlaceFolder("Beta/One", "Beta/Two", true)
	check("Gamma", "Alpha", "Beta", "Beta/Two", "Beta/One")
	store.PlaceFolder("Alpha", "Beta", true)
	store.RenameFolder("Beta", "Zeta")
	check("Gamma", "Zeta", "Zeta/Two", "Zeta/One", "Alpha")
	store.RenameFolder("Gamma", "Zeta/Gamma")
	store.CreateFolder("Aaa")
	check("Zeta", "Zeta/Two", "Zeta/One", "Zeta/Gamma", "Alpha", "Aaa")
	store.DeleteFolder("Zeta")

	if store, err = OpenAt(path); err != nil {
		t.Fatal(err)
	}

	check("Alpha", "Aaa")
	store.SortByName()
	check("Aaa", "Alpha")

	if store.Snapshot().IsArranged() {
		t.Fatal("still arranged after sorting by name")
	}
}
