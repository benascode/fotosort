package desktop

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestIcon(t *testing.T) {
	c, err := png.DecodeConfig(bytes.NewReader(icon))
	if err != nil || c.Width != iconSize || c.Height != iconSize {
		t.Errorf("%dx%d, %v", c.Width, c.Height, err)
	}
	if !bytes.HasSuffix(icns(), icon) || !bytes.HasSuffix(ico(), icon) || len(ico()) != len(icon)+22 {
		t.Error("the icon is not wrapped correctly")
	}
}

func TestInstall(t *testing.T) {
	d := t.TempDir()
	for _, v := range []string{"HOME", "XDG_DATA_HOME", "AppData", "LocalAppData"} {
		t.Setenv(v, filepath.Join(d, v))
	}
	for range 2 { // the second time is an update
		p, err := Install("v1.2.3")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(p); err != nil {
			t.Error(err)
		}
		if runtime.GOOS == "linux" {
			b, err := os.ReadFile(p)
			if err != nil || !strings.Contains(string(b), `.test" start -background`) {
				t.Errorf("%s, %v", b, err)
			}
		}
	}
	for _, want := range []bool{true, false} {
		if got, err := Uninstall(); got != want || err != nil {
			t.Errorf("removed: %v, %v", got, err)
		}
	}
}
