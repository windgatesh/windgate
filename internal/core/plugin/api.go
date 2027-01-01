package plugin

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"time"

	lua "github.com/yuin/gopher-lua"
)

const (
	maxCommands   = 50
	maxHighlights = 50
	maxTimers     = 16
	maxStatus     = 60
	maxNotice     = 400
	maxSend       = 64 << 10
	minInterval   = 1.0
	maxInterval   = 7 * 24 * 3600.0
	runTimeout    = 60 * time.Second
	ignoreCase    = "(?i)"
	sessionType   = "session"
)

var events = map[string]string{EventConnect: "", EventDisconnect: "", EventOutput: PermissionRead}

var Colors = []string{"red", "yellow", "green", "blue", "magenta", "cyan"}

var notices = []string{NoticeInfo, NoticeSuccess, NoticeError}

func (run *runtime) openAPI() {
	state := run.state
	methods := state.SetFuncs(state.NewTable(), map[string]lua.LGFunction{
		"send": run.needs(PermissionWrite, run.sessionSend),
		"run":  run.needs(PermissionRun, run.sessionRun),
	})
	meta := state.NewTypeMetatable(sessionType)
	meta.RawSetString("__index", methods)
	meta.RawSetString("__metatable", lua.LString(sessionType))

	api := state.SetFuncs(state.NewTable(), map[string]lua.LGFunction{
		"command":   run.addCommand,
		"on":        run.on,
		"every":     func(state *lua.LState) int { return run.schedule(state, true) },
		"after":     func(state *lua.LState) int { return run.schedule(state, false) },
		"notify":    run.notify,
		"status":    run.setStatus,
		"highlight": run.highlight,
		"theme":     run.theme,
		"set_theme": run.setTheme,
		"sessions":  run.needs(PermissionSessions, run.sessions),
		"hosts":     run.needs(PermissionHosts, run.hosts),
		"connect":   run.needs(PermissionHosts, run.connect),
		"copy":      run.needs(PermissionClipboard, run.copy),
		"fetch":     run.needs(PermissionNetwork, run.fetch),
	})
	api.RawSetString("version", lua.LString(run.host.Version()))
	api.RawSetString("api", lua.LNumber(APIVersion))
	api.RawSetString("plugin", lua.LString(run.manifest.ID))
	api.RawSetString("json", state.SetFuncs(state.NewTable(), map[string]lua.LGFunction{"encode": jsonEncode, "decode": jsonDecode}))
	api.RawSetString("storage", state.SetFuncs(state.NewTable(), map[string]lua.LGFunction{"get": run.storageGet, "set": run.storageSet}))
	state.SetGlobal(apiName, api)
}

func (run *runtime) needs(permission string, function lua.LGFunction) lua.LGFunction {
	return func(state *lua.LState) int {
		if !run.granted.allows(permission) {
			state.RaiseError("this needs the %q permission in %s", permission, ManifestFile)
		}

		if run.host.Locked() {
			return failed(state, ErrLocked)
		}

		return function(state)
	}
}

func (run *runtime) addCommand(state *lua.LState) int {
	options := state.CheckTable(1)
	action, ok := options.RawGetString("run").(*lua.LFunction)
	title := cleanText(lua.LVAsString(options.RawGetString("title")), maxNameLength)

	if !ok || title == "" {
		state.ArgError(1, "a command needs a title and a run function")
	}

	command := Command{
		Plugin:   run.manifest.Name,
		Title:    title,
		Detail:   cleanText(lua.LVAsString(options.RawGetString("detail")), maxDescriptionLength),
		Shortcut: cleanText(lua.LVAsString(options.RawGetString("shortcut")), maxNameLength),
		Menu:     lua.LVAsBool(options.RawGetString("menu")),
	}

	command.run = func(session *Session, selection string) {
		run.post(func() {
			run.protect(func() error { return run.invoke(action, run.commandArguments(session, selection)...) })
		})
	}

	run.mu.Lock()
	full := len(run.commands) >= maxCommands

	if !full {
		run.commands = append(run.commands, command)
	}

	run.mu.Unlock()

	if full {
		state.RaiseError("a plugin can have up to %d commands", maxCommands)
	}

	run.onChange()
	return 0
}

func (run *runtime) commandArguments(session *Session, selection string) []lua.LValue {
	arguments := []lua.LValue{lua.LNil, lua.LNil}

	if session != nil {
		arguments[0] = run.sessionValue(*session)
	}

	if selection != "" && run.granted.allows(PermissionRead) {
		arguments[1] = lua.LString(selection)
	}

	return arguments
}

func (run *runtime) on(state *lua.LState) int {
	name, handler := state.CheckString(1), state.CheckFunction(2)
	permission, known := events[name]

	if !known {
		state.ArgError(1, "there is no such event")
	}

	if permission != "" && !run.granted.allows(permission) {
		state.RaiseError("this needs the %q permission in %s", permission, ManifestFile)
	}

	run.handlers[name] = append(run.handlers[name], handler)
	run.mu.Lock()
	run.wants[name] = struct{}{}
	run.mu.Unlock()
	run.onChange()
	return 0
}

func (run *runtime) schedule(state *lua.LState, repeats bool) int {
	seconds, action := float64(state.CheckNumber(1)), state.CheckFunction(2)

	if !(seconds >= minInterval && seconds <= maxInterval) {
		state.ArgError(1, "it must be between 1 second and 7 days")
	}

	if run.timers >= maxTimers {
		state.RaiseError("a plugin can have up to %d timers", maxTimers)
	}

	run.timers++
	ctx, cancel := context.WithCancel(run.ctx)
	active := true

	finish := func() {
		if active {
			active = false
			run.timers--
			cancel()
		}
	}

	go run.tick(ctx, time.Duration(seconds*float64(time.Second)), func() {
		if !active {
			return
		}

		if !repeats {
			finish()
		}

		run.protect(func() error { return run.invoke(action) })
	})

	state.Push(state.NewFunction(func(*lua.LState) int {
		finish()
		return 0
	}))
	return 1
}

func (run *runtime) tick(ctx context.Context, interval time.Duration, job func()) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	ready := make(chan struct{}, 1)
	ready <- struct{}{}

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}

		select {
		case <-ready:
			if !run.post(func() {
				job()
				ready <- struct{}{}
			}) {
				ready <- struct{}{}
			}
		default:
		}
	}
}

func (run *runtime) notify(state *lua.LState) int {
	title := cleanText(state.CheckString(1), maxNameLength*2)
	message := clip(state.OptString(2, ""), maxNotice)
	kind := state.OptString(3, NoticeInfo)

	if !slices.Contains(notices, kind) {
		state.ArgError(3, "it must be info, success or error")
	}

	run.host.Notify(run.manifest.Name, kind, title, message)
	return 0
}

func (run *runtime) setStatus(state *lua.LState) int {
	text := cleanText(state.OptString(1, ""), maxStatus)
	run.mu.Lock()
	changed := run.status != text
	run.status = text
	run.mu.Unlock()

	if changed {
		run.onChange()
	}

	return 0
}

func (run *runtime) highlight(state *lua.LState) int {
	pattern, err := regexp.Compile(ignoreCase + state.CheckString(1))

	if err != nil {
		state.ArgError(1, err.Error())
	}

	color := state.CheckString(2)

	if !slices.Contains(Colors, color) {
		state.ArgError(2, "it must be "+strings.Join(Colors, ", "))
	}

	run.mu.Lock()
	full := len(run.highlights) >= maxHighlights

	if !full {
		run.highlights = append(run.highlights, Highlight{Pattern: pattern, Color: color})
	}

	run.mu.Unlock()

	if full {
		state.RaiseError("a plugin can have up to %d highlights", maxHighlights)
	}

	run.onChange()
	return 0
}

func (run *runtime) theme(state *lua.LState) int {
	state.Push(lua.LString(run.host.Theme()))
	return 1
}

func (run *runtime) setTheme(state *lua.LState) int {
	return done(state, run.host.SetTheme(state.CheckString(1)))
}

func (run *runtime) sessions(state *lua.LState) int {
	list := state.NewTable()

	for _, session := range run.host.Sessions() {
		list.Append(run.sessionValue(session))
	}

	state.Push(list)
	return 1
}

func (run *runtime) sessionValue(session Session) lua.LValue {
	state := run.state
	value := state.NewTable()
	value.RawSetString("id", lua.LString(session.ID))
	value.RawSetString("kind", lua.LString(session.Kind))
	value.RawSetString("state", lua.LString(session.State))
	value.RawSetString("active", lua.LBool(session.Active))

	if run.granted.allows(PermissionSessions) {
		value.RawSetString("title", lua.LString(session.Title))
		value.RawSetString("address", lua.LString(session.Address))
		value.RawSetString("user", lua.LString(session.User))
		value.RawSetString("port", lua.LNumber(session.Port))
		value.RawSetString("host_id", lua.LString(session.HostID))
	}

	state.SetMetatable(value, state.GetTypeMetatable(sessionType))
	return value
}

func sessionID(state *lua.LState) string {
	return lua.LVAsString(state.CheckTable(1).RawGetString("id"))
}

func (run *runtime) sessionSend(state *lua.LState) int {
	text := state.CheckString(2)

	if len(text) > maxSend {
		state.ArgError(2, "the text is too long")
	}

	return done(state, run.host.Send(sessionID(state), text))
}

func (run *runtime) sessionRun(state *lua.LState) int {
	id, command := sessionID(state), state.CheckString(2)
	var result RunResult
	var err error

	run.outside(func() {
		ctx, cancel := context.WithTimeout(run.ctx, runTimeout)
		defer cancel()
		result, err = run.host.Run(ctx, id, command)
	})

	if err != nil {
		return failed(state, err)
	}

	value := state.NewTable()
	value.RawSetString("code", lua.LNumber(result.Code))
	value.RawSetString("output", lua.LString(result.Output))
	value.RawSetString("errors", lua.LString(result.Errors))
	state.Push(value)
	return 1
}

func (run *runtime) hosts(state *lua.LState) int {
	list := state.NewTable()

	for _, saved := range run.host.Hosts() {
		tags := state.NewTable()

		for _, tag := range saved.Tags {
			tags.Append(lua.LString(tag))
		}

		value := state.NewTable()
		value.RawSetString("id", lua.LString(saved.ID))
		value.RawSetString("label", lua.LString(saved.Label))
		value.RawSetString("address", lua.LString(saved.Address))
		value.RawSetString("user", lua.LString(saved.User))
		value.RawSetString("port", lua.LNumber(saved.Port))
		value.RawSetString("folder", lua.LString(saved.Folder))
		value.RawSetString("tags", tags)
		list.Append(value)
	}

	state.Push(list)
	return 1
}

func (run *runtime) connect(state *lua.LState) int {
	return done(state, run.host.Connect(state.CheckString(1)))
}

func (run *runtime) copy(state *lua.LState) int {
	run.host.Copy(state.CheckString(1))
	return 0
}

func (run *runtime) storageGet(state *lua.LState) int {
	value, err := run.storage.get(state.CheckString(1))

	if err != nil {
		return failed(state, err)
	}

	state.Push(toLua(state, value))
	return 1
}

func (run *runtime) storageSet(state *lua.LState) int {
	value, err := fromLua(state.Get(2), 0)

	if err != nil {
		state.ArgError(2, err.Error())
	}

	return done(state, run.storage.set(state.CheckString(1), value))
}

func done(state *lua.LState, err error) int {
	if err != nil {
		return failed(state, err)
	}

	state.Push(lua.LTrue)
	return 1
}
