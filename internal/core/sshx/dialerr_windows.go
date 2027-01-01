package sshx

import (
	"syscall"

	"golang.org/x/sys/windows"
)

var (
	refusedCodes     = []syscall.Errno{windows.WSAECONNREFUSED}
	droppedCodes     = []syscall.Errno{windows.WSAECONNRESET, windows.WSAECONNABORTED}
	unreachableCodes = []syscall.Errno{windows.WSAENETUNREACH, windows.WSAEHOSTUNREACH}
	timeoutCodes     = []syscall.Errno{windows.WSAETIMEDOUT}
)
