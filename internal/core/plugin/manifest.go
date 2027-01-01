package plugin

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/windgatesh/windgate/internal/core/apptheme"
	"github.com/windgatesh/windgate/internal/core/update"
)

const (
	APIVersion   = 1
	ManifestFile = "plugin.json"

	maxNameLength        = 40
	maxDescriptionLength = 200
	maxAuthorLength      = 60
	maxThemes            = 40
	maxNetworkHosts      = 10
	httpsScheme          = "https"
	luaExtension         = ".lua"
)

const (
	PermissionSessions  = "sessions"
	PermissionHosts     = "hosts"
	PermissionRead      = "terminal.read"
	PermissionWrite     = "terminal.write"
	PermissionRun       = "run"
	PermissionNetwork   = "network"
	PermissionClipboard = "clipboard"
)

var Permissions = []string{PermissionRun, PermissionWrite, PermissionRead, PermissionHosts, PermissionSessions, PermissionNetwork, PermissionClipboard}

var (
	ErrManifest = errors.New("plugin: plugin.json isn't valid")
	ErrNewerAPI = errors.New("plugin: it needs a newer version of Windgate")

	idPattern       = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)
	hostPattern     = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$`)
	reservedDevices = regexp.MustCompile(`^(con|prn|aux|nul|com[0-9]|lpt[0-9])$`)
)

const (
	minIDLength = 3
	maxIDLength = 60
)

type Manifest struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Version     string   `json:"version"`
	API         int      `json:"api"`
	Description string   `json:"description"`
	Author      string   `json:"author"`
	Homepage    string   `json:"homepage,omitempty"`
	License     string   `json:"license,omitempty"`
	Main        string   `json:"main,omitempty"`
	Permissions []string `json:"permissions,omitempty"`
	Network     []string `json:"network,omitempty"`
	Themes      []string `json:"themes,omitempty"`
	Schemes     []string `json:"schemes,omitempty"`
}

func ParseManifest(data []byte) (Manifest, error) {
	var manifest Manifest

	if err := json.Unmarshal(apptheme.PlainJSON(data), &manifest); err != nil {
		return Manifest{}, fmt.Errorf("%w: %w", ErrManifest, err)
	}

	if manifest.API > APIVersion {
		return Manifest{}, ErrNewerAPI
	}

	if problem := manifest.problem(); problem != "" {
		return Manifest{}, fmt.Errorf("%w: %s", ErrManifest, problem)
	}

	return manifest, nil
}

func (manifest Manifest) problem() string {
	switch {
	case !ValidID(manifest.ID):
		return "id must be 3 to 60 lowercase letters, digits and single dashes"
	case !validText(manifest.Name, maxNameLength):
		return "name must have 1 to 40 characters"
	case !update.Valid(manifest.Version):
		return "version must look like 1.2.3"
	case manifest.API < 1:
		return "api must be 1"
	case !validText(manifest.Description, maxDescriptionLength):
		return "description must have 1 to 200 characters"
	case !validText(manifest.Author, maxAuthorLength):
		return "author must have 1 to 60 characters"
	case manifest.Homepage != "" && !validPage(manifest.Homepage):
		return "homepage must be an https link"
	case manifest.Main != "" && (!validPath(manifest.Main) || path.Ext(manifest.Main) != luaExtension):
		return "main must be a .lua file inside the plugin"
	case manifest.Main == "" && len(manifest.Themes)+len(manifest.Schemes) == 0:
		return "it needs main, themes or schemes"
	case manifest.Main == "" && len(manifest.Permissions) > 0:
		return "permissions need a main file"
	case len(manifest.Themes) > maxThemes || len(manifest.Schemes) > maxThemes:
		return "it has too many themes"
	}

	for _, name := range slices.Concat(manifest.Themes, manifest.Schemes) {
		if !validPath(name) {
			return "themes and schemes must be files inside the plugin"
		}
	}

	for _, permission := range manifest.Permissions {
		if !slices.Contains(Permissions, permission) {
			return "unknown permission " + permission
		}
	}

	return manifest.networkProblem()
}

func (manifest Manifest) networkProblem() string {
	if slices.Contains(manifest.Permissions, PermissionNetwork) != (len(manifest.Network) > 0) {
		return "the network permission and the list of sites in network go together"
	}

	if len(manifest.Network) > maxNetworkHosts {
		return "network has too many sites"
	}

	for _, host := range manifest.Network {
		if !hostPattern.MatchString(host) {
			return "network must list sites like api.example.com"
		}
	}

	return ""
}

func ValidID(id string) bool {
	return len(id) >= minIDLength && len(id) <= maxIDLength && idPattern.MatchString(id) && !reservedDevices.MatchString(id)
}

func validText(text string, limit int) bool {
	return strings.TrimSpace(text) != "" && len([]rune(text)) <= limit && !strings.ContainsFunc(text, func(letter rune) bool { return letter < ' ' })
}

func validPage(link string) bool {
	page, err := url.Parse(link)
	return err == nil && page.Scheme == httpsScheme && page.Host != ""
}

func validPath(name string) bool {
	return name != "." && fs.ValidPath(name) && !strings.ContainsAny(name, "\\:*?\"<>|\x00")
}

type Access struct {
	Permissions []string `json:"permissions,omitempty"`
	Network     []string `json:"network,omitempty"`
}

func (manifest Manifest) Access() Access {
	return Access{Permissions: manifest.Permissions, Network: manifest.Network}
}

func (access Access) Covers(wanted Access) bool {
	return within(wanted.Permissions, access.Permissions) && within(wanted.Network, access.Network)
}

func (access Access) allows(permission string) bool {
	return slices.Contains(access.Permissions, permission)
}

func within(wanted, granted []string) bool {
	return !slices.ContainsFunc(wanted, func(name string) bool { return !slices.Contains(granted, name) })
}
