package desktop

import (
	"slices"

	"gioui.org/io/event"

	"github.com/windgatesh/windgate/internal/core/placeholder"
	"github.com/windgatesh/windgate/internal/core/plugin"
	"github.com/windgatesh/windgate/internal/core/vault"
	"github.com/windgatesh/windgate/internal/desktop/snippets"
)

type snippetKeys struct {
	rev      uint64
	plugins  uint64
	built    bool
	filters  []event.Filter
	bindings map[string]vault.Snippet
	triggers map[string]vault.Snippet
	commands map[string]plugin.Command
}

func (app *App) snippetKeys() *snippetKeys {
	snippetKeys := &app.snipKeys
	rev, plugins := app.vault.Revision(), app.plugged.revision.Load()

	if snippetKeys.built && snippetKeys.rev == rev && snippetKeys.plugins == plugins {
		return snippetKeys
	}

	snippetKeys.rev, snippetKeys.plugins, snippetKeys.built = rev, plugins, true
	snippetKeys.filters = slices.Clone(shortcuts)
	snippetKeys.bindings = map[string]vault.Snippet{}
	snippetKeys.triggers = map[string]vault.Snippet{}
	snippetKeys.commands = map[string]plugin.Command{}

	if app.vault.Locked() {
		return snippetKeys
	}

	for _, snippet := range app.vault.Snapshot().Snippets {
		if snippet.Trigger != "" {
			snippetKeys.triggers[snippet.Trigger] = snippet
		}

		if snippet.Shortcut == "" {
			continue
		}

		binding, err := snippets.ParseShortcut(snippet.Shortcut)

		if err != nil {
			continue
		}

		snippetKeys.bindings[binding.String()] = snippet
		snippetKeys.filters = append(snippetKeys.filters, binding.Filter())
	}

	for _, command := range app.plugged.manager.Commands() {
		binding, err := snippets.ParseShortcut(command.Shortcut)

		if err != nil {
			continue
		}

		if _, taken := snippetKeys.commands[binding.String()]; taken {
			continue
		}

		snippetKeys.commands[binding.String()] = command
		snippetKeys.filters = append(snippetKeys.filters, binding.Filter())
	}

	return snippetKeys
}

func (app *App) runSnippetKey(name string) bool {
	if snippet, ok := app.snippetKeys().bindings[name]; ok {
		app.RunSnippet(snippet, false)
		return true
	}

	command, ok := app.snippetKeys().commands[name]

	if ok {
		app.runPluginCommand(command, app.ws.activePane())
	}

	return ok
}

func (app *App) expandTrigger(pane *Pane, word string) (string, bool) {
	snippet, ok := app.snippetKeys().triggers[word]

	if !ok {
		return "", false
	}

	if len(placeholder.Asks(snippet.Command)) == 0 {
		return terminalText(placeholder.Fill(snippet.Command, app.paneValues(pane), nil)), true
	}

	app.withAnswers(snippet, func(answers map[string]string) {
		pane.view.SendText(terminalText(placeholder.Fill(snippet.Command, app.paneValues(pane), answers)))
		pane.view.Focus()
	})
	return "", true
}
