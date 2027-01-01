package signin

import (
	"context"
	"net/url"
	"testing"
	"time"
)

func deliver(t *testing.T, redirects *Redirects, raw string) bool {
	t.Helper()
	link, err := url.Parse(raw)

	if err != nil {
		t.Fatal(err)
	}

	return redirects.Deliver(link)
}

func TestRedirectsOnlyAcceptTheAnswerTheyWaitFor(t *testing.T) {
	var redirects Redirects

	if deliver(t, &redirects, AppRedirect+"?code=early&state=") {
		t.Fatal("an answer nobody waits for must be ignored")
	}

	receiver, err := redirects.Listen("expected")

	if err != nil {
		t.Fatal(err)
	}

	for _, link := range []string{AppRedirect + "?code=x&state=other", "https://example.com/signin?code=x&state=expected"} {
		if deliver(t, &redirects, link) {
			t.Fatalf("%s must be ignored", link)
		}
	}

	if !deliver(t, &redirects, AppRedirect+"?code=right&state=expected") {
		t.Fatal("the expected answer was ignored")
	}

	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	answer, err := receiver.Wait(ctx)

	if err != nil || answer.Get("code") != "right" {
		t.Fatalf("got %v, %v, want the right code", answer, err)
	}

	receiver.Close()

	if deliver(t, &redirects, AppRedirect+"?code=late&state=expected") {
		t.Fatal("an answer after closing must be ignored")
	}
}
