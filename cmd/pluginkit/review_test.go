package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writePlugin(t *testing.T, root, id, version, code, extra string) {
	t.Helper()
	folder := filepath.Join(root, "plugins", id)

	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}

	manifest := `{"id":"` + id + `","name":"` + id + `","version":"` + version + `","api":1,"description":"Test","author":"Ana <b>","main":"main.lua"` + extra + `}`

	for name, text := range map[string]string{"plugin.json": manifest, "main.lua": code, "README.md": "# " + id} {
		if err := os.WriteFile(filepath.Join(folder, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestReviewAsksForANewVersion(t *testing.T) {
	before, after := t.TempDir(), t.TempDir()

	writePlugin(t, before, "same", "1.0.0", "print(1)", "")
	writePlugin(t, after, "same", "1.0.0", "print(1)", "")
	writePlugin(t, before, "forgot", "1.0.0", "print(1)", "")
	writePlugin(t, after, "forgot", "1.0.0", "print(2)", "")
	writePlugin(t, before, "raised", "1.0.0", "print(1)", "")
	writePlugin(t, after, "raised", "1.1.0", "print(2)", `,"permissions":["run"]`)
	writePlugin(t, before, "gone", "1.0.0", "print(1)", "")
	result, err := compare(filepath.Join(before, "plugins"), filepath.Join(after, "plugins"))

	if err != nil {
		t.Fatal(err)
	}

	if len(result.findings) != 1 || result.findings[0].id != "forgot" {
		t.Errorf("got %+v, want only forgot", result.findings)
	}

	text := result.text()

	for _, want := range []string{"1.0.0 → 1.1.0", "**(new)**", "Read its code with care", "Removed", "Ana &lt;b&gt;"} {
		if !strings.Contains(text, want) {
			t.Errorf("%q is missing in %s", want, text)
		}
	}

	if strings.Contains(text, "### same") {
		t.Errorf("a plugin without changes is listed in %s", text)
	}
}

func TestReviewAsksForAReadme(t *testing.T) {
	before, after := t.TempDir(), t.TempDir()

	for root, version := range map[string]string{before: "1.0.0", after: "1.1.0"} {
		for _, id := range []string{"old-one", "changed"} {
			if id == "old-one" {
				version = "1.0.0"
			}

			writePlugin(t, root, id, version, "", "")

			if err := os.Remove(filepath.Join(root, "plugins", id, "README.md")); err != nil {
				t.Fatal(err)
			}
		}
	}

	writePlugin(t, after, "raised", "1.0.0", "", "")
	os.WriteFile(filepath.Join(after, "plugins", "changed", "main.lua"), []byte("print(2)"), 0o600)
	result, err := compare(filepath.Join(before, "plugins"), filepath.Join(after, "plugins"))

	if err != nil {
		t.Fatal(err)
	}

	if len(result.findings) != 2 {
		t.Errorf("got %+v, want the version and the README of changed", result.findings)
	}

	for _, found := range result.findings {
		if found.id != "changed" {
			t.Errorf("got a problem in %s", found.id)
		}
	}
}

func TestReviewReportsEveryProblem(t *testing.T) {
	before, after := t.TempDir(), t.TempDir()
	summary := filepath.Join(t.TempDir(), "summary.md")
	t.Setenv(summaryVariable, summary)

	if err := os.MkdirAll(filepath.Join(before, "plugins"), 0o700); err != nil {
		t.Fatal(err)
	}

	writePlugin(t, after, "first-one", "1", "", "")
	writePlugin(t, after, "second-one", "1.0.0", "", `,"permissions":["everything"]`)

	if err := os.WriteFile(filepath.Join(after, "withdrawn.json"), []byte(`[{"id":"bad-one"}]`), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := review(filepath.Join(before, "plugins"), filepath.Join(after, "plugins")); err == nil {
		t.Fatal("got no error, want one")
	}

	data, err := os.ReadFile(summary)

	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{"first-one", "second-one", "bad-one"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("%q is missing in %s", want, data)
		}
	}
}
