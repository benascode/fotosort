package library

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/benascode/fotosort/go/internal/media"
)

// Source tells where the date of an asset comes from.
type Source string

// Sources from the most to the least reliable one.
const (
	SourceMeta   Source = "metadata"
	SourceName   Source = "filename"
	SourceEdited Source = "modified" // EXIF DateTime only
	SourceManual Source = "manual"
	SourceNone   Source = ""
)

// File is one file of an asset. Rel is slash separated, relative to the source.
type File struct {
	Rel   string
	Size  int64
	MTime int64 // Unix nanoseconds
}

// Asset is a photo or video with the files that belong to it, for example the
// movie of a Live Photo, the raw file of a JPEG, or an XMP sidecar.
type Asset struct {
	ID       string
	Files    []File // the first one is shown in the browser
	Video    bool
	Time     time.Time
	HasTime  bool // false if only the day is known
	Source   Source
	MTime    time.Time      // wall clock
	Scanned  time.Time      // date of digitization if the asset is a scan
	utc      time.Time      // set if only this is known and not the local time
	offset   *time.Duration // of the local time from UTC, if known
	Lat, Lon float64
	HasGPS   bool
}

// Key identifies an asset by its first file.
func (a *Asset) Key() string { return a.Files[0].Rel }

// ScanResult is the content of the photo folder.
type ScanResult struct {
	Assets     []*Asset // without duplicates, oldest first
	Duplicates map[string]string
	Ignored    []string // files that are neither photo nor video
	Problems   []string
}

// scan reads the source. Among duplicates, files the user already dealt with
// are preferred.
func scan(src string, known func(rel string) bool, progress func(done, total int)) (*ScanResult, error) {
	res := &ScanResult{Duplicates: map[string]string{}}
	var items []*Asset
	var sidecars []File
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p == src {
				return err
			}
			res.Problems = append(res.Problems, err.Error())
			return nil
		}
		if p == src {
			return nil
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if strings.HasPrefix(d.Name(), ".") {
			if d.Name() != ".DS_Store" && !strings.HasPrefix(d.Name(), "._") { // macOS bookkeeping
				res.Ignored = append(res.Ignored, rel)
			}
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if media.IsLibrary(path.Dir(filepath.ToSlash(p))) && !strings.EqualFold(d.Name(), "originals") && !strings.EqualFold(d.Name(), "Masters") {
				return filepath.SkipDir // previews and databases
			}
			return nil
		}
		if media.IsLibrary(path.Dir(filepath.ToSlash(p))) {
			return nil
		}
		e := media.Ext(rel)
		if !d.Type().IsRegular() || !media.Photo[e] && !media.Video[e] && !media.Sidecar[e] {
			res.Ignored = append(res.Ignored, rel)
			return nil
		}
		st, err := d.Info()
		if err != nil {
			res.Problems = append(res.Problems, err.Error())
			return nil
		}
		f := File{Rel: rel, Size: st.Size(), MTime: st.ModTime().UnixNano()}
		if media.Sidecar[e] {
			sidecars = append(sidecars, f)
			return nil
		}
		items = append(items, &Asset{Files: []File{f}, Video: media.Video[e], MTime: media.WallClock(st.ModTime().Local())})
		return nil
	})
	if err != nil {
		return nil, err
	}

	var mu sync.Mutex
	var done atomic.Int64
	unreadable := map[*Asset]bool{} // treated like missing files
	parallel(items, func(a *Asset) {
		if err := a.load(src); err != nil {
			mu.Lock()
			res.Problems = append(res.Problems, a.Key()+": "+err.Error())
			unreadable[a] = true
			mu.Unlock()
		}
		n := done.Add(1)
		mu.Lock()
		progress(int(n), len(items))
		mu.Unlock()
	})

	items = slices.DeleteFunc(items, func(a *Asset) bool { return unreadable[a] })
	localize(items)
	assets := pairFiles(items)
	res.Ignored = append(res.Ignored, attachSidecars(assets, sidecars)...)
	res.Assets = removeDuplicates(src, assets, known, res)
	for _, a := range res.Assets {
		sum := sha256.Sum256([]byte(src + "\n" + a.Key()))
		a.ID = hex.EncodeToString(sum[:8])
	}
	sortAssets(res.Assets)
	slices.Sort(res.Ignored)
	slices.Sort(res.Problems)
	return res, nil
}

func parallel[T any](items []T, f func(T)) {
	ch := make(chan T)
	var wg sync.WaitGroup
	for range max(4, runtime.NumCPU()) {
		wg.Go(func() {
			for x := range ch {
				f(x)
			}
		})
	}
	for _, x := range items {
		ch <- x
	}
	close(ch)
	wg.Wait()
}

func sortAssets(as []*Asset) {
	slices.SortFunc(as, func(a, b *Asset) int {
		return cmp.Or(a.Time.Compare(b.Time), cmp.Compare(a.Key(), b.Key()))
	})
}

// load determines the date. The modification time of the file is never used
// silently: copying and downloading change it.
func (a *Asset) load(src string) error {
	m, err := media.Read(filepath.Join(src, filepath.FromSlash(a.Key())))
	a.Lat, a.Lon, a.HasGPS = m.Lat, m.Lon, m.HasGPS
	named, hasTime := media.DateFromName(path.Base(a.Key()))
	if m.OffsetKnown {
		a.offset = &m.Offset
	}
	if !m.Taken.IsZero() {
		a.Time, a.HasTime, a.Source = m.Taken, true, SourceMeta
		if m.UTC {
			a.utc = m.Taken
			diff := named.Sub(m.Taken)
			off := diff.Round(15 * time.Minute)
			switch {
			case named.IsZero():
			case hasTime && off.Abs() <= 14*time.Hour && (diff-off).Abs() <= 2*time.Minute:
				a.Time, a.offset = named, &off // phones and cameras use the local time in file names
			case diff < -48*time.Hour: // the video was converted later
				a.Time, a.HasTime, a.Source, a.utc = named, hasTime, SourceName, time.Time{}
			}
		}
	} else if !named.IsZero() && !media.DayOf(named).Equal(media.DayOf(m.Scanned)) { // scanners use the date in names, too
		a.Time, a.HasTime, a.Source = named, hasTime, SourceName
	} else if !m.Scanned.IsZero() {
		a.Scanned = m.Scanned // the scanner does not know when the photo was taken
	} else if !m.Modified.IsZero() {
		a.Time, a.HasTime, a.Source = m.Modified, true, SourceEdited
	}
	if errors.Is(err, media.ErrFormat) { // no metadata support for this format is not a problem
		return nil
	}
	return err
}

// localize converts the UTC times of videos. The offset is taken from the photo
// or video closest in time that knows its own, otherwise from this computer.
func localize(items []*Asset) {
	type known struct {
		at     time.Time
		offset time.Duration
	}
	var refs []known
	for _, a := range items {
		if a.offset != nil && a.Source == SourceMeta {
			refs = append(refs, known{a.Time.Add(-*a.offset), *a.offset})
		}
	}
	slices.SortFunc(refs, func(a, b known) int {
		return cmp.Or(a.at.Compare(b.at), cmp.Compare(a.offset, b.offset))
	})
	for _, a := range items {
		if a.utc.IsZero() || a.offset != nil {
			continue
		}
		i, _ := slices.BinarySearchFunc(refs, a.utc, func(k known, t time.Time) int { return k.at.Compare(t) })
		best := 36 * time.Hour
		a.Time = media.WallClock(a.utc.Local())
		for _, k := range refs[max(0, i-1):min(len(refs), i+1)] {
			if d := k.at.Sub(a.utc).Abs(); d <= best {
				best, a.Time = d, a.utc.Add(k.offset)
			}
		}
	}
}

// Suggestion is a date that is probably wrong but better than none.
func (a *Asset) Suggestion() time.Time {
	if !a.Scanned.IsZero() {
		return a.Scanned
	}
	return a.MTime
}

func stem(rel string) string { return strings.TrimSuffix(rel, path.Ext(rel)) }

// livePhotoClip is the name Apple Photos gives the movie of a Live Photo.
var livePhotoClip = regexp.MustCompile(`^([0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12})_3$`)

// matchKey ignores the case of the name but not of the folder.
func matchKey(rel string) string {
	return path.Dir(rel) + "/" + livePhotoClip.ReplaceAllString(strings.ToLower(path.Base(rel)), "$1")
}

// pairFiles joins files with the same name in the same folder if they were
// taken together. Unrelated files that merely share a name stay separate.
func pairFiles(items []*Asset) []*Asset {
	rank := func(a *Asset) int {
		switch {
		case a.Video:
			return 2
		case media.Raw[media.Ext(a.Key())]:
			return 1
		}
		return 0
	}
	slices.SortFunc(items, func(a, b *Asset) int {
		return cmp.Or(cmp.Compare(rank(a), rank(b)), cmp.Compare(a.Key(), b.Key()))
	})
	var out []*Asset
	byStem := map[string][]*Asset{}
	for _, a := range items {
		k := matchKey(stem(a.Key()))
		i := slices.IndexFunc(byStem[k], func(p *Asset) bool { return belongTogether(p, a) })
		if i < 0 {
			byStem[k] = append(byStem[k], a)
			out = append(out, a)
			continue
		}
		p := byStem[k][i]
		p.Files = append(p.Files, a.Files...)
		if a.Source == SourceMeta && p.Source != SourceMeta {
			p.Time, p.HasTime, p.Source = a.Time, a.HasTime, a.Source
		}
		if !p.HasGPS {
			p.Lat, p.Lon, p.HasGPS = a.Lat, a.Lon, a.HasGPS
		}
	}
	return out
}

func belongTogether(p, a *Asset) bool {
	if p.Video {
		return false
	}
	for _, f := range p.Files {
		if media.Ext(f.Rel) == media.Ext(a.Key()) || media.Video[media.Ext(f.Rel)] && a.Video {
			return false
		}
	}
	if p.Source == SourceMeta && a.Source == SourceMeta {
		// The clip of a Live Photo starts shortly before the photo.
		return p.Time.Sub(a.Time).Abs() <= 10*time.Second
	}
	return true
}

// attachSidecars returns the sidecars that belong to no photo.
func attachSidecars(assets []*Asset, sidecars []File) (orphans []string) {
	owner := map[string]*Asset{}
	for _, a := range slices.Backward(assets) {
		for _, f := range a.Files {
			owner[matchKey(stem(f.Rel))] = a
		}
	}
	for _, a := range assets {
		for _, f := range a.Files {
			owner[matchKey(f.Rel)] = a // IMG_1.CR2.xmp
		}
	}
	for _, s := range sidecars {
		if a := owner[matchKey(stem(s.Rel))]; a != nil {
			a.Files = append(a.Files, s)
		} else {
			orphans = append(orphans, s.Rel)
		}
	}
	return orphans
}

// removeDuplicates drops assets whose files are byte for byte identical to
// those of another asset. Only files of equal size need to be hashed.
func removeDuplicates(src string, assets []*Asset, known func(rel string) bool, res *ScanResult) []*Asset {
	bySize := map[string][]*Asset{}
	for _, a := range assets {
		k := ""
		for _, f := range a.Files {
			k += fmt.Sprintf("%s:%d;", media.Ext(f.Rel), f.Size)
		}
		bySize[k] = append(bySize[k], a)
	}
	var candidates []*Asset
	for _, g := range bySize {
		if len(g) > 1 {
			candidates = append(candidates, g...)
		}
	}
	var mu sync.Mutex
	sums := map[*Asset]string{}
	parallel(candidates, func(a *Asset) {
		all := ""
		for _, f := range a.Files {
			h, err := hashFile(filepath.Join(src, filepath.FromSlash(f.Rel)))
			if err != nil {
				return // treated as unique; copying will report the error
			}
			all += h
		}
		mu.Lock()
		sums[a] = all
		mu.Unlock()
	})
	// Keep a known copy, then one with a date, then the one with the shortest path.
	slices.SortFunc(candidates, func(a, b *Asset) int {
		rank := func(x *Asset) int {
			switch {
			case known(x.Key()):
				return 0
			case x.Source != SourceNone:
				return 1
			}
			return 2
		}
		return cmp.Or(cmp.Compare(rank(a), rank(b)), cmp.Compare(len(a.Key()), len(b.Key())), cmp.Compare(a.Key(), b.Key()))
	})
	kept := map[string]*Asset{}
	drop := map[*Asset]bool{}
	for _, a := range candidates {
		s := sums[a]
		if s == "" {
			continue
		}
		if k := kept[s]; k != nil {
			drop[a] = true
			for i, f := range a.Files {
				res.Duplicates[f.Rel] = k.Files[i].Rel
			}
		} else {
			kept[s] = a
		}
	}
	return slices.DeleteFunc(assets, func(a *Asset) bool { return drop[a] })
}

func hashFile(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
