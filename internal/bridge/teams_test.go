package bridge

import (
	"testing"

	"github.com/windgatesh/windgate/internal/core/vault"
)

func TestSharingAHostAsksFirst(t *testing.T) {
	test := newHarness(t)
	store, err := test.store()

	if err != nil {
		t.Fatal(err)
	}

	tickets := vault.Data{Hosts: []vault.Host{{ID: "h1", Label: "tickets", Address: "tickets.acme"}}}
	teams := []vault.Team{
		{ID: "t1", Name: "Infra", Access: vault.TeamEdit, Key: []byte("key"), Content: &vault.Data{}},
		{ID: "t2", Name: "Support", Access: vault.TeamUse, Key: []byte("key"), Content: &tickets},
	}

	if err := store.ApplyTeams(teams, store.Revision()); err != nil {
		t.Fatal(err)
	}

	host := map[string]any{"label": "web", "address": "web.acme", "port": 22, "auth": vault.AuthPassword, "password": "hunter2"}
	host["id"] = test.run("host.save", host)["id"]
	host["folder"] = "Infra"
	question, asked := test.run("host.save", host)["question"].(map[string]any)

	if !asked || question["title"] != "Share with Infra?" || test.hostNamed("web")["team"] != "" {
		t.Fatalf("got %v, want to be asked before sharing", question)
	}

	host["agreed"] = true
	test.run("host.save", host)

	if got := test.hostNamed("web"); got["team"] != "Infra" || got["readOnly"] != false {
		t.Fatalf("got %v, want the host in the team", got)
	}

	if got := test.hostNamed("tickets"); got["readOnly"] != true {
		t.Fatalf("got %v, want it locked", got)
	}
}
