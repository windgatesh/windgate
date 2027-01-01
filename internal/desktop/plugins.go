package desktop

import (
	"context"
	"io"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gioui.org/io/clipboard"
	"gioui.org/layout"

	"github.com/windgatesh/windgate/internal/common/icons"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/common/termview"
	"github.com/windgatesh/windgate/internal/common/theme"
	"github.com/windgatesh/windgate/internal/core/config"
	"github.com/windgatesh/windgate/internal/core/plugin"
	"github.com/windgatesh/windgate/internal/core/session"
	"github.com/windgatesh/windgate/internal/core/sshx"
	"github.com/windgatesh/windgate/internal/core/version"
	"github.com/windgatesh/windgate/internal/desktop/palette"
	"github.com/windgatesh/windgate/internal/desktop/snippets"
)

const (
	safeModeEnv   = "WINDGATE_NO_PLUGINS"
	pluginTasks   = 64
	sessionPoll   = 500 * time.Millisecond
	marketDelay   = 10 * time.Second
	marketEvery   = 6 * time.Hour
	pluginAction  = "plugin:"
	clipboardText = "application/text"
	statusGap     = 16
)

var _ plugin.Host = pluginHost{}

var sessionStates = map[session.State]string{
	session.Connecting: "connecting",
	session.Connected:  "connected",
	session.Closed:     "closed",
	session.Failed:     "failed",
}

type trackedSession struct {
	sess      *session.Session
	connected bool
}

type plugged struct {
	market     *plugin.Market
	manager    *plugin.Manager
	revision   atomic.Uint64
	applied    uint64
	tasks      chan func(gtx Context)
	highlights []plugin.Highlight
	statuses   []plugin.Status
	menu       []plugin.Command
	listening  bool
	watching   sync.Once

	mu       sync.Mutex
	sessions []*trackedSession
	active   string
	theme    string
}

type pluginHost struct {
	app *App
}

func (app *App) Plugins() *plugin.Manager { return app.plugged.manager }

func (app *App) startPlugins() {
	app.plugged.tasks = make(chan func(gtx Context), pluginTasks)
	app.plugged.theme = app.settings.Theme
	app.plugged.market = plugin.NewMarket(plugin.MarketURL)
	root, err := config.Dir()

	if err != nil {
		app.toasts.Error("Couldn't find the plugins folder", err.Error())
	}

	app.plugged.manager = plugin.Open(plugin.Options{
		Root:   root,
		Host:   pluginHost{app: app},
		NoCode: os.Getenv(safeModeEnv) != "",
		OnChange: func() {
			app.plugged.revision.Add(1)
			app.Invalidate()
		},
	})

	if err := app.plugged.manager.Err(); err != nil {
		app.toasts.Error("Couldn't read your plugins", err.Error())
	}

	app.loadPluginThemes()
}

func (app *App) watchMarket() {
	time.Sleep(marketDelay)

	for {
		if slices.ContainsFunc(app.plugged.manager.Items(), func(item plugin.Item) bool { return item.Market }) {
			app.BrowseMarket(context.Background())
		}

		time.Sleep(marketEvery)
	}
}

func (app *App) BrowseMarket(ctx context.Context) (plugin.Catalog, error) {
	catalog, err := app.plugged.market.List(ctx)

	if err != nil {
		return catalog, err
	}

	withdrawn, err := app.plugged.manager.Withdraw(catalog.Withdrawn)

	if err != nil {
		app.toasts.Error("Couldn't save your plugins", err.Error())
	}

	for _, item := range withdrawn {
		app.toasts.Error(item.Manifest.Name+" was turned off", "It was withdrawn from the marketplace. "+item.Withdrawn)
	}

	return catalog, nil
}

func (app *App) loadPluginThemes() bool {
	var themes []theme.Custom

	for _, named := range app.plugged.manager.Themes() {
		themes = append(themes, theme.Custom{ID: named.ID, Theme: named.Theme})
	}

	theme.SetPluginSchemes(app.plugged.manager.Schemes())
	return theme.SetPluginThemes(themes)
}

func (app *App) syncPlugins(gtx Context) {
	hub := &app.plugged
	active := ""

	if pane := app.ws.activePane(); pane != nil {
		active = pane.sess.ID
	}

	hub.mu.Lock()
	hub.active, hub.theme = active, app.settings.Theme
	hub.mu.Unlock()

	if revision := hub.revision.Load(); revision != hub.applied {
		hub.applied = revision
		app.applyPlugins()
	}

	for {
		select {
		case task := <-hub.tasks:
			task(gtx)
		default:
			return
		}
	}
}

func (app *App) applyPlugins() {
	hub := &app.plugged
	hub.statuses = hub.manager.Statuses()
	hub.menu = slices.DeleteFunc(hub.manager.Commands(), func(command plugin.Command) bool { return !command.Menu })

	if app.loadPluginThemes() && !slices.Contains(theme.Names, app.settings.Theme) {
		app.SetTheme(app.settings.Theme)
	}

	highlights, listening := hub.manager.Highlights(), hub.manager.Wants(plugin.EventOutput)

	if !slices.Equal(highlights, hub.highlights) || listening != hub.listening {
		hub.highlights, hub.listening = highlights, listening
		app.refreshTriggers()
	}

	if hub.manager.Wants(plugin.EventConnect) || hub.manager.Wants(plugin.EventDisconnect) {
		hub.watching.Do(func() { go hub.watch() })
	}
}

func (hub *plugged) post(task func(gtx Context)) bool {
	select {
	case hub.tasks <- task:
		return true
	default:
		return false
	}
}

func (hub *plugged) track(sess *session.Session) {
	entry := &trackedSession{sess: sess}
	hub.mu.Lock()
	hub.sessions = append(hub.sessions, entry)
	hub.mu.Unlock()

	go func() {
		<-sess.Done()
		hub.mu.Lock()
		connected := entry.connected
		hub.sessions = slices.DeleteFunc(hub.sessions, func(tracked *trackedSession) bool { return tracked == entry })
		hub.mu.Unlock()

		if connected {
			hub.manager.Emit(plugin.Event{Name: plugin.EventDisconnect, Session: hub.describe(sess)})
		}
	}()
}

func (hub *plugged) watch() {
	for {
		for _, event := range hub.stateChanges() {
			hub.manager.Emit(event)
		}

		time.Sleep(sessionPoll)
	}
}

func (hub *plugged) stateChanges() []plugin.Event {
	hub.mu.Lock()
	tracked := slices.Clone(hub.sessions)
	hub.mu.Unlock()
	var events []plugin.Event

	for _, entry := range tracked {
		state, _ := entry.sess.State()
		connected := state == session.Connected
		hub.mu.Lock()
		changed := entry.connected != connected
		entry.connected = connected
		hub.mu.Unlock()

		if !changed {
			continue
		}

		name := plugin.EventDisconnect

		if connected {
			name = plugin.EventConnect
		}

		events = append(events, plugin.Event{Name: name, Session: hub.describe(entry.sess)})
	}

	return events
}

func (hub *plugged) lines(sess *session.Session) func(string) {
	if !hub.listening {
		return nil
	}

	return func(line string) {
		hub.manager.Emit(plugin.Event{Name: plugin.EventOutput, Session: hub.describe(sess), Line: line})
	}
}

func (hub *plugged) describe(sess *session.Session) plugin.Session {
	state, _ := sess.State()
	hub.mu.Lock()
	active := hub.active == sess.ID
	hub.mu.Unlock()
	described := plugin.Session{ID: sess.ID, Kind: plugin.KindLocal, State: sessionStates[state], Active: active, Title: sess.Title()}

	if sess.Kind != session.SSH {
		return described
	}

	host := sess.Target().Host
	described.Kind, described.HostID, described.Address, described.User, described.Port = plugin.KindSSH, host.ID, host.Address, sshx.User(host), host.Port

	if described.Port == 0 {
		described.Port = defaultSSHPort
	}

	return described
}

func (hub *plugged) find(id string) (*session.Session, bool) {
	hub.mu.Lock()
	defer hub.mu.Unlock()

	for _, tracked := range hub.sessions {
		if tracked.sess.ID != id {
			continue
		}

		state, _ := tracked.sess.State()
		return tracked.sess, state == session.Connected
	}

	return nil, false
}

func (host pluginHost) Locked() bool { return host.app.vault.Locked() }

func (host pluginHost) Version() string { return version.Version }

func (host pluginHost) Sessions() []plugin.Session {
	hub := &host.app.plugged
	hub.mu.Lock()
	tracked := slices.Clone(hub.sessions)
	hub.mu.Unlock()
	list := make([]plugin.Session, len(tracked))

	for index, entry := range tracked {
		list[index] = hub.describe(entry.sess)
	}

	return list
}

func (host pluginHost) Hosts() []plugin.SavedHost {
	var list []plugin.SavedHost

	for _, saved := range host.app.vault.Snapshot().Hosts {
		port := saved.Port

		if port == 0 {
			port = defaultSSHPort
		}

		list = append(list, plugin.SavedHost{ID: saved.ID, Label: saved.Title(), Address: saved.Address, User: sshx.User(saved), Port: port, Folder: saved.Group, Tags: slices.Clone(saved.Tags)})
	}

	return list
}

func (host pluginHost) Send(id, text string) error {
	sess, connected := host.app.plugged.find(id)

	if !connected {
		return plugin.ErrNoSession
	}

	sess.SendOnly([]byte(terminalText(text)))
	return nil
}

func (host pluginHost) Run(ctx context.Context, id, command string) (plugin.RunResult, error) {
	sess, connected := host.app.plugged.find(id)

	if !connected {
		return plugin.RunResult{}, plugin.ErrNoSession
	}

	client := sess.Client()

	if client == nil {
		return plugin.RunResult{}, plugin.ErrNoSession
	}

	result, err := client.Run(ctx, command, sshx.MaxRunOutput)
	return plugin.RunResult{Code: result.ExitCode, Output: result.Stdout, Errors: result.Stderr}, err
}

func (host pluginHost) Connect(id string) error {
	saved, ok := host.app.vault.Host(id)

	if !ok {
		return plugin.ErrNoHost
	}

	host.app.runLater(func(Context) { host.app.Connect(saved) })
	return nil
}

func (host pluginHost) Theme() string {
	hub := &host.app.plugged
	hub.mu.Lock()
	defer hub.mu.Unlock()
	return hub.theme
}

func (host pluginHost) SetTheme(name string) error {
	if !theme.Known(name) {
		return plugin.ErrNoTheme
	}

	host.app.UseTheme(name)
	return nil
}

func (host pluginHost) Notify(from, kind, title, message string) {
	app := host.app

	if app.vault.Locked() {
		return
	}

	title = from + " · " + title

	switch kind {
	case plugin.NoticeSuccess:
		app.toasts.Success(title, message)
	case plugin.NoticeError:
		app.toasts.Error(title, message)
	default:
		app.toasts.Info(title, message)
	}
}

func (host pluginHost) Copy(text string) {
	host.app.runLater(func(gtx Context) {
		gtx.Execute(clipboard.WriteCmd{Type: clipboardText, Data: io.NopCloser(strings.NewReader(text))})
	})
}

func (app *App) runLater(task func(gtx Context)) {
	if app.plugged.post(task) {
		app.Invalidate()
	}
}

func (app *App) UseTheme(name string) {
	app.runLater(func(Context) {
		if name != app.settings.Theme {
			app.SetTheme(name)
		}
	})
}

func (app *App) pluginEntries() []palette.Entry {
	var out []palette.Entry

	for _, command := range app.plugged.manager.Commands() {
		detail := command.Detail

		if binding, err := snippets.ParseShortcut(command.Shortcut); err == nil {
			detail = binding.String()
		}

		if detail == "" {
			detail = command.Plugin
		}

		out = append(out, palette.Entry{Section: "Plugins", Title: command.Title, Detail: detail, Icon: icons.Plugin, Run: func() { app.runPluginCommand(command, app.ws.activePane()) }})
	}

	return out
}

func (app *App) pluginExtras() []termview.Extra {
	extras := make([]termview.Extra, len(app.plugged.menu))

	for index, command := range app.plugged.menu {
		extras[index] = termview.Extra{Action: actionOf(command), Item: kit.MenuItem{Label: command.Title, Icon: icons.Plugin}}
	}

	return extras
}

func actionOf(command plugin.Command) string {
	return pluginAction + command.Plugin + pluginAction + command.Title
}

func (app *App) runPluginAction(pane *Pane, action string) {
	for _, command := range app.plugged.menu {
		if actionOf(command) == action {
			app.runPluginCommand(command, pane)
			return
		}
	}
}

func (app *App) runPluginCommand(command plugin.Command, pane *Pane) {
	if pane == nil {
		command.Run(nil, "")
		return
	}

	described := app.plugged.describe(pane.sess)
	command.Run(&described, pane.view.Selection())
}

func (app *App) statusTail(tail layout.Widget) layout.Widget {
	if len(app.plugged.statuses) == 0 {
		return tail
	}

	ui, th := app.kit, app.th()

	return func(gtx Context) Dimensions {
		children := make([]layout.FlexChild, 0, 2*len(app.plugged.statuses)+1)

		for index, status := range app.plugged.statuses {
			if index > 0 {
				children = append(children, layout.Rigid(kit.Gap(statusGap)))
			}

			children = append(children, layout.Rigid(func(gtx Context) Dimensions {
				return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted}, status.Text)
			}))
		}

		if tail != nil {
			children = append(children, layout.Rigid(kit.Gap(statusGap)), layout.Rigid(tail))
		}

		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
	}
}
