package syncserver

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"fmt"

	"github.com/go-jose/go-jose/v4"

	"github.com/windgatesh/windgate/internal/syncserver/db/gen"
)

const signingKeyName = "signing-key"

func loadSigningKey(ctx context.Context, queries *gen.Queries) (jose.JSONWebKey, error) {
	fresh, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)

	if err != nil {
		return jose.JSONWebKey{}, fmt.Errorf("keys: generate: %w", err)
	}

	encoded, err := x509.MarshalECPrivateKey(fresh)

	if err != nil {
		return jose.JSONWebKey{}, fmt.Errorf("keys: encode: %w", err)
	}

	if err := queries.CreateSecret(ctx, gen.CreateSecretParams{Name: signingKeyName, Value: encoded}); err != nil {
		return jose.JSONWebKey{}, fmt.Errorf("keys: save: %w", err)
	}

	stored, err := queries.Secret(ctx, signingKeyName)

	if err != nil {
		return jose.JSONWebKey{}, fmt.Errorf("keys: load: %w", err)
	}

	private, err := x509.ParseECPrivateKey(stored)

	if err != nil {
		return jose.JSONWebKey{}, fmt.Errorf("keys: decode: %w", err)
	}

	key := jose.JSONWebKey{Key: private, Algorithm: string(jose.ES256), Use: "sig"}
	thumbprint, err := key.Thumbprint(crypto.SHA256)

	if err != nil {
		return jose.JSONWebKey{}, fmt.Errorf("keys: thumbprint: %w", err)
	}

	key.KeyID = base64.RawURLEncoding.EncodeToString(thumbprint)
	return key, nil
}
