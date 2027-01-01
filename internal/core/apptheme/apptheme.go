package apptheme

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/windgatesh/windgate/internal/core/termscheme"
)

const (
	typeDark  = "dark"
	typeLight = "light"

	mutedShare = 0.62
	faintShare = 0.38
	darkBelow  = 0.5
	maxName    = 40

	slotRed    = 9
	slotGreen  = 10
	slotYellow = 11
)

var (
	ErrFormat = errors.New("apptheme: the file isn't a Windgate or VS Code theme")
	ErrColor  = errors.New("apptheme: a color isn't valid")
	ErrName   = errors.New("apptheme: the theme needs a name of up to 40 characters")
)

var ansiNames = [16]string{
	"black", "red", "green", "yellow", "blue", "magenta", "cyan", "white",
	"brightBlack", "brightRed", "brightGreen", "brightYellow", "brightBlue", "brightMagenta", "brightCyan", "brightWhite",
}

var DarkANSI = [16]uint32{
	0x1c1c1c, 0xf0605a, 0x8fd16a, 0xf2c45c,
	0x5fa8f5, 0xc58af0, 0x4fd1c5, 0xc8c8c8,
	0x5a5a5a, 0xff8a84, 0xaee68f, 0xffd98a,
	0x8cc2ff, 0xdbb0ff, 0x7fe6da, 0xf4f4f4,
}

var LightANSI = [16]uint32{
	0x1f1f1f, 0xc8352f, 0x3d8a26, 0x9a6a00,
	0x2563c9, 0x8a3fc4, 0x14857a, 0x8a8a8a,
	0x5c5c5c, 0xe0483f, 0x4ea332, 0xb88200,
	0x3b7be0, 0xa45ad9, 0x1f9e91, 0xa3a3a3,
}

type Theme struct {
	Name    string
	Dark    bool
	Window  uint32
	Content uint32
	Text    uint32
	Muted   uint32
	Faint   uint32
	Accent  uint32
	Success uint32
	Warning uint32
	Danger  uint32
	ANSI    [16]uint32
}

type file struct {
	Name     string            `json:"name"`
	Type     string            `json:"type,omitempty"`
	Include  string            `json:"include,omitempty"`
	Colors   map[string]string `json:"colors"`
	Terminal map[string]string `json:"terminal,omitempty"`
}

func Parse(fallback string, data []byte) (Theme, error) {
	return ParseWith(fallback, data, nil)
}

func ParseWith(fallback string, data []byte, include func(name string) ([]byte, error)) (Theme, error) {
	parsed, err := decode(data)

	if err != nil {
		return Theme{}, err
	}

	if strings.TrimSpace(parsed.Name) == "" {
		parsed.Name = fallback
	}

	parsed.Name = strings.TrimSpace(parsed.Name)

	if parsed.Name == "" || len([]rune(parsed.Name)) > maxName {
		return Theme{}, ErrName
	}

	if parsed.vscode() || parsed.Include != "" {
		return parsed.fromVSCode(include)
	}

	return parsed.native()
}

func decode(data []byte) (file, error) {
	var raw struct {
		Name     string         `json:"name"`
		Type     string         `json:"type"`
		Include  string         `json:"include"`
		Colors   map[string]any `json:"colors"`
		Terminal map[string]any `json:"terminal"`
	}

	if err := json.Unmarshal(PlainJSON(data), &raw); err != nil {
		return file{}, ErrFormat
	}

	parsed := file{Name: raw.Name, Type: raw.Type, Include: raw.Include, Colors: texts(raw.Colors), Terminal: texts(raw.Terminal)}

	if len(parsed.Colors) == 0 && parsed.Include == "" {
		return file{}, ErrFormat
	}

	return parsed, nil
}

func texts(values map[string]any) map[string]string {
	out := make(map[string]string, len(values))

	for key, value := range values {
		if text, ok := value.(string); ok {
			out[key] = text
		}
	}

	return out
}

func (parsed file) native() (Theme, error) {
	theme := Theme{Name: parsed.Name}

	required := []struct {
		key    string
		target *uint32
	}{
		{"window", &theme.Window},
		{"content", &theme.Content},
		{"text", &theme.Text},
	}

	for _, color := range required {
		value, err := termscheme.ParseColor(parsed.Colors[color.key])

		if err != nil {
			return Theme{}, fmt.Errorf("%w: %s", ErrColor, color.key)
		}

		*color.target = value
	}

	theme.Dark = darkType(parsed.Type, theme.Content)
	theme.ANSI = defaultANSI(theme.Dark)

	for slot, name := range ansiNames {
		text, ok := parsed.Terminal[name]

		if !ok {
			continue
		}

		value, err := termscheme.ParseColor(text)

		if err != nil {
			return Theme{}, fmt.Errorf("%w: terminal.%s", ErrColor, name)
		}

		theme.ANSI[slot] = value
	}

	theme.derive()

	optional := []struct {
		key    string
		target *uint32
	}{
		{"muted", &theme.Muted},
		{"faint", &theme.Faint},
		{"accent", &theme.Accent},
		{"success", &theme.Success},
		{"warning", &theme.Warning},
		{"danger", &theme.Danger},
	}

	for _, color := range optional {
		text, ok := parsed.Colors[color.key]

		if !ok {
			continue
		}

		value, err := termscheme.ParseColor(text)

		if err != nil {
			return Theme{}, fmt.Errorf("%w: %s", ErrColor, color.key)
		}

		*color.target = value
	}

	return theme, nil
}

func (theme *Theme) derive() {
	theme.Muted = mix(theme.Window, theme.Text, mutedShare)
	theme.Faint = mix(theme.Window, theme.Text, faintShare)
	theme.Danger = theme.ANSI[slotRed]
	theme.Success = theme.ANSI[slotGreen]
	theme.Warning = theme.ANSI[slotYellow]
}

func (theme Theme) MarshalJSON() ([]byte, error) {
	out := file{Name: theme.Name, Type: typeLight, Terminal: map[string]string{}}

	if theme.Dark {
		out.Type = typeDark
	}

	out.Colors = map[string]string{
		"window":  termscheme.FormatColor(theme.Window),
		"content": termscheme.FormatColor(theme.Content),
		"text":    termscheme.FormatColor(theme.Text),
		"muted":   termscheme.FormatColor(theme.Muted),
		"faint":   termscheme.FormatColor(theme.Faint),
		"success": termscheme.FormatColor(theme.Success),
		"warning": termscheme.FormatColor(theme.Warning),
		"danger":  termscheme.FormatColor(theme.Danger),
	}

	if theme.Accent != 0 {
		out.Colors["accent"] = termscheme.FormatColor(theme.Accent)
	}

	for slot, name := range ansiNames {
		out.Terminal[name] = termscheme.FormatColor(theme.ANSI[slot])
	}

	return json.Marshal(out)
}

func (theme *Theme) UnmarshalJSON(data []byte) error {
	parsed, err := Parse("", data)

	if err != nil {
		return err
	}

	*theme = parsed
	return nil
}

func darkType(kind string, content uint32) bool {
	switch kind {
	case typeDark:
		return true
	case typeLight:
		return false
	}

	return luma(content) < darkBelow
}

func defaultANSI(dark bool) [16]uint32 {
	if dark {
		return DarkANSI
	}

	return LightANSI
}

func luma(color uint32) float32 {
	red, green, blue := channels(color)
	return (0.2126*red + 0.7152*green + 0.0722*blue) / 0xff
}

func channels(color uint32) (red, green, blue float32) {
	return float32(color >> 16 & 0xff), float32(color >> 8 & 0xff), float32(color & 0xff)
}

func mix(from, to uint32, share float32) uint32 {
	fromRed, fromGreen, fromBlue := channels(from)
	toRed, toGreen, toBlue := channels(to)
	blend := func(first, second float32) uint32 { return uint32(first + (second-first)*share + 0.5) }
	return blend(fromRed, toRed)<<16 | blend(fromGreen, toGreen)<<8 | blend(fromBlue, toBlue)
}
