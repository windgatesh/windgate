package plugin

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/yuin/gopher-lua/parse"

	"github.com/windgatesh/windgate/internal/core/apptheme"
	"github.com/windgatesh/windgate/internal/core/termscheme"
)

const (
	MaxArchive   = 32 << 20
	maxUnpacked  = 8 << 20
	maxFiles     = 300
	maxScript    = 512 << 10
	maxReadme    = 128 << 10
	readmeFile   = "readme.md"
	zipExtension = ".zip"
	vsix         = ".vsix"
	jsonFile     = ".json"

	localVersion     = "1.0.0"
	localAuthor      = "You"
	localDescription = "Imported from "
	themeIDPrefix    = "theme-"
	vscodeIDPrefix   = "vscode-"
	themesFolder     = "themes"
	unnamed          = "theme"
	translated       = "%"
)

var (
	Extensions = []string{zipExtension, vsix, jsonFile}

	ErrPackage    = errors.New("plugin: the file isn't a Windgate plugin or a VS Code theme")
	ErrTooLarge   = errors.New("plugin: the file is too large")
	ErrNoThemes   = errors.New("plugin: the VS Code extension has no color themes")
	ErrUnsafeFile = errors.New("plugin: the file has names that aren't safe to unpack")
)

type Package struct {
	Manifest Manifest
	Files    map[string][]byte
}

func ReadPackage(name string, data []byte) (Package, error) {
	if len(data) > MaxArchive {
		return Package{}, ErrTooLarge
	}

	switch strings.ToLower(filepath.Ext(name)) {
	case jsonFile:
		return themePackage(strings.TrimSuffix(filepath.Base(name), filepath.Ext(name)), data)
	case vsix:
		files, err := unzip(data, vscodeFile)

		if err != nil {
			return Package{}, err
		}

		return vscodePackage(files)
	}

	files, err := unzip(data, nil)

	if err != nil {
		return Package{}, err
	}

	return NewPackage(rooted(files))
}

func NewPackage(files map[string][]byte) (Package, error) {
	data, ok := files[ManifestFile]

	if !ok {
		return Package{}, ErrPackage
	}

	manifest, err := ParseManifest(data)

	if err != nil {
		return Package{}, err
	}

	pack := Package{Manifest: manifest, Files: files}

	if err := pack.check(); err != nil {
		return Package{}, err
	}

	return pack, nil
}

func (pack Package) check() error {
	if _, err := pack.AppThemes(); err != nil {
		return err
	}

	if _, err := pack.TermSchemes(); err != nil {
		return err
	}

	if pack.Manifest.Main != "" && pack.Files[pack.Manifest.Main] == nil {
		return fmt.Errorf("plugin: %s is missing", pack.Manifest.Main)
	}

	for name, data := range pack.Files {
		if path.Ext(name) != luaExtension {
			continue
		}

		if len(data) > maxScript {
			return fmt.Errorf("%w: %s", ErrTooLarge, name)
		}

		if _, err := parse.Parse(bytes.NewReader(data), name); err != nil {
			return fmt.Errorf("plugin: %w", err)
		}
	}

	return nil
}

func (pack Package) read(name string) ([]byte, error) {
	data, ok := pack.Files[name]

	if !ok {
		return nil, fmt.Errorf("plugin: %s is missing", name)
	}

	return data, nil
}

type NamedTheme struct {
	ID string
	apptheme.Theme
}

func (pack Package) AppThemes() ([]NamedTheme, error) {
	return loadThemes(pack.Manifest, pack.read)
}

func (pack Package) TermSchemes() ([]termscheme.Scheme, error) {
	return loadSchemes(pack.Manifest, pack.read)
}

func loadThemes(manifest Manifest, read func(string) ([]byte, error)) ([]NamedTheme, error) {
	var themes []NamedTheme
	seen := map[string]struct{}{}

	for _, name := range manifest.Themes {
		data, err := read(name)

		if err != nil {
			return nil, err
		}

		stem := strings.TrimSuffix(path.Base(name), path.Ext(name))
		parsed, err := apptheme.ParseWith(stem, data, func(other string) ([]byte, error) {
			return read(path.Join(path.Dir(name), other))
		})

		if err != nil {
			return nil, fmt.Errorf("plugin: %s: %w", name, err)
		}

		id := manifest.ID + "/" + slug(stem)

		if _, taken := seen[id]; taken {
			return nil, fmt.Errorf("plugin: two themes are called %s", stem)
		}

		seen[id] = struct{}{}
		themes = append(themes, NamedTheme{ID: id, Theme: parsed})
	}

	return themes, nil
}

func loadSchemes(manifest Manifest, read func(string) ([]byte, error)) ([]termscheme.Scheme, error) {
	var schemes []termscheme.Scheme

	for _, name := range manifest.Schemes {
		data, err := read(name)

		if err != nil {
			return nil, err
		}

		parsed, err := termscheme.Parse(name, data)

		if err != nil {
			return nil, fmt.Errorf("plugin: %s: %w", name, err)
		}

		schemes = append(schemes, parsed...)
	}

	return schemes, nil
}

func unzip(data []byte, wanted func(name string) bool) (map[string][]byte, error) {
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))

	if err != nil {
		return nil, ErrPackage
	}

	files := map[string][]byte{}
	folded := map[string]struct{}{}
	room := int64(maxUnpacked)

	for _, entry := range reader.File {
		if entry.FileInfo().IsDir() || wanted != nil && !wanted(entry.Name) {
			continue
		}

		if !entry.Mode().IsRegular() || !safeName(entry.Name) {
			return nil, fmt.Errorf("%w: %q", ErrUnsafeFile, entry.Name)
		}

		if _, taken := folded[strings.ToLower(entry.Name)]; taken {
			return nil, fmt.Errorf("%w: %q", ErrUnsafeFile, entry.Name)
		}

		content, err := unpack(entry, room)

		if err != nil {
			return nil, err
		}

		room -= int64(len(content))
		folded[strings.ToLower(entry.Name)] = struct{}{}
		files[entry.Name] = content

		if len(files) > maxFiles {
			return nil, ErrTooLarge
		}
	}

	return files, nil
}

func safeName(name string) bool {
	if !validPath(name) {
		return false
	}

	for part := range strings.SplitSeq(strings.ToLower(name), "/") {
		stem, _, _ := strings.Cut(part, ".")

		if reservedDevices.MatchString(stem) || strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") {
			return false
		}
	}

	return true
}

func unpack(entry *zip.File, room int64) ([]byte, error) {
	content, err := entry.Open()

	if err != nil {
		return nil, ErrPackage
	}

	defer content.Close()
	data, err := io.ReadAll(io.LimitReader(content, room+1))

	if err != nil {
		return nil, ErrPackage
	}

	if int64(len(data)) > room {
		return nil, ErrTooLarge
	}

	return data, nil
}

func rooted(files map[string][]byte) map[string][]byte {
	if _, ok := files[ManifestFile]; ok {
		return files
	}

	root := ""

	for name := range files {
		first, _, nested := strings.Cut(name, "/")

		if !nested || root != "" && root != first {
			return files
		}

		root = first
	}

	out := make(map[string][]byte, len(files))

	for name, data := range files {
		out[strings.TrimPrefix(name, root+"/")] = data
	}

	return out
}

func themePackage(stem string, data []byte) (Package, error) {
	parsed, err := apptheme.Parse(clip(stem, maxNameLength), data)

	if err != nil {
		return Package{}, err
	}

	return convert(Manifest{
		ID:          clipID(themeIDPrefix + slug(parsed.Name)),
		Name:        parsed.Name,
		Version:     localVersion,
		Author:      localAuthor,
		Description: clip(localDescription+stem+jsonFile, maxDescriptionLength),
	}, []apptheme.Theme{parsed})
}

const (
	vscodeRoot     = "extension/"
	vscodeManifest = vscodeRoot + "package.json"
	vscodeLight    = "vs"
	vscodeHCLight  = "hc-light"
)

func vscodeFile(name string) bool {
	return strings.HasPrefix(name, vscodeRoot) && strings.EqualFold(path.Ext(name), jsonFile) && !strings.Contains(name, "/node_modules/")
}

type vscodeExtension struct {
	Name        string `json:"name"`
	Publisher   string `json:"publisher"`
	Version     string `json:"version"`
	DisplayName string `json:"displayName"`
	Description string `json:"description"`
	License     string `json:"license"`
	Contributes struct {
		Themes []struct {
			Label string `json:"label"`
			Base  string `json:"uiTheme"`
			Path  string `json:"path"`
		} `json:"themes"`
	} `json:"contributes"`
}

func vscodePackage(files map[string][]byte) (Package, error) {
	var extension vscodeExtension

	if err := json.Unmarshal(apptheme.PlainJSON(files[vscodeManifest]), &extension); err != nil {
		return Package{}, ErrPackage
	}

	read := func(name string) ([]byte, error) {
		data, ok := files[name]

		if !ok {
			return nil, fmt.Errorf("plugin: %s is missing", name)
		}

		return data, nil
	}

	var themes []apptheme.Theme

	for _, contributed := range extension.Contributes.Themes {
		name := path.Join(vscodeRoot, contributed.Path)
		data, err := read(name)

		if err != nil {
			continue
		}

		parsed, err := apptheme.ParseWith(unnamed, data, func(other string) ([]byte, error) {
			return read(path.Join(path.Dir(name), other))
		})

		if err != nil {
			continue
		}

		if label := cleanText(contributed.Label, maxNameLength); label != "" {
			parsed.Name = label
		}

		themes = append(themes, parsed)
	}

	if len(themes) == 0 {
		return Package{}, ErrNoThemes
	}

	return convert(Manifest{
		ID:          clipID(vscodeIDPrefix + slug(extension.Publisher+"-"+extension.Name)),
		Name:        firstText(maxNameLength, extension.DisplayName, extension.Name, unnamed),
		Version:     extension.Version,
		Author:      firstText(maxAuthorLength, extension.Publisher, localAuthor),
		License:     cleanText(extension.License, maxNameLength),
		Description: firstText(maxDescriptionLength, extension.Description, localDescription+"VS Code"),
	}, themes[:min(len(themes), maxThemes)])
}

func convert(manifest Manifest, themes []apptheme.Theme) (Package, error) {
	manifest.API = APIVersion
	files := map[string][]byte{}

	for index, parsed := range themes {
		data, err := json.MarshalIndent(parsed, "", "  ")

		if err != nil {
			return Package{}, fmt.Errorf("plugin: encode theme: %w", err)
		}

		name := path.Join(themesFolder, slug(parsed.Name)+jsonFile)

		if files[name] != nil {
			name = path.Join(themesFolder, fmt.Sprintf("%s-%d%s", slug(parsed.Name), index+1, jsonFile))
		}

		files[name] = data
		manifest.Themes = append(manifest.Themes, name)
	}

	data, err := json.MarshalIndent(manifest, "", "  ")

	if err != nil {
		return Package{}, fmt.Errorf("plugin: encode manifest: %w", err)
	}

	files[ManifestFile] = data
	return NewPackage(files)
}

func slug(text string) string {
	var out strings.Builder
	dash := false

	for _, letter := range strings.ToLower(text) {
		if letter >= 'a' && letter <= 'z' || letter >= '0' && letter <= '9' {
			if dash && out.Len() > 0 {
				out.WriteByte('-')
			}

			out.WriteRune(letter)
			dash = false
			continue
		}

		dash = true
	}

	if out.Len() == 0 {
		return unnamed
	}

	return out.String()
}

func clipID(id string) string {
	return strings.TrimRight(id[:min(len(id), maxIDLength)], "-")
}

func clip(text string, limit int) string {
	runes := []rune(text)
	return strings.TrimSpace(string(runes[:min(len(runes), limit)]))
}

func cleanText(text string, limit int) string {
	if strings.HasPrefix(text, translated) {
		return ""
	}

	return clip(strings.Join(strings.FieldsFunc(text, func(letter rune) bool { return letter <= ' ' }), " "), limit)
}

func firstText(limit int, choices ...string) string {
	for _, choice := range choices {
		if text := cleanText(choice, limit); text != "" {
			return text
		}
	}

	return ""
}

func (pack Package) Names() []string {
	names := make([]string, 0, len(pack.Files))

	for name := range pack.Files {
		names = append(names, name)
	}

	slices.Sort(names)
	return names
}

func (pack Package) Readme() string {
	for _, name := range pack.Names() {
		if data := pack.Files[name]; strings.ToLower(name) == readmeFile {
			return strings.ToValidUTF8(string(data[:min(len(data), maxReadme)]), "")
		}
	}

	return ""
}

func (pack Package) Zip() ([]byte, error) {
	var out bytes.Buffer
	writer := zip.NewWriter(&out)

	for _, name := range pack.Names() {
		entry, err := writer.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate})

		if err != nil {
			return nil, fmt.Errorf("plugin: pack %s: %w", name, err)
		}

		if _, err := entry.Write(pack.Files[name]); err != nil {
			return nil, fmt.Errorf("plugin: pack %s: %w", name, err)
		}
	}

	if err := writer.Close(); err != nil {
		return nil, fmt.Errorf("plugin: pack: %w", err)
	}

	return out.Bytes(), nil
}
