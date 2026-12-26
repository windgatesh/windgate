package onboarding

import (
	"slices"
	"testing"
	"time"
)

func TestTypedServersJoinTheList(t *testing.T) {
	servers := servers{list: []*server{{name: "web-01"}, {name: "backups", off: true}}}
	now := time.Now()

	for _, typed := range []string{"", "not a host @", "root@"} {
		if servers.add(typed, now) {
			t.Errorf("added %q", typed)
		}
	}

	if !servers.add("root@shop.example.com:2222", now) {
		t.Fatal("the server was not added")
	}

	if servers.add("root@shop.example.com:2222", now) {
		t.Error("the same server was added twice")
	}

	typed, aliases := servers.coming()

	if len(typed) != 1 || typed[0].Address != "shop.example.com" || typed[0].Port != 2222 || typed[0].Username != "root" {
		t.Errorf("got %+v", typed)
	}

	if want := []string{"web-01"}; !slices.Equal(aliases, want) {
		t.Errorf("got %v, want %v", aliases, want)
	}

	if listed := servers.list[2]; listed.name != "shop.example.com" || listed.lead != "root@" {
		t.Errorf("got name %q after %q", listed.name, listed.lead)
	}
}
