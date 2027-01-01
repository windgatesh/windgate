package accountsync

import (
	"bytes"
	"database/sql"
	"errors"
	"slices"
	"testing"

	"github.com/windgatesh/windgate/internal/core/sso"
	"github.com/windgatesh/windgate/internal/core/vault"
)

const teamID = "team-infra"

type teamBench struct {
	t        *testing.T
	pool     *sql.DB
	address  string
	provider sso.Provider
}

type member struct {
	*vault.Vault
	sync *Syncer
	id   string
}

func newTeamBench(t *testing.T) *teamBench {
	t.Helper()
	address, pool := localServer(t)
	providers, err := sso.Providers(t.Context(), address)

	if err != nil {
		t.Fatal(err)
	}

	bench := &teamBench{t: t, pool: pool, address: address, provider: providers[0]}
	bench.exec("INSERT INTO teams (id, name, provider, source, created) VALUES (?, 'Infra', '', '', 0)", teamID)
	return bench
}

func (bench *teamBench) exec(query string, args ...any) {
	bench.t.Helper()

	if _, err := bench.pool.ExecContext(bench.t.Context(), query, args...); err != nil {
		bench.t.Fatal(err)
	}
}

func (bench *teamBench) member(name string) member {
	bench.t.Helper()
	store, syncer := person{name}.device(bench.t, bench.address, bench.provider)
	turnOn(bench.t, store, syncer)
	syncNow(bench.t, syncer)
	return member{Vault: store, sync: syncer, id: bench.idOf(name)}
}

func (bench *teamBench) idOf(name string) string {
	bench.t.Helper()
	var id string

	if err := bench.pool.QueryRowContext(bench.t.Context(), "SELECT id FROM accounts WHERE username = ?", name).Scan(&id); err != nil {
		bench.t.Fatal(err)
	}

	return id
}

func (bench *teamBench) join(member member, access string) {
	bench.exec("INSERT INTO team_people (team, person, access) VALUES (?, ?, ?) ON CONFLICT (team, person) DO UPDATE SET access = excluded.access", teamID, member.id, access)
}

func (bench *teamBench) leave(member member) {
	bench.exec("DELETE FROM team_people WHERE team = ? AND person = ?", teamID, member.id)
	bench.exec("UPDATE teams SET stale = 1 WHERE id = ?", teamID)
}

func (member member) shared() []vault.Host {
	return member.Snapshot().TeamContent(teamID).Hosts
}

func TestTeamServersReachOnlyTheTeam(t *testing.T) {
	bench := newTeamBench(t)
	ana, bruno := bench.member("ana"), bench.member("bruno")
	bench.join(ana, vault.TeamEdit)
	bench.join(bruno, vault.TeamUse)
	syncNow(t, ana.sync)
	key, err := ana.SaveKey(vault.Key{Label: "deploy", Private: "PRIVATE", Public: "ssh-ed25519 AAAA"})

	if err != nil {
		t.Fatal(err)
	}

	mine, err := ana.SaveHost(vault.Host{Label: "web", Address: "web.acme", Auth: vault.AuthKey, KeyID: key.ID})

	if err != nil {
		t.Fatal(err)
	}

	if err := ana.MoveHost(mine.ID, "Infra/Web"); !errors.Is(err, vault.ErrSharing) {
		t.Fatalf("got %v, want to be asked before sharing", err)
	}

	mine.Group = "Infra/Web"
	web, err := ana.ShareHost(mine)

	if err != nil {
		t.Fatal(err)
	}

	if _, kept := ana.Key(key.ID); !kept || web.KeyID == key.ID || web.ID == mine.ID {
		t.Fatalf("got %+v, want a copy for the team and the own key kept", web)
	}

	syncNow(t, ana.sync)
	syncNow(t, bruno.sync)
	got := bruno.shared()

	if len(got) != 1 || got[0].Address != "web.acme" || got[0].Group != "Web" {
		t.Fatalf("got %+v, want the server of the team", got)
	}

	if used, _ := bruno.Key(got[0].KeyID); used.Private != "PRIVATE" {
		t.Fatalf("got %+v, want the key of the team", used)
	}

	var sealed []byte

	if err := bench.pool.QueryRowContext(t.Context(), "SELECT sealed FROM teams WHERE id = ?", teamID).Scan(&sealed); err != nil {
		t.Fatal(err)
	}

	if len(sealed) == 0 || contains(sealed, "web.acme", "PRIVATE", "deploy") {
		t.Fatal("want only sealed data on the server")
	}

	if err := bruno.DeleteHost(got[0].ID); !errors.Is(err, vault.ErrTeamReadOnly) {
		t.Fatalf("got %v deleting with use only, want it refused", err)
	}

	if personal := bruno.Snapshot().Personal(); len(personal.Hosts)+len(personal.Keys) != 0 {
		t.Fatalf("got %+v among the personal things", personal)
	}

	if err := bruno.TouchHost(got[0].ID); err != nil {
		t.Fatal(err)
	}

	setAddress(t, ana.Vault, web.ID, "web.new")
	syncNow(t, ana.sync)
	syncNow(t, bruno.sync)

	if host, _ := bruno.Host(web.ID); host.Address != "web.new" || host.LastUsed.IsZero() {
		t.Fatalf("got %+v, want the change and the own last use", host)
	}

	before := ana.Snapshot().Teams[0]
	bench.leave(bruno)
	syncNow(t, bruno.sync)
	syncNow(t, ana.sync)
	after := ana.Snapshot().Teams[0]

	if data := bruno.Snapshot(); len(data.Hosts)+len(data.Keys)+len(data.Teams)+len(data.AllFolders()) != 0 {
		t.Fatalf("got %+v left after leaving the team", data)
	}

	if after.Epoch != before.Epoch+1 || string(after.Key) == string(before.Key) || len(ana.shared()) != 1 {
		t.Fatal("want a new key for who stays")
	}

	out, _ := ana.Host(web.ID)
	out.Group = ""

	if _, err := ana.SaveHost(out); !errors.Is(err, vault.ErrUnsharing) {
		t.Fatalf("got %v, want to be asked before taking it from the team", err)
	}

	if _, err := ana.ShareHost(out); err != nil {
		t.Fatal(err)
	}

	syncNow(t, ana.sync)

	if len(ana.shared()) != 0 || len(ana.Snapshot().Personal().Hosts) != 1 {
		t.Fatal("want the server out of the team and back with the personal ones")
	}
}

func TestTeamEditorsMergeTheirChanges(t *testing.T) {
	bench := newTeamBench(t)
	ana, bruno := bench.member("ana"), bench.member("bruno")
	bench.join(ana, vault.TeamEdit)
	bench.join(bruno, vault.TeamEdit)
	syncNow(t, ana.sync)
	syncNow(t, bruno.sync)
	web, err := ana.SaveHost(vault.Host{Label: "web", Address: "web.acme", Group: "Infra"})

	if err != nil {
		t.Fatal(err)
	}

	if _, err := bruno.SaveHost(vault.Host{Label: "db", Address: "db.acme", Group: "Infra"}); err != nil {
		t.Fatal(err)
	}

	syncNow(t, ana.sync)
	syncNow(t, bruno.sync)
	syncNow(t, ana.sync)

	if len(ana.shared()) != 2 || len(bruno.shared()) != 2 {
		t.Fatalf("got %d and %d servers, want both in both", len(ana.shared()), len(bruno.shared()))
	}

	setAddress(t, ana.Vault, web.ID, "web.ana")
	setAddress(t, bruno.Vault, web.ID, "web.bruno")
	syncNow(t, ana.sync)
	result := syncNow(t, bruno.sync)

	if len(result.Conflicts) != 1 {
		t.Fatalf("got %d conflicts, want 1", len(result.Conflicts))
	}

	if _, err := bruno.sync.Resolve(t.Context(), map[string]bool{result.Conflicts[0].Key(): false}); err != nil {
		t.Fatal(err)
	}

	syncNow(t, ana.sync)

	if got := addressOf(ana.Vault, web.ID); got != "web.bruno" {
		t.Fatalf("got %q, want the version bruno kept", got)
	}

	second := bench.member("ana")

	if len(second.shared()) != 2 {
		t.Fatal("want the team on the second device without asking anybody")
	}

	if err := ana.sync.SignOut(t.Context()); err != nil {
		t.Fatal(err)
	}

	if len(ana.Snapshot().Teams)+len(ana.shared()) != 0 {
		t.Fatal("want nothing of the team after signing out")
	}
}

func contains(raw []byte, secrets ...string) bool {
	return slices.ContainsFunc(secrets, func(secret string) bool { return bytes.Contains(raw, []byte(secret)) })
}
