package splash

import (
	"image"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	className = "WindgateSplash"

	styleTopmost     = 0x8
	styleToolWindow  = 0x80
	styleLayered     = 0x80000
	styleNoActivate  = 0x8000000
	stylePopup       = 0x80000000
	showNoActivate   = 4
	keepPlace        = 0x1 | 0x2 | 0x10
	keepSize         = 0x1 | 0x4 | 0x10
	monitorNearest   = 2
	layeredAlpha     = 0x2
	updateAlpha      = 0x2
	sourceAlpha      = 1
	peekRemove       = 1
	blackBrush       = 4
	arrowCursor      = 32512
	dpiPerMonitor    = ^uintptr(3)
	virtualLeft      = 76
	virtualTop       = 77
	virtualWidth     = 78
	virtualHeight    = 79
	messageActivate  = 0x21
	answerNoActivate = 3
	messageLeft      = 0x201
	messageRight     = 0x204
	attributeCloak   = 13
	attributeBounds  = 9
	roundedBuild     = 22000
	cornerRadius     = 8
	defaultDPI       = 96
	bitsPerPixel     = 32
	stateFullscreen  = 2
	statePresenting  = 4
	opaque           = 255

	frameTime = 16 * time.Millisecond
	readyWait = 3 * time.Second
	lightFade = 260 * time.Millisecond
	dimFade   = 700 * time.Millisecond
)

var (
	user32                 = windows.NewLazySystemDLL("user32.dll")
	gdi32                  = windows.NewLazySystemDLL("gdi32.dll")
	dwmapi                 = windows.NewLazySystemDLL("dwmapi.dll")
	shell32                = windows.NewLazySystemDLL("shell32.dll")
	registerClass          = user32.NewProc("RegisterClassExW")
	createWindow           = user32.NewProc("CreateWindowExW")
	destroyWindow          = user32.NewProc("DestroyWindow")
	defaultProc            = user32.NewProc("DefWindowProcW")
	showWindow             = user32.NewProc("ShowWindow")
	setPosition            = user32.NewProc("SetWindowPos")
	getWindowRect          = user32.NewProc("GetWindowRect")
	monitorFrom            = user32.NewProc("MonitorFromWindow")
	getMonitorInfo         = user32.NewProc("GetMonitorInfoW")
	setLayered             = user32.NewProc("SetLayeredWindowAttributes")
	updateLayered          = user32.NewProc("UpdateLayeredWindow")
	peekMessage            = user32.NewProc("PeekMessageW")
	dispatchMessage        = user32.NewProc("DispatchMessageW")
	loadCursor             = user32.NewProc("LoadCursorW")
	systemMetrics          = user32.NewProc("GetSystemMetrics")
	setDPIContext          = user32.NewProc("SetThreadDpiAwarenessContext")
	windowDPI              = user32.NewProc("GetDpiForWindow")
	setForeground          = user32.NewProc("SetForegroundWindow")
	getDC                  = user32.NewProc("GetDC")
	releaseDC              = user32.NewProc("ReleaseDC")
	createCompatibleDC     = gdi32.NewProc("CreateCompatibleDC")
	deleteDC               = gdi32.NewProc("DeleteDC")
	createSection          = gdi32.NewProc("CreateDIBSection")
	selectObject           = gdi32.NewProc("SelectObject")
	deleteObject           = gdi32.NewProc("DeleteObject")
	stockObject            = gdi32.NewProc("GetStockObject")
	setWindowAttribute     = dwmapi.NewProc("DwmSetWindowAttribute")
	getWindowAttribute     = dwmapi.NewProc("DwmGetWindowAttribute")
	userNotificationStatus = shell32.NewProc("SHQueryUserNotificationState")
)

type point struct{ x, y int32 }

type rect struct{ left, top, right, bottom int32 }

type message struct {
	window         uintptr
	kind           uint32
	wparam, lparam uintptr
	time           uint32
	at             point
	private        uint32
}

type windowClass struct {
	size, style            uint32
	procedure              uintptr
	classExtra, winExtra   int32
	instance, icon, cursor uintptr
	background             uintptr
	menu, name             *uint16
	smallIcon              uintptr
}

type bitmapInfo struct {
	size                uint32
	width, height       int32
	planes, bits        uint16
	compression, bytes  uint32
	perMeterX, perMeter int32
	used, important     uint32
	colors              [1]uint32
}

type monitorInfo struct {
	size       uint32
	area, work rect
	flags      uint32
}

type blend struct{ operation, flags, alpha, format byte }

type Scene struct {
	Length  time.Duration
	Dim     func(elapsed time.Duration) float32
	Paint   func(pixels []byte, size image.Point, corner int, scale float32, elapsed time.Duration)
	Ready   func() bool
	Pressed func()
}

type Splash struct {
	scene    Scene
	window   uintptr
	started  time.Time
	finish   atomic.Bool
	revealed bool
	dim      uintptr
	light    uintptr
	area     rect
	corner   int
	scale    float32
	memory   uintptr
	bitmap   uintptr
	pixels   []byte
}

var (
	current  atomic.Pointer[Splash]
	register = sync.OnceValue(func() bool {
		cursor, _, _ := loadCursor.Call(0, arrowCursor)
		brush, _, _ := stockObject.Call(blackBrush)
		name, _ := windows.UTF16PtrFromString(className)
		class := windowClass{procedure: windows.NewCallback(handle), cursor: cursor, background: brush, name: name}
		class.size = uint32(unsafe.Sizeof(class))
		atom, _, _ := registerClass.Call(uintptr(unsafe.Pointer(&class)))
		return atom != 0
	})
)

func Allowed() bool {
	var state uint32
	result, _, _ := userNotificationStatus.Call(uintptr(unsafe.Pointer(&state)))
	return result != 0 || state < stateFullscreen || state > statePresenting
}

func Hide(window uintptr) {
	cloak(window, 1)
}

func Reveal(window uintptr) {
	cloak(window, 0)
}

func Show(window uintptr, scene Scene) *Splash {
	splash := &Splash{scene: scene, window: window, started: time.Now()}
	go splash.run()
	return splash
}

func (splash *Splash) Started() time.Time {
	return splash.started
}

func (splash *Splash) Finish() {
	splash.finish.Store(true)
}

func cloak(window uintptr, on uint32) {
	setWindowAttribute.Call(window, attributeCloak, uintptr(unsafe.Pointer(&on)), unsafe.Sizeof(on))
}

func (splash *Splash) run() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	previous, _, _ := setDPIContext.Call(dpiPerMonitor)
	defer setDPIContext.Call(previous)
	defer splash.close()

	if !splash.open() {
		return
	}

	for elapsed := time.Duration(0); splash.playing(elapsed); elapsed = time.Since(splash.started) {
		frame := time.Now()
		splash.pump()
		splash.setDim(splash.scene.Dim(elapsed))
		splash.paint(elapsed, opaque)
		time.Sleep(frameTime - time.Since(frame))
	}

	splash.reveal()
	splash.leave()
}

func (splash *Splash) playing(elapsed time.Duration) bool {
	if elapsed >= splash.scene.Length+readyWait {
		return false
	}

	return !splash.scene.Ready() || elapsed < splash.scene.Length && !splash.finish.Load()
}

func (splash *Splash) open() bool {
	if !register() {
		return false
	}

	center(splash.window)

	result, _, _ := getWindowAttribute.Call(splash.window, attributeBounds, uintptr(unsafe.Pointer(&splash.area)), unsafe.Sizeof(splash.area))
	size := splash.size()

	if result != 0 || size.X <= 0 || size.Y <= 0 || !splash.allocate(size) {
		return false
	}

	dpi, _, _ := windowDPI.Call(splash.window)
	splash.scale = max(float32(dpi)/defaultDPI, 1)

	if windows.RtlGetVersion().BuildNumber >= roundedBuild {
		splash.corner = int(cornerRadius * splash.scale)
	}

	current.Store(splash)
	left, top := metric(virtualLeft), metric(virtualTop)
	splash.dim = newLayer(rect{left, top, left + metric(virtualWidth), top + metric(virtualHeight)})
	splash.light = newLayer(splash.area)

	if splash.dim == 0 || splash.light == 0 {
		return false
	}

	splash.setDim(0)
	showWindow.Call(splash.dim, showNoActivate)
	splash.paint(0, opaque)
	showWindow.Call(splash.light, showNoActivate)
	return true
}

func center(window uintptr) {
	var area rect
	monitor, _, _ := monitorFrom.Call(window, monitorNearest)
	info := monitorInfo{}
	info.size = uint32(unsafe.Sizeof(info))
	known, _, _ := getMonitorInfo.Call(monitor, uintptr(unsafe.Pointer(&info)))
	measured, _, _ := getWindowRect.Call(window, uintptr(unsafe.Pointer(&area)))

	if known == 0 || measured == 0 {
		return
	}

	left := info.work.left + (info.work.right-info.work.left-area.right+area.left)/2
	top := info.work.top + (info.work.bottom-info.work.top-area.bottom+area.top)/2
	setPosition.Call(window, 0, uintptr(max(left, info.work.left)), uintptr(max(top, info.work.top)), 0, 0, keepSize)
}

func (splash *Splash) size() image.Point {
	return image.Pt(int(splash.area.right-splash.area.left), int(splash.area.bottom-splash.area.top))
}

func (splash *Splash) allocate(size image.Point) bool {
	splash.memory, _, _ = createCompatibleDC.Call(0)
	info := bitmapInfo{width: int32(size.X), height: int32(-size.Y), planes: 1, bits: bitsPerPixel}
	info.size = uint32(unsafe.Offsetof(info.colors))
	var bits unsafe.Pointer
	splash.bitmap, _, _ = createSection.Call(splash.memory, uintptr(unsafe.Pointer(&info)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)

	if splash.memory == 0 || splash.bitmap == 0 || bits == nil {
		return false
	}

	selectObject.Call(splash.memory, splash.bitmap)
	splash.pixels = unsafe.Slice((*byte)(bits), size.X*size.Y*bitsPerPixel/8)
	return true
}

func newLayer(area rect) uintptr {
	name, _ := windows.UTF16PtrFromString(className)
	window, _, _ := createWindow.Call(styleTopmost|styleToolWindow|styleLayered|styleNoActivate, uintptr(unsafe.Pointer(name)), 0, stylePopup,
		uintptr(area.left), uintptr(area.top), uintptr(area.right-area.left), uintptr(area.bottom-area.top), 0, 0, 0, 0)
	return window
}

func metric(index uintptr) int32 {
	value, _, _ := systemMetrics.Call(index)
	return int32(value)
}

func (splash *Splash) setDim(opacity float32) {
	setLayered.Call(splash.dim, 0, uintptr(min(max(opacity, 0), 1)*opaque), layeredAlpha)
}

func (splash *Splash) paint(elapsed time.Duration, alpha byte) {
	size := splash.size()
	splash.scene.Paint(splash.pixels, size, splash.corner, splash.scale, elapsed)
	extent := point{int32(size.X), int32(size.Y)}
	mix := blend{alpha: alpha, format: sourceAlpha}
	var origin point
	updateLayered.Call(splash.light, 0, 0, uintptr(unsafe.Pointer(&extent)), splash.memory, uintptr(unsafe.Pointer(&origin)), 0, uintptr(unsafe.Pointer(&mix)), updateAlpha)
}

func (splash *Splash) reveal() {
	if splash.revealed {
		return
	}

	splash.revealed = true
	cloak(splash.window, 0)
	setForeground.Call(splash.window)

	if splash.dim != 0 {
		setPosition.Call(splash.dim, splash.window, 0, 0, 0, 0, keepPlace)
	}
}

func (splash *Splash) leave() {
	from := splash.scene.Dim(time.Since(splash.started))

	for start := time.Now(); time.Since(start) < dimFade; time.Sleep(frameTime) {
		splash.pump()
		gone := time.Since(start)
		splash.setDim(from * (1 - float32(gone)/float32(dimFade)))

		if gone < lightFade {
			splash.paint(time.Since(splash.started), byte(opaque*(1-float32(gone)/float32(lightFade))))
			continue
		}

		splash.closeLight()
	}
}

func (splash *Splash) closeLight() {
	if splash.light != 0 {
		destroyWindow.Call(splash.light)
		splash.light = 0
	}
}

func (splash *Splash) close() {
	splash.reveal()
	splash.closeLight()

	if splash.dim != 0 {
		destroyWindow.Call(splash.dim)
	}

	current.Store(nil)
	splash.pixels = nil
	deleteDC.Call(splash.memory)
	deleteObject.Call(splash.bitmap)
}

func (splash *Splash) pump() {
	var next message

	for {
		if found, _, _ := peekMessage.Call(uintptr(unsafe.Pointer(&next)), 0, 0, 0, peekRemove); found == 0 {
			return
		}

		dispatchMessage.Call(uintptr(unsafe.Pointer(&next)))
	}
}

func handle(window uintptr, kind uint32, wparam, lparam uintptr) uintptr {
	switch kind {
	case messageActivate:
		return answerNoActivate
	case messageLeft, messageRight:
		if splash := current.Load(); splash != nil && !splash.revealed {
			splash.Finish()
			splash.scene.Pressed()
		}

		return 0
	}

	result, _, _ := defaultProc.Call(window, uintptr(kind), wparam, lparam)
	return result
}
