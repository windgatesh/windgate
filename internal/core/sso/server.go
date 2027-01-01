package sso

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/windgatesh/windgate/internal/core/cloudsync"
)

const (
	serviceName = "windgate-sync"
	infoPath    = "/v1/info"
	vaultPath   = "/v1/vault"
	maxInfo     = 64 << 10
	maxVault    = 64 << 20
	anyVersion  = "*"

	modePersonal = "personal"
	modeBusiness = "business"
)

var (
	ErrNotServer  = errors.New("sso: there is no windgate sync server at that address")
	ErrNoProvider = errors.New("sso: that server has no way to sign in")
	ErrTooLarge   = errors.New("sso: the vault is too large for that server")
)

func Place(server, mode, company string) string {
	host := HostOf(server)

	switch {
	case mode == modePersonal:
		return "Personal · " + host
	case mode == modeBusiness && company != "":
		return "Company · " + company
	case mode == modeBusiness:
		return "Company · " + host
	}

	return host
}

type TokenSource func(ctx context.Context, renew bool) (string, error)

type Store struct {
	server  string
	token   TokenSource
	client  *http.Client
	version string
}

func Providers(ctx context.Context, server string) ([]Provider, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, server+infoPath, nil)

	if err != nil {
		return nil, err
	}

	response, err := (&http.Client{Timeout: requestTimeout}).Do(request)

	if err != nil {
		return nil, fmt.Errorf("sso: server: %w", err)
	}

	defer response.Body.Close()

	var info struct {
		Service   string     `json:"service"`
		Mode      string     `json:"mode"`
		Company   string     `json:"organization"`
		Providers []Provider `json:"providers"`
	}

	err = json.NewDecoder(io.LimitReader(response.Body, maxInfo)).Decode(&info)

	if err != nil || response.StatusCode != http.StatusOK || info.Service != serviceName {
		return nil, ErrNotServer
	}

	if len(info.Providers) == 0 {
		return nil, ErrNoProvider
	}

	for index := range info.Providers {
		info.Providers[index].Mode, info.Providers[index].Company = info.Mode, info.Company
	}

	return info.Providers, nil
}

func NewStore(server string, token TokenSource) *Store {
	return &Store{server: server, token: token, client: &http.Client{Timeout: requestTimeout}}
}

func (store *Store) Load(ctx context.Context) ([]byte, error) {
	response, err := store.send(ctx, http.MethodGet, nil)

	if err != nil {
		return nil, err
	}

	defer response.Body.Close()
	store.version = response.Header.Get("ETag")

	switch response.StatusCode {
	case http.StatusOK:
		return io.ReadAll(io.LimitReader(response.Body, maxVault))
	case http.StatusNotFound:
		return nil, cloudsync.ErrNoFile
	}

	return nil, fmt.Errorf("sso: download: %s", response.Status)
}

func (store *Store) Save(ctx context.Context, sealed []byte) error {
	response, err := store.send(ctx, http.MethodPut, sealed)

	if err != nil {
		return err
	}

	defer response.Body.Close()

	switch response.StatusCode {
	case http.StatusNoContent:
		store.version = response.Header.Get("ETag")
		return nil
	case http.StatusPreconditionFailed:
		return cloudsync.ErrStale
	case http.StatusRequestEntityTooLarge:
		return ErrTooLarge
	}

	return fmt.Errorf("sso: upload: %s", response.Status)
}

func (store *Store) send(ctx context.Context, method string, body []byte) (*http.Response, error) {
	return store.request(ctx, method, vaultPath, body, store.condition)
}

func (store *Store) request(ctx context.Context, method, path string, body []byte, prepare func(*http.Request)) (*http.Response, error) {
	for _, renew := range []bool{false, true} {
		token, err := store.token(ctx, renew)

		if err != nil {
			return nil, err
		}

		request, err := http.NewRequestWithContext(ctx, method, store.server+path, bytes.NewReader(body))

		if err != nil {
			return nil, err
		}

		request.Header.Set("Authorization", "Bearer "+token)

		if prepare != nil {
			prepare(request)
		}

		response, err := store.client.Do(request)

		if err != nil {
			return nil, fmt.Errorf("sso: server: %w", err)
		}

		if response.StatusCode != http.StatusUnauthorized {
			return response, nil
		}

		response.Body.Close()
	}

	return nil, cloudsync.ErrSignedOut
}

func (store *Store) condition(request *http.Request) {
	if request.Method != http.MethodPut {
		return
	}

	if store.version == "" {
		request.Header.Set("If-None-Match", anyVersion)
		return
	}

	request.Header.Set("If-Match", store.version)
}
