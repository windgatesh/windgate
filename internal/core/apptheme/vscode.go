package apptheme

import (
	"fmt"
	"maps"
	"strconv"
	"strings"

	"github.com/windgatesh/windgate/internal/core/termscheme"
)

const (
	vscodeEditor   = "editor.background"
	vscodeANSI     = "terminal.ansi"
	maxIncludes    = 5
	accentContrast = 2
	longAlphaHex   = 8
	shortAlphaHex  = 4
	opaque         = 0xff
)

var (
	vscodeWindow  = []string{"sideBar.background", "activityBar.background", "titleBar.activeBackground", vscodeEditor}
	vscodeText    = []string{"editor.foreground", "foreground"}
	vscodeAccent  = []string{"button.background", "activityBarBadge.background", "textLink.foreground", "focusBorder", "progressBar.background"}
	vscodeDanger  = []string{"errorForeground", "editorError.foreground"}
	vscodeWarning = []string{"editorWarning.foreground"}
)

func (parsed file) vscode() bool {
	return parsed.Colors[vscodeEditor] != ""
}

func (parsed file) fromVSCode(include func(name string) ([]byte, error)) (Theme, error) {
	colors, err := parsed.resolve(include, maxIncludes)

	if err != nil {
		return Theme{}, err
	}

	content, ok := blended(colors[vscodeEditor], 0)

	if !ok {
		return Theme{}, fmt.Errorf("%w: %s", ErrColor, vscodeEditor)
	}

	theme := Theme{Name: parsed.Name, Content: content, Dark: darkType(parsed.Type, content)}
	theme.Window = firstColor(colors, vscodeWindow, content, content)
	theme.ANSI = defaultANSI(theme.Dark)
	theme.Text = firstColor(colors, vscodeText, content, theme.ANSI[len(theme.ANSI)-1])

	if !theme.Dark {
		theme.Text = firstColor(colors, vscodeText, content, theme.ANSI[0])
	}

	for slot, name := range ansiNames {
		if value, ok := blended(colors[vscodeANSI+strings.ToUpper(name[:1])+name[1:]], content); ok {
			theme.ANSI[slot] = value
		}
	}

	theme.derive()
	theme.Danger = firstColor(colors, vscodeDanger, content, theme.Danger)
	theme.Warning = firstColor(colors, vscodeWarning, content, theme.Warning)

	for _, key := range vscodeAccent {
		value, ok := blended(colors[key], content)

		if ok && contrast(value, theme.Window) >= accentContrast && contrast(value, content) >= accentContrast {
			theme.Accent = value
			break
		}
	}

	return theme, nil
}

func (parsed file) resolve(include func(name string) ([]byte, error), depth int) (map[string]string, error) {
	if parsed.Include == "" {
		return parsed.Colors, nil
	}

	if include == nil || depth == 0 {
		return nil, ErrFormat
	}

	data, err := include(parsed.Include)

	if err != nil {
		return nil, fmt.Errorf("apptheme: include %s: %w", parsed.Include, err)
	}

	base, err := decode(data)

	if err != nil {
		return nil, err
	}

	colors, err := base.resolve(include, depth-1)

	if err != nil {
		return nil, err
	}

	merged := maps.Clone(colors)
	maps.Copy(merged, parsed.Colors)
	return merged, nil
}

func firstColor(colors map[string]string, keys []string, under, fallback uint32) uint32 {
	for _, key := range keys {
		if value, ok := blended(colors[key], under); ok {
			return value
		}
	}

	return fallback
}

func blended(text string, under uint32) (uint32, bool) {
	digits := strings.TrimPrefix(strings.TrimSpace(text), "#")
	alpha := uint64(opaque)

	if len(digits) == shortAlphaHex {
		digits = strings.Join([]string{digits[:1], digits[:1], digits[1:2], digits[1:2], digits[2:3], digits[2:3], digits[3:], digits[3:]}, "")
	}

	if len(digits) == longAlphaHex {
		parsed, err := strconv.ParseUint(digits[6:], 16, 8)

		if err != nil {
			return 0, false
		}

		digits, alpha = digits[:6], parsed
	}

	value, err := termscheme.ParseColor(digits)

	if err != nil {
		return 0, false
	}

	return mix(under, value, float32(alpha)/opaque), true
}

func contrast(first, second uint32) float32 {
	lighter, darker := luma(first), luma(second)

	if lighter < darker {
		lighter, darker = darker, lighter
	}

	return (lighter + 0.05) / (darker + 0.05)
}
