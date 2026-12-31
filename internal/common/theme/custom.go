package theme

import (
	"slices"
	"sync"

	"github.com/windgatesh/windgate/internal/core/apptheme"
	"github.com/windgatesh/windgate/internal/core/termscheme"
)

type Custom struct {
	ID string
	apptheme.Theme
}

type Choice struct {
	Name  string
	Label string
}

var plugged struct {
	mu         sync.RWMutex
	themes     []Custom
	schemes    []scheme
	generation int
}

func SetPluginThemes(themes []Custom) bool {
	plugged.mu.Lock()
	defer plugged.mu.Unlock()

	if slices.Equal(plugged.themes, themes) {
		return false
	}

	plugged.themes = slices.Clone(themes)
	plugged.generation++
	return true
}

func SetPluginSchemes(list []termscheme.Scheme) {
	converted := convertSchemes(list)
	plugged.mu.Lock()
	defer plugged.mu.Unlock()
	plugged.schemes = converted
}

func pluginSchemes() []scheme {
	plugged.mu.RLock()
	defer plugged.mu.RUnlock()
	return plugged.schemes
}

func Generation() int {
	plugged.mu.RLock()
	defer plugged.mu.RUnlock()
	return plugged.generation
}

func Choices() []Choice {
	choices := make([]Choice, 0, len(Names))

	for index, name := range Names {
		choices = append(choices, Choice{Name: name, Label: Labels[index]})
	}

	plugged.mu.RLock()
	defer plugged.mu.RUnlock()

	for _, custom := range plugged.themes {
		choices = append(choices, Choice{Name: custom.ID, Label: custom.Theme.Name})
	}

	return choices
}

func Known(name string) bool {
	_, ok := specFor(name)
	return ok
}

func Preview(look apptheme.Theme) *Theme {
	return build(specFrom(look.Name, look))
}

func specFor(name string) (spec, bool) {
	if known, ok := specs[name]; ok {
		return known, true
	}

	plugged.mu.RLock()
	defer plugged.mu.RUnlock()

	for _, custom := range plugged.themes {
		if custom.ID == name {
			return specFrom(custom.ID, custom.Theme), true
		}
	}

	return specs[Midnight], false
}

func specFrom(name string, look apptheme.Theme) spec {
	canvas, surface := look.Content, look.Window

	if !look.Dark {
		canvas, surface = look.Window, look.Content
	}

	return spec{
		name: name, dark: look.Dark, apart: true,
		canvas: canvas, surface: surface, raised: look.Window, popup: look.Window,
		text: look.Text, muted: look.Muted, faint: look.Faint,
		danger: look.Danger, accent: look.Accent, success: look.Success, warning: look.Warning,
		ansi: look.ANSI,
	}
}
