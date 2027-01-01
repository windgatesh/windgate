package plugin

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/windgatesh/windgate/internal/core/config"
	"github.com/windgatesh/windgate/internal/core/termscheme"
)

const (
	pluginsFolder = "plugins"
	dataFolder    = "plugin-data"
	stateFile     = "plugins.json"
	stagedPrefix  = ".new-"
	oldPrefix     = ".old-"
)

var (
	ErrUnknown  = errors.New("plugin: it isn't installed")
	ErrApproval = errors.New("plugin: it asks for permissions you haven't allowed")
)

type saved struct {
	Enabled   bool   `json:"enabled"`
	Market    bool   `json:"market,omitempty"`
	Granted   Access `json:"granted"`
	Withdrawn string `json:"withdrawn,omitempty"`
}

type stateDocument struct {
	Plugins map[string]saved `json:"plugins"`
}

type installed struct {
	manifest Manifest
	saved    saved
	problem  string
	themes   []NamedTheme
	schemes  []termscheme.Scheme
	run      *runtime
}

type Item struct {
	Manifest  Manifest
	Enabled   bool
	Market    bool
	Approved  bool
	Running   bool
	Withdrawn string
	Problem   string
	Themes    []NamedTheme
}

type Options struct {
	Root     string
	Host     Host
	OnChange func()
	NoCode   bool
}

type Manager struct {
	options Options

	work sync.Mutex
	mu   sync.Mutex
	all  map[string]*installed
	err  error
}

func Open(options Options) *Manager {
	manager := &Manager{options: options, all: map[string]*installed{}}
	manager.Reload()
	return manager
}

func (manager *Manager) Folder() string {
	return filepath.Join(manager.options.Root, pluginsFolder)
}

func (manager *Manager) folderOf(id string) string {
	return filepath.Join(manager.Folder(), id)
}

func (manager *Manager) dataOf(id string) string {
	return filepath.Join(manager.options.Root, dataFolder, id)
}

func (manager *Manager) Err() error {
	manager.mu.Lock()
	defer manager.mu.Unlock()
	return manager.err
}

func (manager *Manager) Reload() {
	manager.work.Lock()
	defer manager.work.Unlock()

	known, err := manager.readState()
	entries, listErr := os.ReadDir(manager.Folder())

	if errors.Is(listErr, os.ErrNotExist) {
		listErr = nil
	}

	found := map[string]*installed{}

	for _, entry := range entries {
		if !entry.IsDir() || !ValidID(entry.Name()) {
			continue
		}

		found[entry.Name()] = manager.inspect(entry.Name(), known.Plugins[entry.Name()])
	}

	manager.mu.Lock()
	before := manager.all
	manager.all, manager.err = found, errors.Join(err, listErr)
	manager.mu.Unlock()

	for _, plugin := range before {
		if plugin.run != nil {
			plugin.run.stop()
		}
	}

	for id := range found {
		manager.start(id)
	}

	manager.changed()
}

func (manager *Manager) inspect(id string, state saved) *installed {
	plugin := &installed{manifest: Manifest{ID: id, Name: id}, saved: state}
	root, err := os.OpenRoot(manager.folderOf(id))

	if err != nil {
		plugin.problem = err.Error()
		return plugin
	}

	defer root.Close()
	data, err := root.ReadFile(ManifestFile)

	if err != nil {
		plugin.problem = ManifestFile + " is missing"
		return plugin
	}

	manifest, err := ParseManifest(data)

	if err != nil {
		plugin.problem = err.Error()
		return plugin
	}

	if manifest.ID != id {
		plugin.problem = "its folder must be called " + manifest.ID
		return plugin
	}

	plugin.manifest = manifest

	if plugin.themes, err = loadThemes(manifest, root.ReadFile); err != nil {
		plugin.problem = err.Error()
		return plugin
	}

	if plugin.schemes, err = loadSchemes(manifest, root.ReadFile); err != nil {
		plugin.problem = err.Error()
	}

	return plugin
}

func (manager *Manager) readState() (stateDocument, error) {
	document := stateDocument{Plugins: map[string]saved{}}
	data, err := os.ReadFile(filepath.Join(manager.options.Root, stateFile))

	if errors.Is(err, os.ErrNotExist) {
		return document, nil
	}

	if err != nil {
		return document, fmt.Errorf("plugin: read %s: %w", stateFile, err)
	}

	if err := json.Unmarshal(data, &document); err != nil {
		return stateDocument{Plugins: map[string]saved{}}, fmt.Errorf("plugin: read %s: %w", stateFile, err)
	}

	return document, nil
}

func (manager *Manager) saveState() error {
	document := stateDocument{Plugins: map[string]saved{}}
	manager.mu.Lock()

	for id, plugin := range manager.all {
		document.Plugins[id] = plugin.saved
	}

	manager.mu.Unlock()
	data, err := json.MarshalIndent(document, "", "  ")

	if err != nil {
		return fmt.Errorf("plugin: encode %s: %w", stateFile, err)
	}

	if err := config.WriteAtomic(filepath.Join(manager.options.Root, stateFile), data); err != nil {
		return fmt.Errorf("plugin: save %s: %w", stateFile, err)
	}

	return nil
}

func (plugin *installed) active() bool {
	return plugin.saved.Enabled && plugin.saved.Withdrawn == "" && plugin.problem == "" && plugin.saved.Granted.Covers(plugin.manifest.Access())
}

func (manager *Manager) start(id string) {
	manager.mu.Lock()
	defer manager.mu.Unlock()
	plugin := manager.all[id]

	if plugin == nil || plugin.run != nil || manager.options.NoCode || !plugin.active() || plugin.manifest.Main == "" {
		return
	}

	plugin.run = startRuntime(runtimeOptions{
		manifest: plugin.manifest,
		granted:  plugin.manifest.Access(),
		host:     manager.options.Host,
		folder:   manager.folderOf(id),
		data:     manager.dataOf(id),
		onChange: manager.changed,
	})
}

func (manager *Manager) halt(id string) {
	manager.mu.Lock()
	defer manager.mu.Unlock()

	if plugin := manager.all[id]; plugin != nil && plugin.run != nil {
		plugin.run.stop()
		plugin.run = nil
	}
}

func (manager *Manager) changed() {
	if manager.options.OnChange != nil {
		manager.options.OnChange()
	}
}

func (manager *Manager) Close() {
	manager.mu.Lock()
	defer manager.mu.Unlock()

	for _, plugin := range manager.all {
		if plugin.run != nil {
			plugin.run.stop()
		}
	}
}

func (manager *Manager) Install(pack Package, approved Access, market bool) error {
	manager.work.Lock()
	defer manager.work.Unlock()

	if !approved.Covers(pack.Manifest.Access()) {
		return ErrApproval
	}

	id := pack.Manifest.ID

	if err := manager.unpack(pack); err != nil {
		return err
	}

	plugin := manager.inspect(id, saved{Enabled: true, Market: market, Granted: pack.Manifest.Access()})
	manager.mu.Lock()
	manager.all[id] = plugin
	manager.mu.Unlock()
	err := manager.saveState()
	manager.start(id)
	manager.changed()
	return err
}

func (manager *Manager) unpack(pack Package) error {
	id := pack.Manifest.ID
	staged := filepath.Join(manager.Folder(), stagedPrefix+id)
	old := filepath.Join(manager.Folder(), oldPrefix+id)

	if err := errors.Join(os.RemoveAll(staged), os.RemoveAll(old)); err != nil {
		return fmt.Errorf("plugin: clean up: %w", err)
	}

	defer os.RemoveAll(staged)

	for name, data := range pack.Files {
		target := filepath.Join(staged, filepath.FromSlash(name))

		if err := os.MkdirAll(filepath.Dir(target), folderPerm); err != nil {
			return fmt.Errorf("plugin: create folder: %w", err)
		}

		if err := os.WriteFile(target, data, filePerm); err != nil {
			return fmt.Errorf("plugin: write %s: %w", name, err)
		}
	}

	manager.halt(id)
	err := os.Rename(manager.folderOf(id), old)

	if err != nil && !errors.Is(err, os.ErrNotExist) {
		manager.start(id)
		return fmt.Errorf("plugin: replace: %w", err)
	}

	if err := os.Rename(staged, manager.folderOf(id)); err != nil {
		os.Rename(old, manager.folderOf(id))
		manager.start(id)
		return fmt.Errorf("plugin: install: %w", err)
	}

	os.RemoveAll(old)
	return nil
}

func (manager *Manager) Enable(id string, approved Access) error {
	manager.work.Lock()
	defer manager.work.Unlock()
	manager.mu.Lock()
	plugin := manager.all[id]

	if plugin == nil {
		manager.mu.Unlock()
		return ErrUnknown
	}

	if plugin.saved.Withdrawn != "" {
		manager.mu.Unlock()
		return ErrWithdrawn
	}

	if !approved.Covers(plugin.manifest.Access()) {
		manager.mu.Unlock()
		return ErrApproval
	}

	plugin.saved.Enabled, plugin.saved.Granted = true, plugin.manifest.Access()
	manager.mu.Unlock()
	manager.start(id)
	err := manager.saveState()
	manager.changed()
	return err
}

func (manager *Manager) Disable(id string) error {
	manager.work.Lock()
	defer manager.work.Unlock()
	manager.halt(id)
	manager.mu.Lock()
	plugin := manager.all[id]

	if plugin != nil {
		plugin.saved.Enabled = false
	}

	manager.mu.Unlock()

	if plugin == nil {
		return ErrUnknown
	}

	err := manager.saveState()
	manager.changed()
	return err
}

func (manager *Manager) Remove(id string) error {
	manager.work.Lock()
	defer manager.work.Unlock()

	if !ValidID(id) {
		return ErrUnknown
	}

	manager.halt(id)

	if err := os.RemoveAll(manager.folderOf(id)); err != nil {
		return fmt.Errorf("plugin: remove: %w", err)
	}

	manager.mu.Lock()
	delete(manager.all, id)
	manager.mu.Unlock()
	err := manager.saveState()
	manager.changed()

	if dataErr := os.RemoveAll(manager.dataOf(id)); dataErr != nil {
		return fmt.Errorf("plugin: remove data: %w", dataErr)
	}

	return err
}

func (manager *Manager) Items() []Item {
	manager.mu.Lock()
	defer manager.mu.Unlock()
	items := make([]Item, 0, len(manager.all))

	for _, plugin := range manager.sorted() {
		item := Item{
			Manifest:  plugin.manifest,
			Enabled:   plugin.saved.Enabled,
			Market:    plugin.saved.Market,
			Approved:  plugin.saved.Granted.Covers(plugin.manifest.Access()),
			Withdrawn: plugin.saved.Withdrawn,
			Problem:   plugin.problem,
			Themes:    plugin.themes,
		}

		if plugin.run != nil {
			item.Running = plugin.run.ctx.Err() == nil
			item.Problem = plugin.run.problem()
		}

		items = append(items, item)
	}

	return items
}

func (run *runtime) problem() string {
	run.mu.Lock()
	defer run.mu.Unlock()
	return run.failure
}

func (manager *Manager) sorted() []*installed {
	list := make([]*installed, 0, len(manager.all))

	for _, plugin := range manager.all {
		list = append(list, plugin)
	}

	slices.SortFunc(list, func(first, second *installed) int {
		return strings.Compare(strings.ToLower(first.manifest.Name)+first.manifest.ID, strings.ToLower(second.manifest.Name)+second.manifest.ID)
	})
	return list
}

func (manager *Manager) Themes() []NamedTheme {
	manager.mu.Lock()
	defer manager.mu.Unlock()
	var themes []NamedTheme

	for _, plugin := range manager.sorted() {
		if plugin.active() {
			themes = append(themes, plugin.themes...)
		}
	}

	return themes
}

func (manager *Manager) Schemes() []termscheme.Scheme {
	manager.mu.Lock()
	defer manager.mu.Unlock()
	var schemes []termscheme.Scheme

	for _, plugin := range manager.sorted() {
		if plugin.active() {
			schemes = append(schemes, plugin.schemes...)
		}
	}

	return schemes
}

func (manager *Manager) running() []*runtime {
	manager.mu.Lock()
	defer manager.mu.Unlock()
	var list []*runtime

	for _, plugin := range manager.sorted() {
		if plugin.run != nil && plugin.run.ctx.Err() == nil {
			list = append(list, plugin.run)
		}
	}

	return list
}

func (manager *Manager) Commands() []Command {
	var commands []Command

	for _, run := range manager.running() {
		run.mu.Lock()
		commands = append(commands, run.commands...)
		run.mu.Unlock()
	}

	return commands
}

func (manager *Manager) Statuses() []Status {
	var statuses []Status

	for _, run := range manager.running() {
		run.mu.Lock()

		if run.status != "" {
			statuses = append(statuses, Status{Plugin: run.manifest.Name, Text: run.status})
		}

		run.mu.Unlock()
	}

	return statuses
}

func (manager *Manager) Highlights() []Highlight {
	var highlights []Highlight

	for _, run := range manager.running() {
		run.mu.Lock()
		highlights = append(highlights, run.highlights...)
		run.mu.Unlock()
	}

	return highlights
}

func (manager *Manager) Wants(event string) bool {
	return slices.ContainsFunc(manager.running(), func(run *runtime) bool { return run.wantsEvent(event) })
}

func (manager *Manager) Emit(event Event) {
	for _, run := range manager.running() {
		run.emit(event)
	}
}
