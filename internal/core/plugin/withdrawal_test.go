package plugin

import (
	"errors"
	"testing"
)

func TestWithdrawnPluginsStopAndComeBack(t *testing.T) {
	root := t.TempDir()
	options := Options{Root: root, Host: &fakeHost{}}
	manager := Open(options)
	defer manager.Close()
	pack := scripted(t, "", `windgate.command{title = "Go", run = function() end}`)
	id := pack.Manifest.ID

	if err := manager.Install(pack, pack.Manifest.Access(), true); err != nil {
		t.Fatal(err)
	}

	bad := []Withdrawal{{ID: id, Through: pack.Manifest.Version, Reason: "It sends data away."}}
	items, err := manager.Withdraw(bad)

	if err != nil || len(items) != 1 || items[0].Running || items[0].Withdrawn != bad[0].Reason {
		t.Fatalf("got %+v, %v", items, err)
	}

	if items, err := manager.Withdraw(bad); err != nil || len(items) != 0 {
		t.Errorf("it was reported twice: %+v, %v", items, err)
	}

	if err := manager.Enable(id, pack.Manifest.Access()); !errors.Is(err, ErrWithdrawn) {
		t.Errorf("got %v, want %v", err, ErrWithdrawn)
	}

	again := Open(options)
	defer again.Close()

	if again.Items()[0].Running {
		t.Error("it runs again after a restart")
	}

	if _, err := manager.Withdraw(nil); err != nil || !manager.Items()[0].Running {
		t.Errorf("it doesn't come back: %+v, %v", manager.Items()[0], err)
	}
}

func TestWithdrawalsLeaveOwnPluginsAndFixedVersions(t *testing.T) {
	manager := Open(Options{Root: t.TempDir(), Host: &fakeHost{}})
	defer manager.Close()
	pack := scripted(t, "", `print("hi")`)

	if err := manager.Install(pack, pack.Manifest.Access(), false); err != nil {
		t.Fatal(err)
	}

	if items, err := manager.Withdraw([]Withdrawal{{ID: pack.Manifest.ID, Reason: "Bad."}}); err != nil || len(items) != 0 {
		t.Errorf("a plugin from a file was withdrawn: %+v, %v", items, err)
	}

	fixed := Withdrawal{ID: pack.Manifest.ID, Through: "0.0.1", Reason: "Bad."}

	if fixed.Affects(pack.Manifest) {
		t.Error("a newer version was withdrawn")
	}
}

func TestWithdrawnPluginsLeaveTheMarket(t *testing.T) {
	pack := scripted(t, "", `print("hi")`)
	data, archives, err := BuildIndex([]Package{pack}, []Withdrawal{{ID: pack.Manifest.ID, Reason: "Bad."}})

	if err != nil || len(archives) != 0 {
		t.Fatalf("got %d archives, %v", len(archives), err)
	}

	catalog, err := ParseIndex(data)

	if err != nil || len(catalog.Plugins) != 0 || len(catalog.Withdrawn) != 1 {
		t.Errorf("got %+v, %v", catalog, err)
	}
}
