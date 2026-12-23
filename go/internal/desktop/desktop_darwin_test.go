package desktop

import (
	"os"
	"path/filepath"
	"testing"
)

// The tests must not touch the applications of this computer.
func TestMain(m *testing.M) {
	d, err := os.MkdirTemp("", "fotosort")
	if err != nil {
		panic(err)
	}
	shared = filepath.Join(d, "Applications")
	code := m.Run()
	_ = os.RemoveAll(d)
	os.Exit(code)
}
