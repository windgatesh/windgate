package desktop

import (
	"context"
	"image"
	"net/url"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	gioapp "gioui.org/app"
	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/x/explorer"
	"github.com/windgatesh/glyphs"

	"github.com/windgatesh/windgate/internal/common/block"
	"github.com/windgatesh/windgate/internal/common/fonts"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/common/theme"
	"github.com/windgatesh/windgate/internal/common/toast"
	"github.com/windgatesh/windgate/internal/core/accountsync"
	"github.com/windgatesh/windgate/internal/core/config"
	"github.com/windgatesh/windgate/internal/core/launch"
	"github.com/windgatesh/windgate/internal/core/session"
	"github.com/windgatesh/windgate/internal/core/transfer"
	"github.com/windgatesh/windgate/internal/core/tunnel"
	"github.com/windgatesh/windgate/internal/core/vault"
	"github.com/windgatesh/windgate/internal/desktop/base"
	"github.com/windgatesh/windgate/internal/desktop/dialogs"
	"github.com/windgatesh/windgate/internal/desktop/onboarding"
	"github.com/windgatesh/windgate/internal/desktop/palette"
	"github.com/windgatesh/windgate/internal/desktop/settings"
	"github.com/windgatesh/windgate/internal/desktop/welcome"
	"github.com/windgatesh/windgate/internal/platform/motion"
	"github.com/windgatesh/windgate/internal/platform/open"
	"github.com/windgatesh/windgate/internal/platform/shell"
)

type (
	Context    = layout.Context
	Dimensions = layout.Dimensions
)

const (
	appName      = "Windgate"
	windowWidth  = 1280
	windowHeight = 800
	minWidth     = 640
	minHeight    = 420
	transferFile = "transfers.json"
	editsDir     = "edits"
)

type App struct {
	win         *gioapp.Window
	view        uintptr
	termImage   termImage
	settingsTab pageTab
	pluginTab   pageTab
	explorer    *explorer.Explorer
	kit         *kit.Kit
	shaper      *text.Shaper
	face        font.Font
	glyphs      *glyphs.Set

	settings config.Settings
	vault    *vault.Vault
	profiles []shell.Profile

	ws        workspace
	tools     tools
	chrome    chrome
	welcome   *welcome.Screen
	arriving  bool
	entrance  entrance
	lockLogo  block.Shape
	palette   *palette.Palette
	toasts    toast.Stack
	tunnels   *tunnel.Manager
	transfers *transfer.Queue
	cloud     *accountsync.Syncer

	conflictsSeen string

	modal       base.Modal
	leaving     base.Modal
	leaveAt     time.Time
	docked      [2]base.Modal
	prompts     promptQueue
	passes      passphrases
	lock        lockScreen
	dissolve    dissolve
	recolor     recolor
	autoLock    autoLock
	taskbar     taskbar
	started     time.Time
	restored    bool
	drops       chan []string
	launches    chan launch.Request
	stopListen  func()
	dragOver    atomic.Bool
	extKeys     chan string
	snipKeys    snippetKeys
	frames      frameClock
	clips       chan serverClip
	allowedClip *serverClip

	immersive  immersive
	maximized  bool
	fullscreen bool
	closing    bool
	quitting   base.Modal
	hideAddrs  atomic.Bool
	autoUpdate atomic.Bool
	updates    updater
	keepAlive  atomic.Int64
	rate       trafficRate
	vaultRev   uint64
	mu         sync.Mutex

	protecting *dialogs.Form

	triggerSrc   []vault.Trigger
	triggers     []compiledTrigger
	triggerFired map[triggerKey]time.Time
	revealing    *Pane

	plugged plugged
}

func Run(args []string) error {
	store, err := vault.Open()

	if err != nil {
		return err
	}

	app := &App{
		win:      new(gioapp.Window),
		settings: config.Load(),
		vault:    store,
		profiles: shell.Detect(),
		drops:    make(chan []string, 8),
		extKeys:  make(chan string, 8),
		clips:    make(chan serverClip, 4),
		launches: make(chan launch.Request, 8),
	}
	app.syncLive()
	kit.SetStill(motion.Reduced())
	app.shaper, app.face = fonts.Load()
	app.glyphs, _ = fonts.Glyphs(app.settings.TerminalFont)
	settings.ReloadSchemes()
	app.startPlugins()
	app.kit = kit.New(app.buildTheme(), app.shaper)
	app.explorer = explorer.NewExplorer(app.win)
	app.tunnels = app.newTunnels()
	app.transfers = transfer.New(app.Invalidate)
	app.cloud = accountsync.New(store, app.Invalidate)

	if dir, err := config.Dir(); err == nil {
		app.transfers.Persist(filepath.Join(dir, transferFile))
	}

	app.tools.init(app)

	if dir, err := config.Dir(); err == nil {
		app.tools.sftp.RestoreEdits(filepath.Join(dir, editsDir))
	}

	app.ws.onShow = app.hidePage
	app.ws.onDrop = app.tabDropped
	app.started = time.Now()
	app.welcome = welcome.New(app)
	app.palette = palette.New(app.kit, app.paletteEntries, app.paletteQuick, app.ws.focusActive)

	if !app.settings.Onboarded {
		app.Open(onboarding.New(app))
		app.prepareArrival()
	}

	app.toasts.OnChange(app.Invalidate)
	app.loadTermImage()

	app.win.Option(
		gioapp.Title(appName),
		gioapp.Size(unit.Dp(windowWidth), unit.Dp(windowHeight)),
		gioapp.MinSize(unit.Dp(minWidth), unit.Dp(minHeight)),
		gioapp.Decorated(false),
	)

	app.startUpdates()

	go app.watchMarket()

	app.startAutoLock()
	app.cloud.Start(context.Background())
	app.startTaskbar()
	app.startLaunches(args)
	return app.loop()
}

func (app *App) loop() error {
	for {
		ev := app.win.Event()
		app.explorer.ListenEvents(ev)

		switch value := ev.(type) {
		case gioapp.DestroyEvent:
			app.shutdown()
			app.applyUpdate()
			return value.Err
		case *gioapp.ClosingEvent:
			if app.confirmClose() {
				value.Abort()
			}
		case gioapp.ConfigEvent:
			app.maximized = value.Config.Mode == gioapp.Maximized
			app.fullscreen = value.Config.Mode == gioapp.Fullscreen
			app.trackFullscreen(value.Config.Mode)
			app.configured()
		case gioapp.ViewEvent:
			app.attachView(value)
		case gioapp.FrameEvent:
			gtx := gioapp.NewContext(app.dissolve.begin(), value)
			app.compose(gtx)
			value.Frame(gtx.Ops)
		}
	}
}

func (app *App) compose(gtx Context) {
	macro := op.Record(gtx.Ops)
	locked := app.frame(gtx)
	scene := macro.Stop()
	app.dissolve.window = theme.Solid(app.th().Window)
	app.dissolve.finish(gtx, scene, locked)
	app.enter(gtx)
}

func (app *App) confirmClose() bool {
	if app.closing || !app.settings.ConfirmClose || app.vault.Locked() {
		return false
	}

	if app.quitting != nil && app.modal == app.quitting {
		return true
	}

	var remote []string

	for _, tab := range app.ws.tabs {
		for _, pane := range tab.root.panes(nil) {
			if st, _ := pane.sess.State(); pane.remote() && st == session.Connected {
				remote = append(remote, pane.sess.Title())
			}
		}
	}

	tunnels := app.tunnels.Active()

	if len(remote) == 0 && tunnels == 0 {
		return false
	}

	confirm := dialogs.NewConfirm(app.kit, "Quit Windgate?", quitMessage(remote, tunnels), "Quit", func() {
		app.closing = true
		app.win.Perform(system.ActionClose)
	})
	confirm.Kind, confirm.Enter = kit.Primary, true
	app.quitting = confirm
	app.Open(confirm)
	app.Invalidate()
	return true
}

func (app *App) shutdown() {
	if app.stopListen != nil {
		app.stopListen()
	}

	app.stopTaskbar()
	app.plugged.manager.Close()
	app.saveTabs()
	app.tools.sftp.Close()
	app.ws.closeAll()
	app.tunnels.StopAll()
	config.Save(app.settings)
}

func (app *App) Invalidate() {
	app.win.Invalidate()
}

func (app *App) th() *theme.Theme {
	return app.kit.Th
}

var Frames atomic.Int64

func (app *App) frame(gtx Context) bool {
	Frames.Add(1)
	app.frames.begin(time.Now())
	app.syncTaskbar()
	app.stepRecolor(gtx)

	if app.vault.Locked() {
		app.lockedFrame(gtx)
		return true
	}

	if app.dissolve.locked {
		app.unlocked()
	}

	app.watchConflicts()

	select {
	case paths := <-app.drops:
		app.handleDrop(paths)
	case name := <-app.extKeys:
		if app.modal == nil {
			app.runSnippetKey(name)
		}
	default:
	}

	if _, intro := app.modal.(*onboarding.Intro); !intro && (app.modal == nil || app.modal == app.protecting) {
		if app.modal == nil {
			app.protecting = nil
		}

		app.requireProtection()
	}

	app.handleShortcuts(gtx)
	app.ws.reap(app)
	app.applyServerCopies(gtx)
	app.restoreTabs()
	app.handleLaunches()
	app.revealPending()
	app.syncPlugins(gtx)
	app.checkFullscreen()

	if app.vault.Locked() {
		app.lockedFrame(gtx)
		return true
	}

	app.syncVault()

	gtx.Constraints.Min = gtx.Constraints.Max
	app.kit.ReadPointer(gtx)
	app.kit.HideIPs = app.hideAddrs.Load()

	app.underModal(gtx)
	app.layoutModal(gtx)
	app.systemLock()
	app.idleLock(gtx)
	app.kit.TrackPointer(gtx)

	if app.vault.Revision() != app.vaultRev {
		gtx.Execute(op.InvalidateCmd{})
	}

	return false
}

func (app *App) underModal(gtx Context) {
	intro, welcome := app.modal.(*onboarding.Intro)

	if welcome && intro.Leaving() {
		app.welcome.Arrive(intro.SettleAt())
		macro := op.Record(gtx.Ops)
		defer func() { intro.Behind(macro.Stop()) }()
	}

	if !welcome || intro.Leaving() {
		app.chrome.shell(app, gtx)

		app.dropOverlay(gtx)
	}

	app.layFloor(gtx, !welcome)
	_, asking := app.modal.(*dialogs.Confirm)
	app.toasts.Tuck(asking)
	app.toasts.Layout(gtx, app.kit)
	app.palette.Layout(gtx)
}

func (app *App) layFloor(gtx Context, shell bool) {
	size := gtx.Constraints.Max
	area, fill := image.Rectangle{Min: image.Pt(0, size.Y), Max: size}, app.th().Window

	if shell && !app.immersive.on {
		left, floor := app.palette.Area.Min.X, app.chrome.floor
		area = image.Rect(left, size.Y-floor.Y, left+floor.X, size.Y)
		fill = app.th().Sheet
	}

	if shell && app.showingTerminal() {
		fill = app.th().Background
	}

	app.kit.Floor = kit.Floor{Area: area, Fill: fill}
}

func (app *App) lockedFrame(gtx Context) {
	app.syncVault()
	app.layFloor(gtx, false)
	app.ws.reap(app)
	gtx.Constraints.Min = gtx.Constraints.Max
	app.kit.ReadPointer(gtx)
	app.lockLayout(gtx)
	app.toasts.Layout(gtx, app.kit)
	app.kit.TrackPointer(gtx)
}

func (app *App) syncVault() {
	rev := app.vault.Revision()

	if rev == app.vaultRev {
		return
	}

	app.vaultRev = rev
	app.tools.refresh(app)
	app.applyTriggers()
}

func (app *App) layoutModal(gtx Context) {
	if app.modal == nil {
		if prompt := app.prompts.peek(); prompt != nil {
			app.modal = prompt
		}
	}

	if modal := app.leaving; modal != nil {
		if progress := float32(gtx.Now.Sub(app.leaveAt)) / float32(dialogExit); progress < 1 && modal != app.modal {
			app.kit.Exit = max(1-progress, 0.001)
			modal.Layout(gtx.Disabled())
			app.kit.Exit = 0
			gtx.Execute(op.InvalidateCmd{})
		} else {
			app.leaving = nil
		}
	}

	if app.modal == nil {
		return
	}

	modal := app.modal

	if !modal.Layout(gtx) {
		return
	}

	if _, intro := modal.(*onboarding.Intro); !intro {
		app.leaving, app.leaveAt = modal, gtx.Now
	}

	if app.modal == modal {
		app.modal = nil
		app.ws.focusActive()
	}
}

func (app *App) Open(modal base.Modal) {
	app.palette.Close()
	app.modal = modal
}

const dialogExit = 220 * time.Millisecond

var appShortcutKeys = []key.Name{"P", "T", "W", "D", "E", "N", "L", "B"}

var shortcuts = shortcutFilters()

func openURL(raw string) bool {
	link, err := url.Parse(raw)

	if err != nil || (link.Scheme != "http" && link.Scheme != "https") || link.Host == "" {
		return false
	}

	return open.URL(link.String()) == nil
}

func moveArea(gtx Context, size image.Point) {
	defer clipRect(gtx, size).Pop()
	system.ActionInputOp(system.ActionMove).Add(gtx.Ops)
}
