package main

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/windgatesh/windgate/internal/core/plugin"
	"github.com/windgatesh/windgate/internal/core/update"
)

const (
	summaryVariable = "GITHUB_STEP_SUMMARY"
	errorPrefix     = "plugin: "
)

var closeLook = []string{plugin.PermissionRun, plugin.PermissionWrite}

var (
	markdown   = strings.NewReplacer("\\", "\\\\", "`", "\\`", "*", "\\*", "_", "\\_", "[", "\\[", "]", "\\]", "<", "&lt;", ">", "&gt;", "|", "\\|", "@", "@\u200b", "\n", " ", "\r", " ")
	annotation = strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A")
)

type finding struct {
	id      string
	problem string
}

type report struct {
	changes  []string
	findings []finding
}

func review(before, after string) error {
	result, err := compare(before, after)

	if err != nil {
		return err
	}

	fmt.Print(result.text())

	if err := result.publish(os.Getenv(summaryVariable), filepath.Base(after)); err != nil {
		return err
	}

	if len(result.findings) > 0 {
		return errors.New("there are problems to fix")
	}

	return nil
}

func compare(before, after string) (report, error) {
	var result report
	old, _, err := readAll(before)

	if err != nil {
		return result, err
	}

	current, findings, err := readAll(after)

	if err != nil {
		return result, err
	}

	result.findings = findings

	if _, err := readWithdrawn(after); err != nil {
		result.findings = append(result.findings, finding{problem: plain(err)})
	}

	for _, id := range slices.Sorted(maps.Keys(current)) {
		pack := current[id]
		previous, known := old[id]

		if known && maps.EqualFunc(previous.Files, pack.Files, bytes.Equal) {
			continue
		}

		if known && !update.Newer(pack.Manifest.Version, previous.Manifest.Version) {
			result.findings = append(result.findings, finding{id: id, problem: "it changed, so its version must be higher than " + previous.Manifest.Version})
		}

		if strings.TrimSpace(pack.Readme()) == "" {
			result.findings = append(result.findings, finding{id: id, problem: "it needs a README.md that says what it does and how to use it"})
		}

		result.changes = append(result.changes, describe(pack.Manifest, previous.Manifest, known))
	}

	for _, id := range slices.Sorted(maps.Keys(old)) {
		_, err := os.Stat(filepath.Join(after, id))

		if errors.Is(err, os.ErrNotExist) {
			result.changes = append(result.changes, "### "+markdown.Replace(old[id].Manifest.Name)+"\nRemoved\n")
		}
	}

	return result, nil
}

func describe(manifest, previous plugin.Manifest, known bool) string {
	var text strings.Builder
	state := "New, " + manifest.Version

	if known {
		state = previous.Version + " → " + manifest.Version
	}

	fmt.Fprintf(&text, "### %s\n%s, by %s\n\n%s\n", markdown.Replace(manifest.Name), state, markdown.Replace(manifest.Author), markdown.Replace(manifest.Description))

	if known && manifest.Author != previous.Author {
		fmt.Fprintf(&text, "\n**The author changed.** It was %s.\n", markdown.Replace(previous.Author))
	}

	access := manifest.Access()

	if manifest.Main == "" {
		text.WriteString("\nIt has no code.\n")
		return text.String()
	}

	if len(access.Permissions) == 0 {
		text.WriteString("\nIt asks for no permissions.\n")
		return text.String()
	}

	text.WriteString("\nIt can:\n")

	for _, line := range access.Describe() {
		mark := ""

		if known && !slices.Contains(previous.Access().Describe(), line) {
			mark = " **(new)**"
		}

		fmt.Fprintf(&text, "- %s%s\n", markdown.Replace(line), mark)
	}

	if slices.ContainsFunc(closeLook, func(permission string) bool { return slices.Contains(access.Permissions, permission) }) {
		text.WriteString("\n**Read its code with care.** It can act on servers.\n")
	}

	return text.String()
}

func (result report) text() string {
	var text strings.Builder

	if len(result.findings) > 0 {
		text.WriteString("## To fix\n")
	}

	for _, problem := range result.findings {
		where := ""

		if problem.id != "" {
			where = "**" + markdown.Replace(problem.id) + "**: "
		}

		fmt.Fprintf(&text, "- %s%s\n", where, markdown.Replace(problem.problem))
	}

	if len(result.changes) == 0 {
		text.WriteString("\nNo plugin changed.\n")
		return text.String()
	}

	text.WriteString("\n## Plugins in this pull request\n" + strings.Join(result.changes, "\n"))
	return text.String()
}

func (result report) publish(summary, folder string) error {
	if summary == "" {
		return nil
	}

	for _, problem := range result.findings {
		file := plugin.WithdrawnFile

		if plugin.ValidID(problem.id) {
			file = folder + "/" + problem.id + "/" + plugin.ManifestFile
		}

		fmt.Printf("::error file=%s::%s\n", file, annotation.Replace(problem.problem))
	}

	file, err := os.OpenFile(summary, os.O_APPEND|os.O_CREATE|os.O_WRONLY, filePerm)

	if err != nil {
		return err
	}

	_, err = file.WriteString(result.text())
	return errors.Join(err, file.Close())
}

func readAll(folder string) (map[string]plugin.Package, []finding, error) {
	entries, err := os.ReadDir(folder)

	if err != nil {
		return nil, nil, err
	}

	packs := map[string]plugin.Package{}
	var findings []finding

	for _, entry := range entries {
		if !entry.IsDir() {
			findings = append(findings, finding{id: entry.Name(), problem: "only folders go here"})
			continue
		}

		read, err := readFolder(filepath.Join(folder, entry.Name()))

		if err != nil {
			findings = append(findings, finding{id: entry.Name(), problem: plain(err)})
			continue
		}

		packs[entry.Name()] = read
	}

	return packs, findings, nil
}

func readWithdrawn(folder string) ([]plugin.Withdrawal, error) {
	data, err := os.ReadFile(filepath.Join(folder, "..", plugin.WithdrawnFile))

	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}

	if err != nil {
		return nil, err
	}

	return plugin.ParseWithdrawals(data)
}

func plain(err error) string {
	return strings.TrimPrefix(err.Error(), errorPrefix)
}
