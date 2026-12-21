//go:build !windows

package config

import "syscall"

// processAlive reports whether pid refers to a live process. Signal 0 performs
// an existence/permission check without delivering a signal.
func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, syscall.Signal(0))
	return err == nil || err == syscall.EPERM
}
