package library

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/benascode/fotosort/go/internal/media"
)

// ErrLocked means that another fotosort uses the destination.
var ErrLocked = errors.New("fotosort is already running for this destination")

// DefaultDestination is next to the photo folder.
func DefaultDestination(src string) string {
	if media.IsLibrary(src) {
		src = strings.TrimSuffix(src, filepath.Ext(src))
	}
	return src + "-sorted"
}

// CheckFolders returns absolute paths and creates the destination.
func CheckFolders(src, dst string) (string, string, error) {
	src, err := filepath.Abs(src)
	if err != nil {
		return "", "", err
	}
	if src, err = filepath.EvalSymlinks(src); err != nil {
		return "", "", err
	}
	if st, err := os.Stat(src); err != nil {
		return "", "", err
	} else if !st.IsDir() {
		return "", "", fmt.Errorf("%s is not a folder", src)
	}
	if dst == "" {
		dst = DefaultDestination(src)
	}
	if dst, err = filepath.Abs(dst); err != nil {
		return "", "", err
	}
	if filepath.Dir(src) == src {
		return "", "", errors.New("please choose a folder instead of a whole drive")
	}
	nested := errors.New("the photo folder and the destination must not contain each other")
	if inside(dst, src) || inside(src, dst) {
		return "", "", nested
	}
	if err := os.MkdirAll(filepath.Join(dst, stateDir), 0o755); err != nil {
		return "", "", err
	}
	// Checked again with links resolved.
	if dst, err = filepath.EvalSymlinks(dst); err != nil {
		return "", "", err
	}
	if inside(dst, src) || inside(src, dst) {
		return "", "", nested
	}
	return src, dst, nil
}

func inside(p, dir string) bool {
	if runtime.GOOS != "linux" { // case-insensitive file systems
		p, dir = strings.ToLower(p), strings.ToLower(dir)
	}
	rel, err := filepath.Rel(dir, p)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
