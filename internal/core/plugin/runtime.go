package plugin

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	lua "github.com/yuin/gopher-lua"
)

const (
	queueSize     = 256
	callBudget    = 2 * time.Second
	registrySize  = 1024
	registryMax   = 256 * 1024
	callStackSize = 200
	maxRepeat     = 1 << 20
	moduleRoot    = "."
	apiName       = "windgate"
)

var errTooSlow = errors.New("it was stopped because it took too long")

var formatWidth = regexp.MustCompile(`%[-+ #0]*([0-9]{4,}|[0-9]*\.[0-9]{4,})`)

var unsafeGlobals = []string{"dofile", "loadfile", "load", "loadstring", "collectgarbage", "_printregs", "newproxy", "module", "require", "getfenv", "setfenv"}

type runtime struct {
	manifest Manifest
	granted  Access
	host     Host
	folder   string
	storage  *storage
	log      *journal
	onChange func()

	ctx    context.Context
	cancel context.CancelFunc
	jobs   chan func()

	state    *lua.LState
	budget   *time.Timer
	modules  map[string]lua.LValue
	handlers map[string][]*lua.LFunction
	timers   int

	mu         sync.Mutex
	commands   []Command
	status     string
	highlights []Highlight
	wants      map[string]struct{}
	failure    string
}

type runtimeOptions struct {
	manifest Manifest
	granted  Access
	host     Host
	folder   string
	data     string
	onChange func()
}

func startRuntime(options runtimeOptions) *runtime {
	ctx, cancel := context.WithCancel(context.Background())

	run := &runtime{
		manifest: options.manifest,
		granted:  options.granted,
		host:     options.host,
		folder:   options.folder,
		storage:  openStorage(options.data),
		log:      openJournal(options.data),
		onChange: options.onChange,
		ctx:      ctx,
		cancel:   cancel,
		jobs:     make(chan func(), queueSize),
		modules:  map[string]lua.LValue{},
		handlers: map[string][]*lua.LFunction{},
		wants:    map[string]struct{}{},
	}

	go run.loop()
	return run
}

func (run *runtime) stop() {
	run.cancel()
}

func (run *runtime) loop() {
	run.state = lua.NewState(lua.Options{
		SkipOpenLibs:    true,
		RegistrySize:    registrySize,
		RegistryMaxSize: registryMax,
		CallStackSize:   callStackSize,
	})
	defer run.state.Close()
	defer run.log.close()

	run.openLibraries()
	run.openAPI()

	run.protect(func() error {
		main, err := run.load(run.manifest.Main)

		if err != nil {
			return err
		}

		return run.invoke(main)
	})

	run.onChange()

	for {
		select {
		case <-run.ctx.Done():
			run.clear()
			return
		case job := <-run.jobs:
			job()
		}
	}
}

func (run *runtime) clear() {
	run.mu.Lock()
	run.commands, run.status, run.highlights = nil, "", nil
	clear(run.wants)
	run.mu.Unlock()
	run.onChange()
}

func (run *runtime) post(job func()) bool {
	select {
	case <-run.ctx.Done():
		return false
	case run.jobs <- job:
		return true
	default:
		return false
	}
}

func (run *runtime) protect(job func() error) {
	ctx, cancel := context.WithCancel(run.ctx)
	defer cancel()

	late := false
	var mu sync.Mutex

	run.budget = time.AfterFunc(callBudget, func() {
		mu.Lock()
		late = true
		mu.Unlock()
		cancel()
	})
	run.state.SetContext(ctx)
	err := job()
	run.budget.Stop()
	mu.Lock()
	defer mu.Unlock()

	if run.ctx.Err() != nil {
		return
	}

	if late {
		err = errTooSlow
		defer run.cancel()
	}

	if err != nil {
		run.fail(err)
	}
}

func (run *runtime) outside(work func()) {
	run.budget.Stop()
	work()
	run.budget.Reset(callBudget)
}

func (run *runtime) invoke(function *lua.LFunction, arguments ...lua.LValue) error {
	return run.state.CallByParam(lua.P{Fn: function, NRet: 0, Protect: true}, arguments...)
}

func (run *runtime) fail(err error) {
	message := err.Error()
	var raised *lua.ApiError

	if errors.As(err, &raised) && raised.Object != nil {
		message = raised.Object.String()
	}

	run.log.write("error: " + message)
	run.mu.Lock()
	run.failure = message
	run.mu.Unlock()
	run.onChange()
}

func (run *runtime) load(name string) (*lua.LFunction, error) {
	root, err := os.OpenRoot(run.folder)

	if err != nil {
		return nil, fmt.Errorf("plugin: open folder: %w", err)
	}

	defer root.Close()
	data, err := root.ReadFile(name)

	if err != nil {
		return nil, fmt.Errorf("plugin: read %s: %w", name, err)
	}

	if len(data) > maxScript {
		return nil, ErrTooLarge
	}

	return run.state.Load(strings.NewReader(string(data)), name)
}

func (run *runtime) openLibraries() {
	libraries := []struct {
		name string
		open lua.LGFunction
	}{
		{lua.BaseLibName, lua.OpenBase},
		{lua.TabLibName, lua.OpenTable},
		{lua.StringLibName, lua.OpenString},
		{lua.MathLibName, lua.OpenMath},
	}

	for _, library := range libraries {
		run.state.Push(run.state.NewFunction(library.open))
		run.state.Push(lua.LString(library.name))
		run.state.Call(1, 0)
	}

	for _, name := range unsafeGlobals {
		run.state.SetGlobal(name, lua.LNil)
	}

	run.state.SetGlobal("print", run.state.NewFunction(run.print))
	run.state.SetGlobal("require", run.state.NewFunction(run.require))
	run.state.SetGlobal("os", run.state.SetFuncs(run.state.NewTable(), map[string]lua.LGFunction{"time": osTime, "date": osDate, "clock": osClock}))
	text := run.state.GetGlobal(lua.StringLibName).(*lua.LTable)
	text.RawSetString("dump", lua.LNil)
	text.RawSetString("rep", run.state.NewFunction(repeat))
	format := text.RawGetString("format").(*lua.LFunction)
	text.RawSetString("format", run.state.NewFunction(limitedFormat(format.GFunction)))
}

func (run *runtime) print(state *lua.LState) int {
	parts := make([]string, state.GetTop())

	for index := range parts {
		parts[index] = state.ToStringMeta(state.Get(index + 1)).String()
	}

	run.log.write(strings.Join(parts, "\t"))
	return 0
}

func (run *runtime) require(state *lua.LState) int {
	name := strings.ReplaceAll(state.CheckString(1), moduleRoot, "/") + luaExtension

	if !validPath(name) {
		state.ArgError(1, "it must be a module of this plugin")
	}

	if loaded, ok := run.modules[name]; ok {
		state.Push(loaded)
		return 1
	}

	function, err := run.load(name)

	if err != nil {
		state.RaiseError("%s", err.Error())
	}

	run.modules[name] = lua.LTrue
	state.Push(function)
	state.Call(0, 1)

	if value := state.Get(-1); value != lua.LNil {
		run.modules[name] = value
	}

	state.Pop(1)
	state.Push(run.modules[name])
	return 1
}

func repeat(state *lua.LState) int {
	text, count := state.CheckString(1), state.CheckInt(2)

	if count < 1 || text == "" {
		state.Push(lua.LString(""))
		return 1
	}

	if count > maxRepeat/len(text) {
		state.ArgError(2, "the result is too long")
	}

	state.Push(lua.LString(strings.Repeat(text, count)))
	return 1
}

func limitedFormat(format lua.LGFunction) lua.LGFunction {
	return func(state *lua.LState) int {
		if formatWidth.MatchString(state.CheckString(1)) {
			state.ArgError(1, "the width is too large")
		}

		return format(state)
	}
}

func (run *runtime) wantsEvent(name string) bool {
	run.mu.Lock()
	defer run.mu.Unlock()
	_, ok := run.wants[name]
	return ok
}

func (run *runtime) emit(event Event) {
	if !run.wantsEvent(event.Name) {
		return
	}

	run.post(func() {
		if run.host.Locked() {
			return
		}

		for _, handler := range slices.Clone(run.handlers[event.Name]) {
			run.protect(func() error {
				arguments := []lua.LValue{run.sessionValue(event.Session)}

				if event.Name == EventOutput {
					arguments = append(arguments, lua.LString(event.Line))
				}

				return run.invoke(handler, arguments...)
			})
		}
	})
}
