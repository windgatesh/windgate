package teamsync

import (
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/hpke"
	"crypto/sha256"
	"encoding/json"
	"fmt"

	"github.com/windgatesh/windgate/internal/core/secure"
	"github.com/windgatesh/windgate/internal/core/vault"
)

const (
	keySize      = 32
	personInfo   = "windgate-person/1"
	grantFormat  = "windgate-team-key/1/%s/%d"
	sharedFormat = "windgate-team/1/%s/%d"
)

type identity struct {
	private hpke.PrivateKey
	public  []byte
}

type shared struct {
	By   string     `json:"by"`
	Data vault.Data `json:"data"`
}

func newIdentity(secret []byte) (identity, error) {
	seed, err := hkdf.Key(sha256.New, secret, nil, personInfo, keySize)

	if err != nil {
		return identity{}, fmt.Errorf("teamsync: derive key: %w", err)
	}

	private, err := hpke.DHKEM(ecdh.X25519()).DeriveKeyPair(seed)

	if err != nil {
		return identity{}, fmt.Errorf("teamsync: derive key: %w", err)
	}

	return identity{private: private, public: private.PublicKey().Bytes()}, nil
}

func sealKey(key, public []byte, team string, epoch int64) ([]byte, error) {
	recipient, err := hpke.DHKEM(ecdh.X25519()).NewPublicKey(public)

	if err != nil {
		return nil, fmt.Errorf("teamsync: public key: %w", err)
	}

	return hpke.Seal(recipient, hpke.HKDFSHA256(), hpke.ChaCha20Poly1305(), fmt.Appendf(nil, grantFormat, team, epoch), key)
}

func (identity identity) openKey(sealed []byte, team string, epoch int64) ([]byte, error) {
	key, err := hpke.Open(identity.private, hpke.HKDFSHA256(), hpke.ChaCha20Poly1305(), fmt.Appendf(nil, grantFormat, team, epoch), sealed)

	if err != nil || len(key) != keySize {
		return nil, errLocked
	}

	return key, nil
}

func sealShared(key []byte, content shared, team string, epoch int64) ([]byte, error) {
	plain, err := json.Marshal(content)

	if err != nil {
		return nil, fmt.Errorf("teamsync: encode: %w", err)
	}

	defer secure.Wipe(plain)
	return secure.Seal(key, plain, fmt.Appendf(nil, sharedFormat, team, epoch))
}

func openShared(key, sealed []byte, team string, epoch int64) (shared, error) {
	plain, err := secure.Open(key, sealed, fmt.Appendf(nil, sharedFormat, team, epoch))

	if err != nil {
		return shared{}, errLocked
	}

	defer secure.Wipe(plain)
	var content shared

	if err := json.Unmarshal(plain, &content); err != nil {
		return shared{}, fmt.Errorf("teamsync: decode: %w", err)
	}

	return content, nil
}
