//go:build unix

package cli

import "syscall"

// detached keeps the process alive when the terminal is closed.
func detached() *syscall.SysProcAttr { return &syscall.SysProcAttr{Setsid: true} }
