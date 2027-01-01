package sso

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/windgatesh/windgate/internal/core/signin"
	"github.com/windgatesh/windgate/internal/core/vault"
)

const (
	Kind           = "sso"
	requestTimeout = 30 * time.Second
	scopeProfile   = "profile"
	scopeEmail     = "email"
	paramDevice    = "device_name"
	paramSystem    = "device_system"
	paramVersion   = "device_version"
)

var (
	ErrNoRefresh  = errors.New("sso: the provider didn't allow staying signed in")
	ErrNoIdentity = errors.New("sso: the provider didn't say who signed in")
	errOther      = errors.New("sso: the provider answered for someone else")
)

type Provider struct {
	Name     string `json:"name"`
	Issuer   string `json:"issuer"`
	ClientID string `json:"clientId"`
	Mode     string `json:"mode,omitempty"`
	Company  string `json:"company,omitempty"`
}

type Device struct {
	Name    string
	System  string
	Version string
}

type Token struct {
	ID      string
	Refresh string
	Expires time.Time
}

type connection struct {
	verifier *oidc.IDTokenVerifier
	config   oauth2.Config
	revoke   string
}

type claims struct {
	Name     string `json:"name"`
	Username string `json:"preferred_username"`
	Email    string `json:"email"`
}

func withClient(ctx context.Context) context.Context {
	return oidc.ClientContext(ctx, &http.Client{Timeout: requestTimeout})
}

func connect(ctx context.Context, issuer, clientID string) (connection, error) {
	if _, err := CleanAddress(issuer); err != nil {
		return connection{}, err
	}

	provider, err := oidc.NewProvider(ctx, issuer)

	if err != nil {
		return connection{}, fmt.Errorf("sso: provider: %w", err)
	}

	var extra struct {
		Revoke string   `json:"revocation_endpoint"`
		Scopes []string `json:"scopes_supported"`
	}

	if err := provider.Claims(&extra); err != nil {
		return connection{}, fmt.Errorf("sso: provider: %w", err)
	}

	scopes := []string{oidc.ScopeOpenID}

	for _, scope := range []string{scopeProfile, scopeEmail, oidc.ScopeOfflineAccess} {
		if slices.Contains(extra.Scopes, scope) {
			scopes = append(scopes, scope)
		}
	}

	endpoint := provider.Endpoint()
	endpoint.AuthStyle = oauth2.AuthStyleInParams

	return connection{
		verifier: provider.Verifier(&oidc.Config{ClientID: clientID}),
		config:   oauth2.Config{ClientID: clientID, Endpoint: endpoint, Scopes: scopes},
		revoke:   extra.Revoke,
	}, nil
}

func SignIn(ctx context.Context, server string, provider Provider, device Device, browser signin.Browser) (vault.Account, error) {
	ctx = withClient(ctx)
	conn, err := connect(ctx, provider.Issuer, provider.ClientID)

	if err != nil {
		return vault.Account{}, err
	}

	state, nonce := signin.NewState(), signin.NewState()
	receiver, err := browser.Listen(state)

	if err != nil {
		return vault.Account{}, err
	}

	defer receiver.Close()
	conn.config.RedirectURL = receiver.Address()
	verifier := oauth2.GenerateVerifier()
	browser.Open(conn.config.AuthCodeURL(state, oidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier)))
	answer, err := receiver.Wait(ctx)

	if err != nil {
		return vault.Account{}, err
	}

	code, err := signin.Code(answer)

	if err != nil {
		return vault.Account{}, err
	}

	if answered := answer.Get("iss"); answered != "" && answered != provider.Issuer {
		return vault.Account{}, errOther
	}

	options := append(device.describe(server, provider), oauth2.VerifierOption(verifier))
	token, err := conn.config.Exchange(ctx, code, options...)

	if err != nil {
		return vault.Account{}, fmt.Errorf("sso: exchange: %w", err)
	}

	if token.RefreshToken == "" {
		return vault.Account{}, ErrNoRefresh
	}

	identity, _, err := conn.identity(ctx, token)

	if err != nil {
		return vault.Account{}, err
	}

	if identity.Nonce != nonce {
		return vault.Account{}, errOther
	}

	var person claims

	if err := identity.Claims(&person); err != nil {
		return vault.Account{}, fmt.Errorf("sso: profile: %w", err)
	}

	return vault.Account{
		Provider: Kind,
		Name:     firstOf(person.Name, person.Username, person.Email, identity.Subject),
		Email:    person.Email,
		Refresh:  token.RefreshToken,
		Server:   server,
		Issuer:   provider.Issuer,
		ClientID: provider.ClientID,
		Subject:  identity.Subject,
		Mode:     provider.Mode,
		Company:  provider.Company,
	}, nil
}

func (device Device) describe(server string, provider Provider) []oauth2.AuthCodeOption {
	if HostOf(provider.Issuer) != HostOf(server) {
		return nil
	}

	return []oauth2.AuthCodeOption{
		oauth2.SetAuthURLParam(paramDevice, device.Name),
		oauth2.SetAuthURLParam(paramSystem, device.System),
		oauth2.SetAuthURLParam(paramVersion, device.Version),
	}
}

func Refresh(ctx context.Context, account vault.Account) (Token, error) {
	ctx = withClient(ctx)
	conn, err := connect(ctx, account.Issuer, account.ClientID)

	if err != nil {
		return Token{}, err
	}

	token, err := conn.config.TokenSource(ctx, &oauth2.Token{RefreshToken: account.Refresh}).Token()

	if err != nil {
		return Token{}, fmt.Errorf("sso: refresh: %w", err)
	}

	identity, raw, err := conn.identity(ctx, token)

	if err != nil {
		return Token{}, err
	}

	if identity.Subject != account.Subject {
		return Token{}, errOther
	}

	return Token{ID: raw, Refresh: token.RefreshToken, Expires: identity.Expiry}, nil
}

func Revoke(ctx context.Context, account vault.Account) error {
	ctx = withClient(ctx)
	conn, err := connect(ctx, account.Issuer, account.ClientID)

	if err != nil || conn.revoke == "" {
		return err
	}

	form := url.Values{"token": {account.Refresh}, "token_type_hint": {"refresh_token"}, "client_id": {account.ClientID}}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, conn.revoke, strings.NewReader(form.Encode()))

	if err != nil {
		return err
	}

	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := (&http.Client{Timeout: requestTimeout}).Do(request)

	if err != nil {
		return fmt.Errorf("sso: revoke: %w", err)
	}

	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("sso: revoke: %s", response.Status)
	}

	return nil
}

func (connection connection) identity(ctx context.Context, token *oauth2.Token) (*oidc.IDToken, string, error) {
	raw, sent := token.Extra("id_token").(string)

	if !sent {
		return nil, "", ErrNoIdentity
	}

	identity, err := connection.verifier.Verify(ctx, raw)

	if err != nil {
		return nil, "", fmt.Errorf("sso: identity: %w", err)
	}

	return identity, raw, nil
}

func firstOf(names ...string) string {
	for _, name := range names {
		if name != "" {
			return name
		}
	}

	return ""
}
