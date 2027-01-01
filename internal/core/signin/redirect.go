package signin

import (
	"context"
	"net/url"
	"sync"
)

const (
	AppScheme   = "com.windgatesh.windgate"
	AppRedirect = AppScheme + ":/signin"
)

type Redirects struct {
	mu      sync.Mutex
	state   string
	answers chan url.Values
}

type redirect struct {
	owner   *Redirects
	answers chan url.Values
}

func (redirects *Redirects) Listen(state string) (Receiver, error) {
	redirects.mu.Lock()
	defer redirects.mu.Unlock()

	redirects.state, redirects.answers = state, make(chan url.Values, 1)
	return &redirect{owner: redirects, answers: redirects.answers}, nil
}

func (redirects *Redirects) Deliver(link *url.URL) bool {
	redirects.mu.Lock()
	defer redirects.mu.Unlock()

	answer := link.Query()

	if link.Scheme != AppScheme || redirects.answers == nil || !Matches(answer, redirects.state) {
		return false
	}

	select {
	case redirects.answers <- answer:
	default:
	}

	return true
}

func (redirect *redirect) Address() string {
	return AppRedirect
}

func (redirect *redirect) Wait(ctx context.Context) (url.Values, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case answer := <-redirect.answers:
		return answer, nil
	}
}

func (redirect *redirect) Close() error {
	redirect.owner.mu.Lock()
	defer redirect.owner.mu.Unlock()

	if redirect.owner.answers == redirect.answers {
		redirect.owner.state, redirect.owner.answers = "", nil
	}

	return nil
}
