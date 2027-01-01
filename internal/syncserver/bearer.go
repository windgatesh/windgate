package syncserver

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
)

const (
	bearerPrefix    = "Bearer "
	discoverTimeout = 10 * time.Second
	discoverRetry   = 5 * time.Second
)

var errUnavailable = errors.New("bearer: the identity provider can't be reached")

type owner struct {
	issuer  string
	subject string
}

type external struct {
	provider Provider
	now      func() time.Time

	mu       sync.Mutex
	verifier *oidc.IDTokenVerifier
	tried    time.Time
}

func (external *external) load() (*oidc.IDTokenVerifier, error) {
	external.mu.Lock()
	defer external.mu.Unlock()

	if external.verifier != nil {
		return external.verifier, nil
	}

	if time.Since(external.tried) < discoverRetry {
		return nil, errUnavailable
	}

	external.tried = time.Now()
	client := &http.Client{Timeout: discoverTimeout}
	provider, err := oidc.NewProvider(oidc.ClientContext(context.Background(), client), external.provider.Issuer)

	if err != nil {
		return nil, errors.Join(errUnavailable, err)
	}

	external.verifier = provider.Verifier(&oidc.Config{ClientID: external.provider.ClientID, Now: external.now})
	return external.verifier, nil
}

func (server *Server) owner(writer http.ResponseWriter, request *http.Request) (owner, bool) {
	raw, sent := strings.CutPrefix(request.Header.Get("Authorization"), bearerPrefix)

	if !sent {
		respondUnauthorized(writer)
		return owner{}, false
	}

	verifier, err := server.verifierFor(issuerOf(raw))

	if errors.Is(err, errUnavailable) {
		server.log.Warn("bearer: provider", slog.Any("error", err))
		respondError(writer, http.StatusServiceUnavailable, "the identity provider can't be reached")
		return owner{}, false
	}

	if verifier == nil {
		respondUnauthorized(writer)
		return owner{}, false
	}

	token, err := verifier.Verify(request.Context(), raw)

	if err != nil {
		server.log.Info("bearer: rejected", slog.Any("error", err))
		respondUnauthorized(writer)
		return owner{}, false
	}

	if token.Issuer != server.config.URL {
		return owner{issuer: token.Issuer, subject: token.Subject}, true
	}

	_, err = server.queries.AccountByID(request.Context(), token.Subject)

	if errors.Is(err, sql.ErrNoRows) {
		respondUnauthorized(writer)
		return owner{}, false
	}

	if err != nil {
		server.fail(writer, "bearer: account", err)
		return owner{}, false
	}

	return owner{issuer: token.Issuer, subject: token.Subject}, true
}

func (server *Server) verifierFor(issuer string) (*oidc.IDTokenVerifier, error) {
	if server.config.Accounts && issuer == server.config.URL {
		return server.own, nil
	}

	if server.external != nil && issuer == server.external.provider.Issuer {
		return server.external.load()
	}

	return nil, nil
}

func issuerOf(raw string) string {
	parts := strings.Split(raw, ".")

	if len(parts) != 3 {
		return ""
	}

	payload, err := base64.RawURLEncoding.DecodeString(parts[1])

	if err != nil {
		return ""
	}

	var claims struct {
		Issuer string `json:"iss"`
	}

	json.Unmarshal(payload, &claims)
	return claims.Issuer
}

func respondUnauthorized(writer http.ResponseWriter) {
	writer.Header().Set("WWW-Authenticate", "Bearer")
	respondError(writer, http.StatusUnauthorized, "sign in again")
}
