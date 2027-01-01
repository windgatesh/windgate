package google

import (
	"context"
	"errors"
	"fmt"

	"golang.org/x/oauth2"

	"github.com/windgatesh/windgate/internal/core/signin"
)

const promptConsent = "consent"

var (
	ErrNotConfigured = errors.New("google: sign-in isn't set up in this build")
	ErrNoRefresh     = errors.New("google: google didn't grant offline access")
)

func SignIn(ctx context.Context, browser signin.Browser) (string, error) {
	if !Configured() {
		return "", ErrNotConfigured
	}

	state := signin.NewState()
	receiver, err := browser.Listen(state)

	if err != nil {
		return "", err
	}

	defer receiver.Close()
	cfg := config(receiver.Address())
	verifier := oauth2.GenerateVerifier()
	browser.Open(cfg.AuthCodeURL(state, oauth2.AccessTypeOffline, oauth2.SetAuthURLParam("prompt", promptConsent), oauth2.S256ChallengeOption(verifier)))
	answer, err := receiver.Wait(ctx)

	if err != nil {
		return "", err
	}

	code, err := signin.Code(answer)

	if err != nil {
		return "", err
	}

	token, err := cfg.Exchange(ctx, code, oauth2.VerifierOption(verifier))

	if err != nil {
		return "", fmt.Errorf("google: exchange: %w", err)
	}

	if token.RefreshToken == "" {
		return "", ErrNoRefresh
	}

	return token.RefreshToken, nil
}
