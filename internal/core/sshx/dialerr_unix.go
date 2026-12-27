//go:build !windows

package sshx

import "syscall"

var (
	refusedCodes     = []syscall.Errno{syscall.ECONNREFUSED}
	droppedCodes     = []syscall.Errno{syscall.ECONNRESET, syscall.EPIPE, syscall.ECONNABORTED}
	unreachableCodes = []syscall.Errno{syscall.ENETUNREACH, syscall.EHOSTUNREACH}
	timeoutCodes     = []syscall.Errno{syscall.ETIMEDOUT}
)
