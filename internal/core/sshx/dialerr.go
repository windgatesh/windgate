package sshx

import (
	"errors"
	"net"
	"slices"
	"syscall"
)

func Refused(err error) bool {
	return failedWith(err, refusedCodes)
}

func Dropped(err error) bool {
	return failedWith(err, droppedCodes)
}

func unreachable(err error) bool {
	return failedWith(err, unreachableCodes)
}

func timedOut(err error) bool {
	var failure net.Error
	return failedWith(err, timeoutCodes) || (errors.As(err, &failure) && failure.Timeout())
}

func failedWith(err error, codes []syscall.Errno) bool {
	var code syscall.Errno
	return errors.As(err, &code) && slices.Contains(codes, code)
}
