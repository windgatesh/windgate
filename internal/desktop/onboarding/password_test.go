package onboarding

import (
	"testing"
	"time"
)

func TestPasswordIsAskedTwice(t *testing.T) {
	const chosen = "correcthorse"
	var password password
	password.start(false)
	now := time.Now()

	for _, step := range []struct {
		typed, ask string
		ok         bool
	}{
		{"short", askFirst, false},
		{chosen, askAgain, false},
		{"wronghorse", askWrong, false},
		{chosen, askAgain, false},
		{chosen, askAgain, true},
	} {
		password.line.editor.SetText(step.typed)
		got, ok := password.confirm(now)

		if ok != step.ok || password.ask != step.ask {
			t.Fatalf("after %q got %v and %q, want %v and %q", step.typed, ok, password.ask, step.ok, step.ask)
		}

		if ok && got != chosen {
			t.Fatalf("got %q, want %q", got, chosen)
		}
	}
}

func TestRequiredPasswordCannotBeSkipped(t *testing.T) {
	var intro Intro
	intro.password.start(true)
	intro.pickLock(time.Now(), withoutPassword)

	if intro.password.wheel.at != withPassword {
		t.Fatal("the password was skipped")
	}
}
