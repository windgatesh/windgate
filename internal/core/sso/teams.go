package sso

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"

	"github.com/windgatesh/windgate/internal/core/cloudsync"
	"github.com/windgatesh/windgate/internal/core/teamsync"
)

const (
	keyPath   = "/v1/key"
	teamsPath = "/v1/teams"
	maxTeams  = 8 << 20
)

var errTeamGone = errors.New("sso: you are no longer in that team")

func teamPath(team, what string) string {
	return teamsPath + "/" + team + "/" + what
}

func (store *Store) PublishKey(ctx context.Context, public []byte) error {
	return store.ask(ctx, http.MethodPut, keyPath, map[string][]byte{"public": public}, nil)
}

func (store *Store) Teams(ctx context.Context) ([]teamsync.Team, error) {
	var answer struct {
		Teams []teamsync.Team `json:"teams"`
	}

	return answer.Teams, store.ask(ctx, http.MethodGet, teamsPath, nil, &answer)
}

func (store *Store) LoadTeam(ctx context.Context, team string) ([]byte, string, error) {
	response, err := store.request(ctx, http.MethodGet, teamPath(team, "vault"), nil, nil)

	if err != nil {
		return nil, "", err
	}

	defer response.Body.Close()

	if err := teamError(response); err != nil {
		return nil, "", err
	}

	version, err := strconv.Unquote(response.Header.Get("ETag"))

	if err != nil {
		return nil, "", ErrNotServer
	}

	sealed, err := io.ReadAll(io.LimitReader(response.Body, maxVault))
	return sealed, version, err
}

func (store *Store) SaveTeam(ctx context.Context, team string, save teamsync.Save) (string, error) {
	var answer struct {
		Version string `json:"version"`
	}

	err := store.ask(ctx, http.MethodPut, teamPath(team, "vault"), save, &answer)
	return answer.Version, err
}

func (store *Store) GrantTeam(ctx context.Context, team string, epoch int64, grants []teamsync.Grant) error {
	return store.ask(ctx, http.MethodPost, teamPath(team, "grants"), map[string]any{"epoch": epoch, "grants": grants}, nil)
}

func (store *Store) AskForKey(ctx context.Context, team string) error {
	return store.ask(ctx, http.MethodDelete, teamPath(team, "grants"), nil, nil)
}

func (store *Store) ask(ctx context.Context, method, path string, body, answer any) error {
	var raw []byte

	if body != nil {
		encoded, err := json.Marshal(body)

		if err != nil {
			return err
		}

		raw = encoded
	}

	response, err := store.request(ctx, method, path, raw, nil)

	if err != nil {
		return err
	}

	defer response.Body.Close()

	if err := teamError(response); err != nil || answer == nil {
		return err
	}

	return json.NewDecoder(io.LimitReader(response.Body, maxTeams)).Decode(answer)
}

func teamError(response *http.Response) error {
	switch response.StatusCode {
	case http.StatusOK, http.StatusNoContent:
		return nil
	case http.StatusNotFound:
		return teamsync.ErrNoTeams
	case http.StatusForbidden:
		return errTeamGone
	case http.StatusPreconditionFailed:
		return cloudsync.ErrStale
	case http.StatusRequestEntityTooLarge:
		return ErrTooLarge
	}

	return fmt.Errorf("sso: teams: %s", response.Status)
}
