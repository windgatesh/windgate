package teamsync

import (
	"context"
	"errors"
	"slices"

	"github.com/windgatesh/windgate/internal/core/cloudsync"
	"github.com/windgatesh/windgate/internal/core/secure"
	"github.com/windgatesh/windgate/internal/core/vault"
)

const someone = "a teammate"

var (
	ErrNoTeams = errors.New("teamsync: that server has no teams")
	errLocked  = errors.New("teamsync: the key doesn't open the team")
)

type Person struct {
	ID     string `json:"id"`
	Public []byte `json:"public"`
}

type Grant struct {
	Person string `json:"person"`
	Public []byte `json:"public"`
	Sealed []byte `json:"sealed"`
}

type Team struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Access  string   `json:"access"`
	Epoch   int64    `json:"epoch"`
	Version string   `json:"version"`
	Stale   bool     `json:"stale"`
	Sealed  []byte   `json:"sealed"`
	People  []Person `json:"people"`
	Waiting []Person `json:"waiting"`
}

type Save struct {
	Expected string  `json:"expected"`
	Epoch    int64   `json:"epoch"`
	Rotate   bool    `json:"rotate"`
	Sealed   []byte  `json:"sealed"`
	Servers  int     `json:"servers"`
	Keys     int     `json:"keys"`
	Grants   []Grant `json:"grants,omitempty"`
}

type Server interface {
	PublishKey(ctx context.Context, public []byte) error
	Teams(ctx context.Context) ([]Team, error)
	LoadTeam(ctx context.Context, team string) (sealed []byte, version string, err error)
	SaveTeam(ctx context.Context, team string, save Save) (version string, err error)
	GrantTeam(ctx context.Context, team string, epoch int64, grants []Grant) error
	AskForKey(ctx context.Context, team string) error
}

type Result struct {
	Teams     []vault.Team
	Conflicts []cloudsync.Conflict
}

type run struct {
	server  Server
	me      identity
	name    string
	local   vault.Data
	choices cloudsync.Choices
}

func Run(ctx context.Context, server Server, state vault.SyncState, local vault.Data, choices cloudsync.Choices) (Result, error) {
	me, err := newIdentity(state.Secret)

	if err != nil {
		return Result{}, err
	}

	if err := server.PublishKey(ctx, me.public); err != nil {
		return Result{}, err
	}

	listed, err := server.Teams(ctx)

	if err != nil {
		return Result{}, err
	}

	run := run{server: server, me: me, name: nameOf(state), local: local, choices: choices}
	var result Result
	var failed error

	for _, remote := range listed {
		team, conflicts, err := run.team(ctx, remote)

		if err != nil {
			failed = errors.Join(failed, err)
			team = run.known(remote)
		}

		result.Teams = append(result.Teams, team)
		result.Conflicts = append(result.Conflicts, conflicts...)
	}

	return result, failed
}

func nameOf(state vault.SyncState) string {
	if state.Account == nil || state.Account.Name == "" {
		return someone
	}

	return state.Account.Name
}

func (run run) known(remote Team) vault.Team {
	team := vault.Team{ID: remote.ID}
	index := slices.IndexFunc(run.local.Teams, func(saved vault.Team) bool { return saved.ID == remote.ID })

	if index >= 0 {
		team = run.local.Teams[index]
	}

	team.Name, team.Access = remote.Name, remote.Access
	return team
}

func (run run) team(ctx context.Context, remote Team) (vault.Team, []cloudsync.Conflict, error) {
	team := run.known(remote)
	key, err := run.keyFor(ctx, team, remote)

	if err != nil {
		return team, nil, err
	}

	if key == nil && (remote.Epoch > 0 || remote.Access != vault.TeamEdit) {
		team.Key = nil
		return team, nil, nil
	}

	content, err := run.load(ctx, team, remote, key)

	if errors.Is(err, errLocked) {
		team.Key = nil
		return team, nil, run.server.AskForKey(ctx, remote.ID)
	}

	if err != nil {
		return team, nil, err
	}

	merged, changed, err := run.merge(team, content)

	if err != nil {
		return team, nil, err
	}

	team.Content = &merged.Merged

	if len(merged.Conflicts) > 0 {
		team.Key, team.Epoch = key, remote.Epoch
		return team, merged.Conflicts, run.grant(ctx, remote, key, remote.Waiting)
	}

	team.Key, team.Epoch, team.Version, team.Base = key, remote.Epoch, remote.Version, &merged.Merged
	rotate := remote.Access == vault.TeamEdit && (remote.Stale || remote.Epoch == 0)

	if !rotate && !changed {
		return team, nil, run.grant(ctx, remote, key, remote.Waiting)
	}

	if rotate {
		team.Key, team.Epoch = secure.Random(keySize), remote.Epoch+1
	}

	version, err := run.save(ctx, team, remote, rotate)

	if err != nil {
		return team, nil, err
	}

	team.Version = version

	if rotate {
		return team, nil, nil
	}

	return team, nil, run.grant(ctx, remote, key, remote.Waiting)
}

func (run run) keyFor(ctx context.Context, team vault.Team, remote Team) ([]byte, error) {
	if remote.Epoch == 0 {
		return nil, nil
	}

	if len(remote.Sealed) > 0 {
		key, err := run.me.openKey(remote.Sealed, remote.ID, remote.Epoch)

		if err == nil {
			return key, nil
		}

		if err := run.server.AskForKey(ctx, remote.ID); err != nil {
			return nil, err
		}
	}

	if team.Epoch == remote.Epoch && team.Ready() {
		return team.Key, nil
	}

	return nil, nil
}

func (run run) load(ctx context.Context, team vault.Team, remote Team, key []byte) (shared, error) {
	if remote.Version == "" {
		return shared{}, nil
	}

	if remote.Version == team.Version && team.Base != nil {
		return shared{By: someone, Data: *team.Base}, nil
	}

	sealed, version, err := run.server.LoadTeam(ctx, remote.ID)

	if err != nil {
		return shared{}, err
	}

	if version != remote.Version {
		return shared{}, cloudsync.ErrStale
	}

	return openShared(key, sealed, remote.ID, remote.Epoch)
}

func (run run) merge(team vault.Team, content shared) (cloudsync.Result, bool, error) {
	if team.Access != vault.TeamEdit {
		return cloudsync.Result{Merged: content.Data}, false, nil
	}

	var base vault.Data

	if team.Base != nil {
		base = *team.Base
	}

	return cloudsync.Combine(base, run.local.TeamContent(team.ID), content.Data, content.By, run.choices)
}

func (run run) save(ctx context.Context, team vault.Team, remote Team, rotate bool) (string, error) {
	sealed, err := sealShared(team.Key, shared{By: run.name, Data: *team.Content}, team.ID, team.Epoch)

	if err != nil {
		return "", err
	}

	save := Save{Expected: remote.Version, Epoch: remote.Epoch, Rotate: rotate, Sealed: sealed, Servers: len(team.Content.Hosts), Keys: len(team.Content.Keys)}

	if rotate {
		save.Grants = grants(team.Key, team.ID, team.Epoch, remote.People)
	}

	return run.server.SaveTeam(ctx, team.ID, save)
}

func (run run) grant(ctx context.Context, remote Team, key []byte, people []Person) error {
	if len(people) == 0 || remote.Epoch == 0 {
		return nil
	}

	return run.server.GrantTeam(ctx, remote.ID, remote.Epoch, grants(key, remote.ID, remote.Epoch, people))
}

func grants(key []byte, team string, epoch int64, people []Person) []Grant {
	list := make([]Grant, 0, len(people))

	for _, person := range people {
		sealed, err := sealKey(key, person.Public, team, epoch)

		if err != nil {
			continue
		}

		list = append(list, Grant{Person: person.ID, Public: person.Public, Sealed: sealed})
	}

	return list
}
