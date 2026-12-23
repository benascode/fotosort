package library

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

const errorSharingViolation = syscall.Errno(32)

// Lock reserves a destination until the file it is closed or the process ends: it is opened
// without sharing, so nobody else can open it.
func Lock(dst string) (*os.File, error) {
	path := filepath.Join(dst, stateDir, "lock")
	long := path // the prefix lifts the limit of 260 characters
	if share, ok := strings.CutPrefix(path, `\\`); !ok {
		long = `\\?\` + path
	} else if !strings.HasPrefix(path, `\\?\`) {
		long = `\\?\UNC\` + share
	}
	p, err := syscall.UTF16PtrFromString(long)
	if err != nil {
		return nil, err
	}
	h, err := syscall.CreateFile(p, syscall.GENERIC_READ|syscall.GENERIC_WRITE, 0, nil,
		syscall.OPEN_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if errors.Is(err, errorSharingViolation) {
		return nil, ErrLocked
	}
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(h), path), nil
}
