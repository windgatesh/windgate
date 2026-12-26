package keyboard

import "golang.org/x/sys/windows"

const (
	virtualToScan = 0
	specialDevice = 0xf000
	wordBits      = 16
	wordMask      = 0xffff
)

var (
	user32           = windows.NewLazySystemDLL("user32.dll")
	getLayout        = user32.NewProc("GetKeyboardLayout")
	getForeground    = user32.NewProc("GetForegroundWindow")
	getWindowThread  = user32.NewProc("GetWindowThreadProcessId")
	mapVirtualKeyExW = user32.NewProc("MapVirtualKeyExW")
)

var punctuation = map[string]uintptr{
	";": 0xba, "+": 0xbb, ",": 0xbc, "-": 0xbd, ".": 0xbe, "/": 0xbf, "`": 0xc0, "[": 0xdb, "\\": 0xdc, "]": 0xdd, "'": 0xde,
}

type Layout struct {
	ID     uint32
	handle uintptr
}

func Current() Layout {
	window, _, _ := getForeground.Call()
	thread, _, _ := getWindowThread.Call(window, 0)
	handle, _, _ := getLayout.Call(thread)
	return Layout{ID: layoutID(handle), handle: handle}
}

func layoutID(handle uintptr) uint32 {
	language := uint32(handle & wordMask)
	device := uint32(handle>>wordBits) & wordMask

	if device == 0 || device&specialDevice == specialDevice {
		return language
	}

	return device
}

func (layout Layout) Scancode(name string) (byte, bool) {
	virtual, ok := punctuation[name]

	if !ok && len(name) == 1 && (name[0] >= '0' && name[0] <= '9' || name[0] >= 'A' && name[0] <= 'Z') {
		virtual, ok = uintptr(name[0]), true
	}

	if !ok {
		return 0, false
	}

	code, _, _ := mapVirtualKeyExW.Call(virtual, virtualToScan, layout.handle)
	return byte(code), code != 0
}
