// Package preview creates small images of photos and videos for the browser.
package preview

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"time"

	"github.com/benascode/fotosort/go/internal/media"
)

// ErrNone means that a file cannot be shown.
var ErrNone = errors.New("no preview available")

// native lists the formats every browser displays without help.
var native = media.Set("jpg jpeg jpe png gif webp avif bmp")

// Thumbnailer creates previews and keeps them in the cache of the user.
type Thumbnailer struct {
	dir    string
	ffmpeg string
	slots  chan struct{}
}

// New prepares the cache.
func New() (*Thumbnailer, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		cache = os.TempDir()
	}
	t := &Thumbnailer{dir: filepath.Join(cache, "fotosort"), slots: make(chan struct{}, max(2, runtime.NumCPU()/2))}
	if runtime.GOOS != "darwin" {
		if p, err := exec.LookPath("ffmpeg"); err == nil {
			t.ffmpeg = p
		}
	}
	return t, os.MkdirAll(t.dir, 0o700)
}

// Get returns the path of an image of about px pixels that a browser can show.
func (t *Thumbnailer) Get(ctx context.Context, src, id string, video bool, px int) (string, error) {
	st, err := os.Stat(src)
	if err != nil {
		return "", err
	}
	out := filepath.Join(t.dir, fmt.Sprintf("%s-%x-%x-%d.jpg", id, st.Size(), st.ModTime().UnixNano(), px))
	if _, err := os.Stat(out); err == nil {
		return out, nil
	}
	select {
	case t.slots <- struct{}{}:
		defer func() { <-t.slots }()
	case <-ctx.Done():
		return "", ctx.Err()
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	work, err := os.MkdirTemp(t.dir, "work-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(work)
	tmp := filepath.Join(work, "thumb.jpg")
	if t.create(ctx, src, work, tmp, video, px) {
		return out, os.Rename(tmp, out)
	}
	if !video && ctx.Err() == nil && (px <= 400 || !native[media.Ext(filepath.ToSlash(src))]) && renderPreview(src, tmp, px) == nil {
		return out, os.Rename(tmp, out)
	}
	if native[media.Ext(filepath.ToSlash(src))] {
		return src, nil
	}
	if !video && t.convert(ctx, src, tmp, px) {
		return out, os.Rename(tmp, out)
	}
	return "", ErrNone
}

// made runs a command and tells whether it wrote the file.
func made(file string, cmd *exec.Cmd) bool {
	if cmd.Run() != nil {
		return false
	}
	st, err := os.Stat(file)
	return err == nil && st.Size() > 0
}

func (t *Thumbnailer) create(ctx context.Context, src, work, tmp string, video bool, px int) bool {
	size := strconv.Itoa(px)
	if runtime.GOOS == "darwin" {
		toJPEG := func(in string) bool {
			return made(tmp, exec.CommandContext(ctx, "/usr/bin/sips", "-s", "format", "jpeg", "-s", "formatOptions", "75", "-Z", size, in, "--out", tmp))
		}
		if !video && toJPEG(src) {
			return true
		}
		if exec.CommandContext(ctx, "/usr/bin/qlmanage", "-t", "-s", size, "-o", work, src).Run() != nil {
			return false
		}
		return toJPEG(filepath.Join(work, filepath.Base(src)+".png"))
	}
	return video && t.convert(ctx, src, tmp, px)
}

// convert uses ffmpeg, if it is installed, for everything else.
func (t *Thumbnailer) convert(ctx context.Context, src, tmp string, px int) bool {
	if t.ffmpeg == "" {
		return false
	}
	scale := fmt.Sprintf("scale='min(%d,iw)':'min(%d,ih)':force_original_aspect_ratio=decrease", px, px)
	return made(tmp, exec.CommandContext(ctx, t.ffmpeg, "-v", "error", "-y", "-protocol_whitelist", "file", "-i", "file:"+src, "-frames:v", "1", "-vf", scale, tmp))
}
