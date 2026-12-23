// Package desktop adds fotosort to the applications of the current user, so
// it can be started with a click.
package desktop

import (
	_ "embed"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// iconSize is the width and height of the icon.
const iconSize = 256

//go:embed icon.png
var icon []byte

// icns wraps the icon for macOS.
func icns() []byte {
	b := append([]byte("icns"), 0, 0, 0, 0)
	binary.BigEndian.PutUint32(b[4:], uint32(len(icon)+16))
	b = append(b, "ic08"...) // PNG with 256 pixels
	b = binary.BigEndian.AppendUint32(b, uint32(len(icon)+8))
	return append(b, icon...)
}

// ico wraps the icon for Windows. A size of 0 stands for 256 pixels.
func ico() []byte {
	b := []byte{0, 0, 1, 0, 1, 0, 0, 0, 0, 0, 1, 0, 32, 0}
	b = binary.LittleEndian.AppendUint32(b, uint32(len(icon)))
	b = binary.LittleEndian.AppendUint32(b, 22)
	return append(b, icon...)
}

// executable returns the real place of the running program.
func executable() (string, error) {
	p, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(p)
}

func write(p string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	if _, err := remove(p); err != nil { // does not follow a link
		return err
	}
	return os.WriteFile(p, data, 0o644)
}

// remove deletes files of an earlier installation. It is not an error if there
// is none.
func remove(paths ...string) (removed bool, err error) {
	for _, p := range paths {
		switch e := os.Remove(p); {
		case e == nil:
			removed = true
		case !errors.Is(e, os.ErrNotExist):
			err = errors.Join(err, fmt.Errorf("cannot remove %s: %w", p, e))
		}
	}
	return removed, err
}
