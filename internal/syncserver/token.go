package syncserver

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"

	"github.com/windgatesh/windgate/internal/syncserver/db/gen"
)

const (
	grantCode       = "authorization_code"
	grantRefresh    = "refresh_token"
	errInvalidGrant = "invalid_grant"
	sessionLifetime = 90 * 24 * time.Hour
	tokenSeparator  = "."
)

type identity struct {
	Name     string `json:"name"`
	Username string `json:"preferred_username"`
	Nonce    string `json:"nonce,omitempty"`
}

type tokenResponse struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int64  `json:"expires_in"`
	RefreshToken string `json:"refresh_token"`
	IDToken      string `json:"id_token"`
}

func (server *Server) discovery(writer http.ResponseWriter, _ *http.Request) {
	base := server.config.URL

	respondJSON(writer, http.StatusOK, map[string]any{
		"issuer":                                         base,
		"authorization_endpoint":                         base + pathAuthorize,
		"token_endpoint":                                 base + pathToken,
		"revocation_endpoint":                            base + pathRevoke,
		"jwks_uri":                                       base + pathKeys,
		"response_types_supported":                       []string{responseCode},
		"grant_types_supported":                          []string{grantCode, grantRefresh},
		"subject_types_supported":                        []string{"public"},
		"id_token_signing_alg_values_supported":          []string{string(jose.ES256)},
		"scopes_supported":                               []string{"openid", "profile", "offline_access"},
		"token_endpoint_auth_methods_supported":          []string{"none"},
		"code_challenge_methods_supported":               []string{methodS256},
		"authorization_response_iss_parameter_supported": true,
	})
}

func (server *Server) publicKeys(writer http.ResponseWriter, _ *http.Request) {
	respondJSON(writer, http.StatusOK, jose.JSONWebKeySet{Keys: []jose.JSONWebKey{server.key.Public()}})
}

func (server *Server) token(writer http.ResponseWriter, request *http.Request) {
	request.Body = http.MaxBytesReader(writer, request.Body, maxForm)

	if request.PostFormValue("client_id") != ClientID {
		respondError(writer, http.StatusUnauthorized, "invalid_client")
		return
	}

	switch request.PostFormValue("grant_type") {
	case grantCode:
		server.exchange(writer, request)
	case grantRefresh:
		server.refresh(writer, request)
	default:
		respondError(writer, http.StatusBadRequest, "unsupported_grant_type")
	}
}

func (server *Server) exchange(writer http.ResponseWriter, request *http.Request) {
	issued, found := server.takeCode(request.PostFormValue("code"))

	if !found || issued.redirect != request.PostFormValue("redirect_uri") || !provesChallenge(request.PostFormValue("code_verifier"), issued.challenge) {
		respondError(writer, http.StatusBadRequest, errInvalidGrant)
		return
	}

	ctx := request.Context()
	now := server.now()
	id, secret := rand.Text(), rand.Text()

	if err := server.queries.DeleteExpiredSessions(ctx, now.Unix()); err != nil {
		server.fail(writer, "token: sweep", err)
		return
	}

	err := server.queries.CreateSession(ctx, gen.CreateSessionParams{
		ID:        id,
		AccountID: issued.account,
		Secret:    digest(secret),
		Previous:  digest(secret),
		Expires:   now.Add(sessionLifetime).Unix(),
	})

	if err != nil {
		server.fail(writer, "token: session", err)
		return
	}

	server.respondTokens(writer, ctx, issued.account, issued.nonce, id+tokenSeparator+secret)
}

func (server *Server) refresh(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	session, used, ok := server.session(writer, ctx, request.PostFormValue("refresh_token"))

	if !ok {
		return
	}

	if server.now().Unix() > session.Expires {
		respondError(writer, http.StatusBadRequest, errInvalidGrant)
		return
	}

	secret := rand.Text()
	rotated, err := server.queries.RotateSession(ctx, gen.RotateSessionParams{
		ID:      session.ID,
		Current: session.Secret,
		Used:    used,
		Next:    digest(secret),
		Expires: server.now().Add(sessionLifetime).Unix(),
	})

	if err != nil {
		server.fail(writer, "token: rotate", err)
		return
	}

	if rotated == 0 {
		respondError(writer, http.StatusConflict, "temporarily_unavailable")
		return
	}

	server.respondTokens(writer, ctx, session.AccountID, "", session.ID+tokenSeparator+secret)
}

func (server *Server) session(writer http.ResponseWriter, ctx context.Context, token string) (gen.Session, []byte, bool) {
	id, secret, _ := strings.Cut(token, tokenSeparator)
	session, err := server.queries.Session(ctx, id)

	if errors.Is(err, sql.ErrNoRows) {
		respondError(writer, http.StatusBadRequest, errInvalidGrant)
		return gen.Session{}, nil, false
	}

	if err != nil {
		server.fail(writer, "token: find", err)
		return gen.Session{}, nil, false
	}

	used := digest(secret)

	if subtle.ConstantTimeCompare(used, session.Secret) == 1 || subtle.ConstantTimeCompare(used, session.Previous) == 1 {
		return session, used, true
	}

	server.log.Warn("token: an old refresh token was used again, closing its session")

	if err := server.queries.DeleteSession(ctx, session.ID); err != nil {
		server.fail(writer, "token: close", err)
		return gen.Session{}, nil, false
	}

	respondError(writer, http.StatusBadRequest, errInvalidGrant)
	return gen.Session{}, nil, false
}

func (server *Server) revoke(writer http.ResponseWriter, request *http.Request) {
	request.Body = http.MaxBytesReader(writer, request.Body, maxForm)
	id, secret, _ := strings.Cut(request.PostFormValue("token"), tokenSeparator)
	session, err := server.queries.Session(request.Context(), id)

	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		server.fail(writer, "token: find", err)
		return
	}

	used := digest(secret)
	mine := err == nil && (subtle.ConstantTimeCompare(used, session.Secret) == 1 || subtle.ConstantTimeCompare(used, session.Previous) == 1)

	if !mine {
		writer.WriteHeader(http.StatusOK)
		return
	}

	if err := server.queries.DeleteSession(request.Context(), session.ID); err != nil {
		server.fail(writer, "token: revoke", err)
		return
	}

	writer.WriteHeader(http.StatusOK)
}

func (server *Server) respondTokens(writer http.ResponseWriter, ctx context.Context, accountID, nonce, refresh string) {
	account, err := server.queries.AccountByID(ctx, accountID)

	if errors.Is(err, sql.ErrNoRows) {
		respondError(writer, http.StatusBadRequest, errInvalidGrant)
		return
	}

	if err != nil {
		server.fail(writer, "token: account", err)
		return
	}

	signed, err := server.sign(account, nonce)

	if err != nil {
		server.fail(writer, "token: sign", err)
		return
	}

	respondJSON(writer, http.StatusOK, tokenResponse{
		AccessToken:  signed,
		TokenType:    strings.TrimSpace(bearerPrefix),
		ExpiresIn:    int64(server.config.TokenLifetime / time.Second),
		RefreshToken: refresh,
		IDToken:      signed,
	})
}

func (server *Server) sign(account gen.Account, nonce string) (string, error) {
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.ES256, Key: server.key}, (&jose.SignerOptions{}).WithType("JWT"))

	if err != nil {
		return "", err
	}

	now := server.now()

	return jwt.Signed(signer).Claims(jwt.Claims{
		Issuer:   server.config.URL,
		Subject:  account.ID,
		Audience: jwt.Audience{ClientID},
		IssuedAt: jwt.NewNumericDate(now),
		Expiry:   jwt.NewNumericDate(now.Add(server.config.TokenLifetime)),
	}).Claims(identity{Name: account.Username, Username: account.Username, Nonce: nonce}).Serialize()
}

func provesChallenge(verifier, challenge string) bool {
	sum := sha256.Sum256([]byte(verifier))
	return subtle.ConstantTimeCompare([]byte(base64.RawURLEncoding.EncodeToString(sum[:])), []byte(challenge)) == 1
}

func digest(secret string) []byte {
	sum := sha256.Sum256([]byte(secret))
	return sum[:]
}
