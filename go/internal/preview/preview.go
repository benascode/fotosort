package preview

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/png" // registers the decoder
	"math"
	"os"
	"path/filepath"

	"github.com/benascode/fotosort/go/internal/media"
	"github.com/gen2brain/h265/heic"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/tiff" // registers the decoder
)

const maxPreviewFile = 512 << 20

// renderPreview writes a JPEG of at most px pixels per side without the help
// of other programs.
func renderPreview(src, out string, px int) (err error) {
	defer func() { // damaged files must not stop the program
		if r := recover(); r != nil {
			err = fmt.Errorf("damaged image: %v", r)
		}
	}()
	st, err := os.Stat(src)
	if err != nil {
		return err
	}
	if st.Size() > maxPreviewFile {
		return ErrNone
	}
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	e := media.Ext(filepath.ToSlash(src))
	if media.Raw[e] {
		if b = largestJPEG(b); b == nil {
			return ErrNone
		}
	}
	var img image.Image
	turned := false
	if len(b) > 12 && media.IsBoxType(b[4:8]) {
		if c, err := heic.DecodeConfig(bytes.NewReader(b)); err != nil {
			return err
		} else if tooLarge(c) {
			return ErrNone
		}
		// Panics in other goroutines could not be recovered.
		img, err = heic.Decode(bytes.NewReader(b), heic.Options{Threads: 1, AutoRotate: true})
		turned = true // the decoder applies the rotation
	} else {
		if c, _, err := image.DecodeConfig(bytes.NewReader(b)); err != nil {
			return err
		} else if tooLarge(c) {
			return ErrNone
		}
		img, _, err = image.Decode(bytes.NewReader(b))
	}
	if err != nil {
		return err
	}
	small := shrink(img, px)
	if !turned {
		if m, err := media.Read(src); err == nil {
			small = turn(small, m.Orientation)
		}
	}
	f, err := os.Create(out)
	if err != nil {
		return err
	}
	return errors.Join(jpeg.Encode(f, small, &jpeg.Options{Quality: 80}), f.Close())
}

func tooLarge(c image.Config) bool { return c.Width <= 0 || c.Height <= 0 || c.Width > 200e6/c.Height }

// largestJPEG finds the preview that cameras embed in raw files.
func largestJPEG(b []byte) []byte {
	var best []byte
	pixels := 0
	for {
		i := bytes.Index(b, []byte{0xFF, 0xD8, 0xFF})
		if i < 0 {
			return best
		}
		b = b[i:]
		if c, err := jpeg.DecodeConfig(bytes.NewReader(b)); err == nil && c.Width*c.Height > pixels {
			best, pixels = b, c.Width*c.Height
		}
		b = b[3:]
	}
}

func shrink(img image.Image, px int) *image.RGBA {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	f := math.Min(1, float64(px)/float64(max(w, h)))
	out := image.NewRGBA(image.Rect(0, 0, max(1, int(math.Round(float64(w)*f))), max(1, int(math.Round(float64(h)*f)))))
	draw.Draw(out, out.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.CatmullRom.Scale(out, out.Bounds(), img, img.Bounds(), draw.Over, nil)
	return out
}

// turn applies an EXIF orientation.
func turn(in *image.RGBA, orientation int) *image.RGBA {
	if orientation < 2 || orientation > 8 {
		return in
	}
	w, h := in.Rect.Dx(), in.Rect.Dy()
	size := image.Rect(0, 0, w, h)
	if orientation >= 5 {
		size = image.Rect(0, 0, h, w)
	}
	out := image.NewRGBA(size)
	for y := range h {
		for x := range w {
			nx, ny := x, y
			switch orientation {
			case 2:
				nx = w - 1 - x
			case 3:
				nx, ny = w-1-x, h-1-y
			case 4:
				ny = h - 1 - y
			case 5:
				nx, ny = y, x
			case 6:
				nx, ny = h-1-y, x
			case 7:
				nx, ny = h-1-y, w-1-x
			case 8:
				nx, ny = y, w-1-x
			}
			out.SetRGBA(nx, ny, in.RGBAAt(x, y))
		}
	}
	return out
}
