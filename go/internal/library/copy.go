package library

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/benascode/fotosort/go/internal/media"
)

const (
	miscDir   = "_Misc"
	noDateDir = "_No date"
)

// cleanName makes a folder name that is valid on macOS, Windows and Linux.
func cleanName(s string) string {
	s = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`/\:*?"<>|`, r) {
			return '-'
		}
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > 80 {
		s = string(r[:80])
	}
	s = strings.Trim(s, " .")
	if device.MatchString(s) || strings.EqualFold(s, miscDir) || strings.EqualFold(s, noDateDir) {
		s = "_" + s
	}
	return s
}

// device matches names that Windows reserves.
var device = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com\d|lpt\d)(\.|$)`)

// Up to version 1.1, every event had a folder of its own that started with
// the date.
var datedFolder = regexp.MustCompile(`^\d{4}/\d{4}-\d\d-\d\d( to \d{4}-\d\d-\d\d)? `)

// undated turns a place in such a folder into the current one.
func undated(p string) string {
	prefix := datedFolder.FindString(p)
	if prefix == "" {
		return p
	}
	name, file, _ := strings.Cut(p[len(prefix):], "/")
	return path.Join(cleanName(name), file)
}

// Folder returns the destination folder of an event, or "" while it is open.
// Events with the same name share one.
func (l *Library) Folder(e *Event) string {
	switch e.Status {
	case StatusNamed:
		return cleanName(e.Name)
	case StatusSkipped:
		first, _ := l.Span(e)
		return path.Join(miscDir, first.Format("2006"))
	}
	return ""
}

// folderFor differs from folder only for skipped events that span New Year.
func (l *Library) folderFor(e *Event, a *Asset) string {
	if e.Status == StatusSkipped {
		return path.Join(miscDir, a.Time.Format("2006"))
	}
	return l.Folder(e)
}

func (a *Asset) targetStem() string {
	switch {
	case a.Source == SourceNone:
		return path.Base(stem(a.Key()))
	case a.HasTime:
		return a.Time.Format("2006-01-02_15-04-05")
	}
	return a.Time.Format(time.DateOnly)
}

type job struct {
	src  string // relative to the source
	dst  string // relative to the destination
	old  string // earlier place of the copy, if it has to move
	size int64
	// modification time of the source during the scan
	mtime int64
	// see ledgerLine
	keep string
}

// Plan lists what is needed to bring the destination up to date.
type Plan struct {
	jobs   []job
	Bytes  int64 // still to be copied
	Copies int
	Moves  int
	Done   int // files already in place
	// folders whose name changes in upper and lower case only
	Renames int
}

// names hands out file names that are free in the destination.
type names struct {
	root  string
	taken map[string]bool // lower case path without extension
	read  map[string]bool
}

func (n *names) use(dir, stem string) { n.taken[strings.ToLower(path.Join(dir, stem))] = true }

func (n *names) free(dir, want string) (string, error) {
	if !n.read[dir] {
		n.read[dir] = true
		list, err := os.ReadDir(filepath.Join(n.root, filepath.FromSlash(dir)))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		for _, d := range list {
			s, _ := splitName(d.Name())
			n.use(dir, s)
		}
	}
	s := want
	for i := 2; n.taken[strings.ToLower(path.Join(dir, s))]; i++ {
		s = fmt.Sprintf("%s_%d", want, i)
	}
	n.use(dir, s)
	return s, nil
}

// splitName also separates double extensions of sidecars such as .cr2.xmp.
func splitName(name string) (base, extension string) {
	base = stem(name)
	if media.Sidecar[media.Ext(name)] && (media.Photo[media.Ext(base)] || media.Video[media.Ext(base)]) {
		base = stem(base)
	}
	return base, name[len(base):]
}

// Plan compares the decisions with what was copied before. Files are
// never overwritten: every new file gets a name that is not in use.
func (l *Library) Plan() (*Plan, error) {
	p := &Plan{}
	n := &names{root: l.Dst, taken: map[string]bool{}, read: map[string]bool{}}
	for _, c := range l.ledger.entries {
		s, _ := splitName(path.Base(c.Dst))
		n.use(path.Dir(c.Dst), s)
	}
	var err error
	if p.Renames, err = l.fixCase(true); err != nil {
		return nil, err
	}
	add := func(a *Asset, dir string) error {
		// An asset that already is in the right folder under the right name
		// keeps it, including its number. If an original was edited since,
		// it is copied again and the earlier copy stays.
		want, name, edited := a.targetStem(), "", a.edited(l.ledger)
		files := slices.DeleteFunc(slices.Clone(a.Files), func(f File) bool {
			old := l.ledger.entries[f.Rel]
			if edited || !strings.EqualFold(undated(old.For), path.Join(dir, want)) || !isFile(filepath.Join(l.Dst, filepath.FromSlash(old.Dst))) {
				return false
			}
			if datedFolder.MatchString(old.Dst) && strings.EqualFold(undated(path.Dir(old.Dst)), dir) {
				return false // moves to the current folder
			}
			p.Done++ // the user put it there
			return true
		})
		if len(files) == 0 {
			return nil
		}
		old, keep := l.ledger.entries[files[0].Rel], ""
		if s, _ := splitName(path.Base(old.Dst)); old.For != "" && datedFolder.MatchString(old.Dst) && !edited &&
			strings.EqualFold(undated(path.Dir(old.Dst)), dir) && s != path.Base(old.For) && !isNumbered(s, path.Base(old.For)) {
			want, keep = s, path.Join(dir, want) // the user chose the file name
		}
		if old.Dst != "" && !edited && strings.EqualFold(path.Dir(old.Dst), dir) && !l.distinct(path.Dir(old.Dst), dir) {
			dir = path.Dir(old.Dst)
			s, _ := splitName(path.Base(old.Dst))
			if s == want || isNumbered(s, want) {
				name = s
			}
		}
		if name == "" {
			var err error
			if name, err = n.free(dir, want); err != nil {
				return err
			}
		}
		for _, f := range files {
			_, e := splitName(path.Base(f.Rel))
			j := job{src: f.Rel, dst: path.Join(dir, name+strings.ToLower(e)), size: f.Size, mtime: f.MTime, keep: keep}
			if old := l.ledger.entries[f.Rel]; old.Dst != "" && !edited && isFile(filepath.Join(l.Dst, filepath.FromSlash(old.Dst))) {
				if old.Dst == j.dst {
					p.Done++
					continue
				}
				j.old = old.Dst
				p.Moves++
			} else {
				p.Copies++
				p.Bytes += f.Size
			}
			p.jobs = append(p.jobs, j)
		}
		return nil
	}
	for _, e := range l.Events {
		if e.Status == StatusOpen {
			continue
		}
		for _, a := range l.Sorted(e) {
			if err := add(a, l.folderFor(e, a)); err != nil {
				return nil, err
			}
		}
	}
	for _, a := range l.Scan.Assets {
		if a.Source == SourceNone {
			if err := add(a, noDateDir); err != nil {
				return nil, err
			}
		}
	}
	return p, nil
}

func isNumbered(s, want string) bool {
	rest, ok := strings.CutPrefix(s, want+"_")
	return ok && rest != "" && len(rest) < 6 && strings.Trim(rest, "0123456789") == ""
}

// RenameFolders applies names that changed only in upper and lower case.
func (l *Library) RenameFolders() error {
	_, err := l.fixCase(false)
	return err
}

// fixCase renames folders whose event name changed only in upper and lower
// case. Moving the files would fail on file systems that ignore case.
// With dry set it only counts them.
func (l *Library) fixCase(dry bool) (int, error) {
	want := map[string]string{}
	for _, e := range l.Events {
		if e.Status == StatusNamed {
			dir := l.Folder(e)
			if _, ok := want[strings.ToLower(dir)]; !ok {
				want[strings.ToLower(dir)] = dir
			}
		}
	}
	rename := map[string]string{}
	for _, c := range l.ledger.entries {
		old := path.Dir(c.Dst)
		dir := want[strings.ToLower(old)]
		if dir == "" || dir == old || c.For != "" && !strings.EqualFold(path.Dir(undated(c.For)), old) {
			continue // the last means that the user chose the folder
		}
		if exists(filepath.Join(l.Dst, filepath.FromSlash(old))) && !l.distinct(old, dir) {
			rename[old] = dir
		}
	}
	if dry {
		return len(rename), nil
	}
	for old, dir := range rename {
		if err := os.Rename(filepath.Join(l.Dst, filepath.FromSlash(old)), filepath.Join(l.Dst, filepath.FromSlash(dir))); err != nil {
			return len(rename), err
		}
	}
	for _, c := range l.ledger.entries {
		if dir, ok := rename[path.Dir(c.Dst)]; ok {
			c.Dst = path.Join(dir, path.Base(c.Dst))
			if err := l.ledger.add(c); err != nil {
				return len(rename), err
			}
		}
	}
	return len(rename), nil
}

// distinct tells whether two names belong to two existing folders.
func (l *Library) distinct(x, y string) bool {
	a, err := os.Stat(filepath.Join(l.Dst, filepath.FromSlash(x)))
	if err != nil {
		return false
	}
	b, err := os.Stat(filepath.Join(l.Dst, filepath.FromSlash(y)))
	return err == nil && !os.SameFile(a, b)
}

func (f File) edited(c ledgerLine) bool { return f.Size != c.Size || f.MTime != c.MTime }

func (a *Asset) edited(l *ledger) bool {
	return slices.ContainsFunc(a.Files, func(f File) bool {
		c, ok := l.entries[f.Rel]
		return ok && f.edited(c)
	})
}

func unchanged(p string, c ledgerLine) bool {
	st, err := os.Stat(p)
	return err == nil && st.Size() == c.Size && st.ModTime().UnixNano() == c.MTime
}

func isFile(p string) bool {
	st, err := os.Lstat(p)
	return err == nil && st.Mode().IsRegular()
}

func exists(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

// Run executes the plan. Failures of single files do not stop it. After each
// file, step gets its name in the source and the number of bytes to copy.
func (l *Library) Run(ctx context.Context, p *Plan, step func(src string, bytes int64, err error)) {
	for _, j := range p.jobs {
		if ctx.Err() != nil {
			return
		}
		bytes := j.size
		if j.old != "" {
			bytes = 0 // only moved
		}
		step(j.src, bytes, l.runJob(j))
	}
}

func (l *Library) runJob(j job) error {
	src := filepath.Join(l.Src, filepath.FromSlash(j.src))
	dst := filepath.Join(l.Dst, filepath.FromSlash(j.dst))
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	for _, p := range []string{j.dst, j.old} { // links must not lead to the originals
		if p == "" {
			continue
		}
		if dir, err := filepath.EvalSymlinks(filepath.Join(l.Dst, filepath.FromSlash(path.Dir(p)))); err != nil {
			return err
		} else if inside(dir, l.Src) {
			return fmt.Errorf("%s leads into the photo folder", path.Dir(p))
		}
	}
	if exists(dst) {
		return fmt.Errorf("%s exists already", j.dst)
	}
	entry := ledgerLine{Src: j.src, Dst: j.dst, Size: j.size, MTime: j.mtime, Sum: l.ledger.entries[j.src].Sum, For: j.keep}
	if j.old != "" {
		old := filepath.Join(l.Dst, filepath.FromSlash(j.old))
		if err := os.Rename(old, dst); err != nil {
			return err
		}
		if err := l.ledger.add(entry); err != nil {
			return errors.Join(err, os.Rename(dst, old))
		}
		removeEmpty(filepath.Dir(old), l.Dst)
		return nil
	}
	return copyVerified(src, dst, func(sum string) error {
		// The file must still be the one that was scanned.
		st, err := os.Stat(src)
		if err != nil {
			return err
		}
		if st.Size() != j.size || st.ModTime().UnixNano() != j.mtime {
			return errors.New("the original has changed, please restart fotosort")
		}
		// Recorded before the file gets its name: an entry without a file is
		// harmless, a file without an entry would be copied twice.
		entry.Sum = sum
		return l.ledger.add(entry)
	})
}

// removeEmpty deletes folders that became empty by a move.
func removeEmpty(dir, root string) {
	for dir != root && strings.HasPrefix(dir, root) {
		list, err := os.ReadDir(dir)
		if err != nil || slices.ContainsFunc(list, func(d fs.DirEntry) bool { return d.Name() != ".DS_Store" }) {
			return
		}
		_ = os.Remove(filepath.Join(dir, ".DS_Store"))
		if os.Remove(dir) != nil {
			return
		}
		dir = filepath.Dir(dir)
	}
}

// copyVerified copies to a temporary name, compares checksums, calls commit
// and only then gives the file its final name.
func copyVerified(src, dst string, commit func(sum string) error) error {
	tmp := filepath.Join(filepath.Dir(dst), ".fotosort-"+filepath.Base(dst)+".tmp")
	if err := os.Remove(tmp); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	var want string
	var err error
	if clone(src, tmp) {
		want, err = hashFile(src)
	} else {
		_ = os.Remove(tmp)
		want, err = copyFile(src, tmp)
	}
	var got string
	if err == nil {
		got, err = hashFile(tmp)
	}
	if err == nil && got != want {
		err = errors.New("checksum mismatch after copying")
	}
	if err == nil {
		err = commit(got)
	}
	if err == nil {
		err = os.Rename(tmp, dst)
	}
	if err != nil {
		_ = os.Remove(tmp)
	}
	return err
}

// clone lets macOS duplicate the file. On APFS the copy shares its data with
// the original and takes almost no space; Finder tags and dates are kept.
func clone(src, tmp string) bool {
	return runtime.GOOS == "darwin" && exec.Command("/bin/cp", "-c", "-p", src, tmp).Run() == nil
}

func copyFile(src, tmp string) (sum string, err error) {
	in, err := os.Open(src)
	if err != nil {
		return "", err
	}
	defer in.Close()
	st, err := in.Stat()
	if err != nil {
		return "", err
	}
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, st.Mode().Perm()|0o600) // private photos stay private
	if err != nil {
		return "", err
	}
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(out, h), in)
	if err == nil {
		err = out.Sync()
	}
	if err := errors.Join(err, out.Close()); err != nil {
		return "", err
	}
	if err := os.Chtimes(tmp, time.Time{}, st.ModTime()); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
