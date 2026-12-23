package preview

import (
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// TestMacPreviews runs the real macOS tools, including a HEIC file.
func TestMacPreviews(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("needs macOS")
	}
	d := t.TempDir()
	img := image.NewRGBA(image.Rect(0, 0, 1200, 900))
	for i := range 900 {
		img.Set(i, i, color.RGBA{255, 0, 0, 255})
	}
	src := filepath.Join(d, "a photo.png")
	f, err := os.Create(src)
	must(t, err)
	must(t, png.Encode(f, img))
	must(t, f.Close())
	heic := filepath.Join(d, "a photo.heic")
	if out, err := exec.Command("/usr/bin/sips", "-s", "format", "heic", src, "--out", heic).CombinedOutput(); err != nil {
		t.Fatalf("sips: %v %s", err, out)
	}
	th := &Thumbnailer{dir: t.TempDir(), slots: make(chan struct{}, 1)}
	for _, p := range []string{src, heic} {
		out, err := th.Get(t.Context(), p, filepath.Ext(p)[1:], false, 400)
		must(t, err)
		f, err := os.Open(out)
		must(t, err)
		c, err := jpeg.DecodeConfig(f)
		must(t, f.Close())
		if err != nil || c.Width != 400 || c.Height != 300 {
			t.Errorf("%s: %dx%d, %v", p, c.Width, c.Height, err)
		}
	}
}
