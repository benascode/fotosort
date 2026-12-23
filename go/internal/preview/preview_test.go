package preview

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"

	"github.com/gen2brain/h265/heic"
	"golang.org/x/image/tiff"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// testImage is red in the top left corner and blue elsewhere.
func testImage() image.Image {
	img := image.NewRGBA(image.Rect(0, 0, 800, 400))
	for y := range 400 {
		for x := range 800 {
			img.Set(x, y, color.RGBA{0, 0, 255, 255})
			if x < 200 && y < 200 {
				img.Set(x, y, color.RGBA{255, 0, 0, 255})
			}
		}
	}
	return img
}

func TestRenderPreview(t *testing.T) {
	var jpg, small, tif, hei bytes.Buffer
	must(t, jpeg.Encode(&jpg, testImage(), nil))
	must(t, jpeg.Encode(&small, image.NewRGBA(image.Rect(0, 0, 16, 16)), nil))
	must(t, tiff.Encode(&tif, testImage(), nil))
	must(t, heic.Encode(&hei, testImage(), heic.EncodeOptions{Quality: 80}))
	d := t.TempDir()
	for name, data := range map[string][]byte{
		"a.jpg":  jpg.Bytes(),
		"a.tif":  tif.Bytes(),
		"a.heic": hei.Bytes(),
		"a.nef":  bytes.Join([][]byte{[]byte("raw data"), small.Bytes(), jpg.Bytes(), []byte("more data")}, nil),
	} {
		src, out := filepath.Join(d, name), filepath.Join(d, "out.jpg")
		must(t, os.WriteFile(src, data, 0o644))
		if err := renderPreview(src, out, 400); err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		f, err := os.Open(out)
		must(t, err)
		img, err := jpeg.Decode(f)
		must(t, f.Close())
		must(t, err)
		if img.Bounds().Dx() != 400 || img.Bounds().Dy() != 200 {
			t.Errorf("%s: size %v", name, img.Bounds())
		}
		if r, _, b, _ := img.At(20, 20).RGBA(); r < b {
			t.Errorf("%s: wrong colours", name)
		}
	}
	bad := filepath.Join(d, "bad.heic")
	must(t, os.WriteFile(bad, hei.Bytes()[:hei.Len()/2], 0o644))
	if renderPreview(bad, filepath.Join(d, "bad.jpg"), 400) == nil {
		t.Log("the decoder is lenient with cut files")
	}
}

func TestTurn(t *testing.T) {
	in := image.NewRGBA(image.Rect(0, 0, 3, 2))
	in.Set(0, 0, color.White) // top left corner of the stored image
	for o, want := range map[int]image.Point{1: {0, 0}, 2: {2, 0}, 3: {2, 1}, 4: {0, 1}, 5: {0, 0}, 6: {1, 0}, 7: {1, 2}, 8: {0, 2}} {
		if out := turn(in, o); out.RGBAAt(want.X, want.Y).R != 255 {
			t.Errorf("orientation %d: corner is not at %v", o, want)
		}
	}
}

// rotatedHEIC is 800x400 with a red top left corner on blue, to be shown
// turned to the right.
const rotatedHEIC = "" +
	"AAAAHGZ0eXBoZWljAAAAAG1pZjFoZWljbWlhZgAAAaJtZXRhAAAAAAAAACFoZGxyAAAAAAAAAABwaWN0AAAAAAAAAAAAAAAAAAAAADRpbG9jAA" +
	"AAAERAAAIAAQAAAAABxgABAAAAAAAAASoAAgAAAAAC8AABAAAAAAAAAF4AAAA4aWluZgAAAAAAAgAAABVpbmZlAgAAAAABAABodmMxAAAAABVp" +
	"bmZlAgAAAQACAABFeGlmAAAAAA5waXRtAAAAAAABAAAA4WlwcnAAAADBaXBjbwAAAHlodmNDAQNwAAAAkAAAAAAAWvAA/P34+AAADwNgAAEAGE" +
	"ABDAH//wNwAAADAJAAAAMAAAMAWroCQGEAAQAsQgEBA3AAAAMAkAAAAwAAAwBaoAZCAZFlupJKa5uAhoMCAAADADIAAAMAAhBiAAEAB0QBwXKw" +
	"IkAAAAATY29scm5jbHgAAQANAAaAAAAAFGlzcGUAAAAAAAADIAAAAZAAAAAQcGl4aQAAAAADCAgIAAAACWlyb3QDAAAAGGlwbWEAAAAAAAAAAQ" +
	"ABBYECAwSFAAAAGmlyZWYAAAAAAAAADmNkc2MAAgABAAEAAAGQbWRhdAAAASYoAa8TgOaocNP//iaUf/0654fp5dLSeb2Q7muztmBFLbuqDdw4" +
	"/7WoR5ns/4WAuksKY0s+z4AB+gAGIAAAAwAAAwAAAwAAAwAAAwAAAwAAAwAAAwDXELfAAAADAAADAAADAAADAAADAAADAAADAAADAADUNSJwAA" +
	"ADAAADAAADAAADAAADAAADAAXJ8AtP///1uEjgrx/FnB8EzvKct4hkg9jQuh/U561qAhkALReR8bb4mV4AAAMAAAMAAAMAAAMAAAMAAAMAAAMA" +
	"AAMAAAMAAAMAAAMAAAMAAAMAAAMAAAMAAAMAAAMAAAMAAAMAAAMAAAMAAAMAAAMAAAMAAAMAAAMAAAMAAAMAAAMAAAMAAAMAAAMAAAMAAAMAAA" +
	"MAAAMAAAMAAoYAAAAATU0AKgAAAAgABQESAAMAAAABAAYAAAEaAAUAAAABAAAASgEbAAUAAAABAAAAUgEoAAMAAAABAAEAAAITAAMAAAABAAEA" +
	"AAAAAAAAAAABAAAAAQAAAAEAAAAB"

func TestRotatedHEIC(t *testing.T) {
	data, err := base64.StdEncoding.DecodeString(rotatedHEIC)
	must(t, err)
	src, out := filepath.Join(t.TempDir(), "a.heic"), filepath.Join(t.TempDir(), "out.jpg")
	must(t, os.WriteFile(src, data, 0o644))
	must(t, renderPreview(src, out, 400))
	b, err := os.ReadFile(out)
	must(t, err)
	img, err := jpeg.Decode(bytes.NewReader(b))
	must(t, err)
	if r, _, b, _ := img.At(180, 20).RGBA(); img.Bounds().Dx() != 200 || r < b {
		t.Errorf("not turned: %v", img.Bounds())
	}
}
