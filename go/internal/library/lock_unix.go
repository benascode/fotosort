//go:build unix

package library

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
)

// Lock reserves a destination until the file it is closed or the process ends.
func Lock(dst string) (*os.File, error) {
	path := filepath.Join(dst, stateDir, "lock")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		_ = f.Close()
		return nil, ErrLocked
	}
	// Some network drives cannot lock. That is no reason to stop.
	if err != nil && !errors.Is(err, errors.ErrUnsupported) && !errors.Is(err, syscall.ENOLCK) {
		_ = f.Close()
		return nil, err
	}
	return f, nil
}
