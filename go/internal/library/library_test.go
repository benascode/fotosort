package library

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/benascode/fotosort/go/internal/media"
	"github.com/benascode/fotosort/go/internal/mediatest"
)

type tree struct {
	t        *testing.T
	src, dst string
}

func newTree(t *testing.T) *tree {
	d := t.TempDir()
	return &tree{t, filepath.Join(d, "photos"), filepath.Join(d, "sorted")}
}

func (x *tree) write(rel string, data []byte) {
	x.t.Helper()
	p := filepath.Join(x.src, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		x.t.Fatal(err)
	}
	if err := os.WriteFile(p, data, 0o644); err != nil {
		x.t.Fatal(err)
	}
}

// photo writes a JPEG; extra makes its content unique.
func (x *tree) photo(rel, taken, extra string) {
	x.write(rel, append(mediatest.JPEG(mediatest.EXIF(binary.LittleEndian, taken)), extra...))
}

func (x *tree) open() *Library {
	x.t.Helper()
	l, err := Open(x.src, x.dst, func(int, int) {})
	if err != nil {
		x.t.Fatal(err)
	}
	return l
}

func (x *tree) copy(l *Library) *Plan {
	x.t.Helper()
	_, err := l.fixCase(false)
	must(x.t, err)
	p, err := l.Plan()
	if err != nil {
		x.t.Fatal(err)
	}
	l.Run(x.t.Context(), p, func(src string, _ int64, err error) {
		if err != nil {
			x.t.Errorf("%s: %v", src, err)
		}
	})
	return p
}

func files(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == stateDir {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(root, p)
		out = append(out, filepath.ToSlash(rel))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(out)
	return out
}

func (x *tree) expect(want ...string) {
	x.t.Helper()
	slices.Sort(want)
	if got := files(x.t, x.dst); !slices.Equal(got, want) {
		x.t.Errorf("destination:\n  %s\nwant:\n  %s", strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestSortAndRename(t *testing.T) {
	x := newTree(t)
	x.photo("a/IMG_1.JPG", "2014:01:23 14:35:12", "1")
	x.write("a/IMG_1.CR2", mediatest.EXIF(binary.LittleEndian, "2014:01:23 14:35:12"))
	x.write("a/IMG_1.CR2.xmp", []byte("<x/>"))
	x.write("a/IMG_1.AAE", []byte("edit"))
	x.photo("a/IMG_2.JPG", "2014:01:23 14:35:12", "2") // same second
	x.photo("b/copy.JPG", "2014:01:23 14:35:12", "2")  // duplicate
	x.photo("a/IMG_3.JPG", "2014:02:01 08:00:00", "3")
	x.write("scan.jpg", []byte("\xff\xd8\xff\xd9 no metadata at all"))
	x.write("notes.txt", []byte("hello"))
	before := files(t, x.src)

	l := x.open()
	if len(l.Events) != 2 || len(l.Scan.Duplicates) != 1 || !slices.Equal(l.Scan.Ignored, []string{"notes.txt"}) {
		t.Fatalf("events %d, duplicates %v, ignored %v", len(l.Events), l.Scan.Duplicates, l.Scan.Ignored)
	}
	must(t, l.SetEvent(l.Events[0].ID, " Anna: 30/40? ", StatusNamed))
	must(t, l.save(x.dst))
	x.copy(l)
	one := "Anna- 30-40-/2014-01-23_14-35-12"
	x.expect(one+".jpg", one+".cr2", one+".cr2.xmp", one+".aae", one+"_2.jpg", "_No date/scan.jpg")

	// A second run has nothing to do.
	l = x.open()
	if p := x.copy(l); len(p.jobs) != 0 || p.Done != 6 {
		t.Errorf("second run: %d jobs, %d done", len(p.jobs), p.Done)
	}

	// Renaming moves the copies, skipping and dating as well.
	must(t, l.SetEvent(l.Events[0].ID, "Party", StatusNamed))
	must(t, l.SetEvent(l.Events[1].ID, "", StatusSkipped))
	for _, a := range l.Scan.Assets {
		if a.Source == SourceNone {
			must(t, l.SetDate([]string{a.ID}, "2014-01-23"))
		}
	}
	must(t, l.save(x.dst))
	if p := x.copy(l); p.Moves != 6 || p.Copies != 1 {
		t.Errorf("moves %d, copies %d", p.Moves, p.Copies)
	}
	two := "Party/2014-01-23"
	want := []string{two + "_14-35-12.jpg", two + "_14-35-12.cr2", two + "_14-35-12.cr2.xmp", two + "_14-35-12.aae",
		two + "_14-35-12_2.jpg", two + ".jpg", "_Misc/2014/2014-02-01_08-00-00.jpg"}
	x.expect(want...)

	// Decisions survive a restart; new photos join the event of their day.
	x.photo("c/IMG_9.JPG", "2014:01:23 14:35:12", "9")
	l = x.open()
	if len(l.Events) != 2 || l.Events[0].Name != "Party" {
		t.Fatalf("events after restart: %+v", l.Events)
	}
	x.copy(l)
	x.expect(append(want, two+"_14-35-12_3.jpg")...)

	if after := files(t, x.src); !slices.Equal(after, append(before[:3:3], after[3:]...)) || len(after) != len(before)+1 {
		t.Errorf("source changed: %v", after)
	}
}

func TestNeverOverwrites(t *testing.T) {
	x := newTree(t)
	x.photo("1.jpg", "2014:01:23 14:35:12", "1")
	l := x.open()
	must(t, l.SetEvent(l.Events[0].ID, "X", StatusNamed))
	foreign := filepath.Join(x.dst, "X", "2014-01-23_14-35-12.JPG")
	must(t, os.MkdirAll(filepath.Dir(foreign), 0o755))
	must(t, os.WriteFile(foreign, []byte("mine"), 0o644))
	x.copy(l)
	x.expect("X/2014-01-23_14-35-12.JPG", "X/2014-01-23_14-35-12_2.jpg")
	if b, _ := os.ReadFile(foreign); string(b) != "mine" {
		t.Error("foreign file was overwritten")
	}
}

func TestMissingFilesKeepTheirEvent(t *testing.T) {
	x := newTree(t)
	x.photo("a/1.jpg", "2014:01:23 14:35:12", "1")
	x.photo("b/2.jpg", "2014:03:01 10:00:00", "2")
	l := x.open()
	must(t, l.SetEvent(l.Events[0].ID, "Party", StatusNamed))
	must(t, l.save(x.dst))
	away := x.src + "-away"
	must(t, os.Rename(filepath.Join(x.src, "a"), away))
	if l = x.open(); len(l.Events) != 1 {
		t.Fatalf("%d events while the folder is away", len(l.Events))
	}
	must(t, os.Rename(away, filepath.Join(x.src, "a")))
	if l = x.open(); len(l.Events) != 2 || l.Events[0].Name != "Party" || l.Events[0].Status != StatusNamed {
		t.Errorf("event was forgotten: %+v", l.Events[0])
	}
}

func TestMissingFilesFollowMergeAndRename(t *testing.T) {
	x := newTree(t)
	x.photo("a/1.jpg", "2014:01:23 14:35:12", "1")
	x.photo("b/2.jpg", "2014:01:23 15:00:00", "2")
	x.photo("b/3.jpg", "2014:01:24 15:00:00", "3")
	x.open()
	away := x.src + "-away"
	must(t, os.Rename(filepath.Join(x.src, "a"), away))
	l := x.open()
	must(t, l.Merge(l.Events[1].ID, l.Events[0].ID))
	must(t, l.SetEvent(l.Events[0].ID, "Fair", StatusNamed))
	must(t, l.save(x.dst))
	must(t, os.Rename(away, filepath.Join(x.src, "a")))
	if l = x.open(); len(l.Events) != 1 || len(l.Events[0].Assets) != 3 || l.Events[0].Name != "Fair" {
		t.Errorf("%d events, first %+v", len(l.Events), l.Events[0])
	}
}

func TestLaterJPEGKeepsDecisionsOfRaw(t *testing.T) {
	x := newTree(t)
	x.write("IMG_1.CR2", mediatest.EXIF(binary.LittleEndian, "2014:01:23 14:35:12"))
	l := x.open()
	must(t, l.SetDate([]string{l.Scan.Assets[0].ID}, "2012-05-05"))
	must(t, l.SetEvent(l.Events[0].ID, "Fair", StatusNamed))
	must(t, l.save(x.dst))
	x.photo("IMG_1.JPG", "2014:01:23 14:35:12", "")
	if l = x.open(); len(l.Events) != 1 || l.Folder(l.Events[0]) != "Fair" {
		t.Errorf("decisions were lost: %+v", l.Events[0])
	}
}

func TestSameDayKeepsEvent(t *testing.T) {
	x := newTree(t)
	x.photo("1.jpg", "2014:01:23 10:00:00", "1")
	x.photo("2.jpg", "2014:01:23 15:00:00", "2")
	x.photo("3.jpg", "2014:01:23 16:00:00", "3")
	l := x.open()
	must(t, l.Split(l.Events[0].ID, l.assets["2.jpg"].ID))
	must(t, l.SetDate([]string{l.assets["3.jpg"].ID}, "2014-01-23"))
	if len(l.Events) != 2 || len(l.Events[1].Assets) != 2 {
		t.Error("photo changed its event although its day stayed the same")
	}
	must(t, l.SetDate([]string{l.assets["3.jpg"].ID}, "2014-01-25"))
	must(t, l.Merge(l.Events[1].ID, l.Events[2].ID))
	must(t, l.SetDate([]string{l.assets["2.jpg"].ID, l.assets["3.jpg"].ID}, "2014-01-25"))
	if len(l.Events) != 2 || len(l.Events[1].Assets) != 2 {
		t.Error("event was torn apart although all of it was selected")
	}
}

func TestKnownDuplicateStays(t *testing.T) {
	x := newTree(t)
	x.photo("long/name.jpg", "2014:01:23 14:35:12", "1")
	l := x.open()
	must(t, l.SetDate([]string{l.Scan.Assets[0].ID}, "2012-05-05"))
	must(t, l.save(x.dst))
	x.photo("a.jpg", "2014:01:23 14:35:12", "1")
	if l = x.open(); len(l.assets) != 1 || l.assets["long/name.jpg"] == nil || l.Events[0].Assets[0] != "long/name.jpg" {
		t.Errorf("assets %v", l.assets)
	}
}

func TestEditedOriginalIsCopiedAgain(t *testing.T) {
	x := newTree(t)
	x.photo("1.jpg", "2014:01:23 14:35:12", "1")
	l := x.open()
	must(t, l.SetEvent(l.Events[0].ID, "X", StatusNamed))
	must(t, l.save(x.dst))
	x.copy(l)
	x.photo("1.jpg", "2014:01:23 14:35:12", "edited")
	x.copy(x.open())
	x.expect("X/2014-01-23_14-35-12.jpg", "X/2014-01-23_14-35-12_2.jpg")
	if p := x.copy(x.open()); len(p.jobs) != 0 {
		t.Errorf("%d jobs left", len(p.jobs))
	}

	// Changes after the scan are noticed.
	l = x.open()
	x.photo("1.jpg", "2014:01:23 14:35:12", "edited again")
	l.ledger.entries = map[string]ledgerLine{}
	p, err := l.Plan()
	must(t, err)
	l.Run(t.Context(), p, func(_ string, _ int64, err error) {
		if err == nil {
			t.Error("changed original was not noticed")
		}
	})
}

func TestRenameCaseAndDate(t *testing.T) {
	x := newTree(t)
	x.photo("1.jpg", "2014:12:31 23:00:00", "1")
	x.photo("2.jpg", "2015:01:01 01:00:00", "2")
	l := x.open()
	must(t, l.Merge(l.Events[0].ID, l.Events[1].ID))
	id := l.Events[0].ID
	must(t, l.SetEvent(id, "new year", StatusNamed))
	x.copy(l)
	must(t, l.SetEvent(id, "New Year", StatusNamed))
	if p, err := l.Plan(); err != nil || p.Renames != 1 {
		t.Errorf("change of case is not planned: %+v, %v", p, err)
	}
	if p := x.copy(l); len(p.jobs) != 0 {
		t.Errorf("%d jobs after a change of case", len(p.jobs))
	}
	dir := "New Year/"
	x.expect(dir+"2014-12-31_23-00-00.jpg", dir+"2015-01-01_01-00-00.jpg")

	must(t, l.SetEvent(id, "", StatusSkipped))
	x.copy(l)
	x.expect("_Misc/2014/2014-12-31_23-00-00.jpg", "_Misc/2015/2015-01-01_01-00-00.jpg")

	must(t, l.SetEvent(id, "Named", StatusNamed))
	must(t, l.SetDate([]string{l.assets["1.jpg"].ID, l.assets["2.jpg"].ID}, "2013-06-01"))
	if len(l.Events) != 1 || l.Events[0].Name != "Named" {
		t.Errorf("event lost its name: %+v", l.Events[0])
	}
}

func TestUnrelatedFilesWithSameName(t *testing.T) {
	x := newTree(t)
	x.photo("IMG_1.JPG", "2014:01:23 14:35:12", "")
	x.write("IMG_1.CR2", mediatest.EXIF(binary.LittleEndian, "2016:05:01 10:00:00"))
	if l := x.open(); len(l.assets) != 2 {
		t.Errorf("%d assets, want 2", len(l.assets))
	}
}

func TestMergeAndSplit(t *testing.T) {
	x := newTree(t)
	x.photo("1.jpg", "2014:07:12 10:00:00", "1")
	x.photo("2.jpg", "2014:07:13 10:00:00", "2")
	x.photo("3.jpg", "2014:07:13 20:00:00", "3")
	l := x.open()
	if len(l.Events) != 2 {
		t.Fatalf("%d events, want 2", len(l.Events))
	}
	must(t, l.SetEvent(l.Events[1].ID, "Italy", StatusNamed))
	must(t, l.Merge(l.Events[0].ID, l.Events[1].ID))
	if len(l.Events) != 1 || l.Folder(l.Events[0]) != "Italy" {
		t.Fatalf("after merge: %d events, %s", len(l.Events), l.Folder(l.Events[0]))
	}
	must(t, l.Split(l.Events[0].ID, l.assets["3.jpg"].ID))
	if len(l.Events) != 2 || len(l.Events[0].Assets) != 2 {
		t.Fatalf("after split: %d events", len(l.Events))
	}
	must(t, l.SplitDays(l.Events[0].ID))
	if len(l.Events) != 3 {
		t.Fatalf("after splitting days: %d events", len(l.Events))
	}
}

func TestProposeEvents(t *testing.T) {
	var as []*Asset
	add := func(day, n int, lat, lon float64, gps bool) {
		for i := range n {
			as = append(as, &Asset{Time: time.Date(2020, 1, day, 10, i, 0, 0, time.UTC), Lat: lat, Lon: lon, HasGPS: gps})
		}
	}
	for d := 1; d <= 7; d++ {
		add(d, 20, 47.05, 8.3, true) // daily photos at home stay separate
	}
	add(8, 2, 43.77, 11.25, true) // a trip, even with few photos
	add(9, 2, 41.9, 12.5, true)
	add(10, 1, 47.05, 8.3, true)
	add(20, 12, 0, 0, false) // busy days without position
	add(21, 12, 0, 0, false)
	add(22, 2, 0, 0, false)
	var got []int
	for _, g := range proposeEvents(as) {
		got = append(got, len(g))
	}
	if want := []int{20, 20, 20, 20, 20, 20, 20, 4, 1, 24, 2}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestFolders(t *testing.T) {
	d := t.TempDir()
	if _, _, err := CheckFolders(d, filepath.Join(d, "sorted")); err == nil {
		t.Error("destination inside the source was accepted")
	}
	if _, _, err := CheckFolders(filepath.Join(d, "missing"), ""); err == nil {
		t.Error("missing source was accepted")
	}
}

func TestLock(t *testing.T) {
	p := t.TempDir()
	must(t, os.Mkdir(filepath.Join(p, stateDir), 0o755))
	f, err := Lock(p)
	must(t, err)
	if _, err := Lock(p); !errors.Is(err, ErrLocked) {
		t.Errorf("second instance: %v", err)
	}
	must(t, f.Close())
	f, err = Lock(p)
	must(t, err)
	must(t, f.Close())
}

func TestRenamedFolders(t *testing.T) {
	x := newTree(t)
	x.photo("1.jpg", "2014:01:23 14:35:12", "1")
	x.photo("2.jpg", "2014:01:23 15:00:00", "2")
	x.photo("3.jpg", "2014:03:01 10:00:00", "3")
	x.photo("4.jpg", "2014:03:01 11:00:00", "4")
	l := x.open()
	must(t, l.SetEvent(l.Events[0].ID, "Party", StatusNamed))
	must(t, l.SetEvent(l.Events[1].ID, "Skiing", StatusNamed))
	must(t, l.save(x.dst))
	x.copy(l)

	// A new name after the date is taken over, other places are respected.
	p := func(rel string) string { return filepath.Join(x.dst, filepath.FromSlash(rel)) }
	must(t, os.Rename(p("Party"), p("Anna")))
	must(t, os.Mkdir(p("best"), 0o755))
	must(t, os.Rename(p("Skiing/2014-03-01_10-00-00.jpg"), p("best/jump.jpg")))
	want := []string{"Anna/2014-01-23_14-35-12.jpg", "Anna/2014-01-23_15-00-00.jpg",
		"Skiing/2014-03-01_11-00-00.jpg", "best/jump.jpg"}
	for range 2 {
		l = x.open()
		if l.Events[0].Name != "Anna" || l.Events[1].Name != "Skiing" {
			t.Fatalf("names %q, %q", l.Events[0].Name, l.Events[1].Name)
		}
		if p := x.copy(l); len(p.jobs) != 0 || p.Done != 4 {
			t.Errorf("%d jobs, %d done", len(p.jobs), p.Done)
		}
		x.expect(want...)
	}

	// A later decision in fotosort counts again.
	must(t, l.SetEvent(l.Events[1].ID, "Alps", StatusNamed))
	x.copy(l)
	x.expect("Anna/2014-01-23_14-35-12.jpg", "Anna/2014-01-23_15-00-00.jpg",
		"Alps/2014-03-01_10-00-00.jpg", "Alps/2014-03-01_11-00-00.jpg")
}

func TestFailedSaveKeepsRenamedFolder(t *testing.T) {
	x := newTree(t)
	x.photo("1.jpg", "2014:01:23 14:35:12", "1")
	l := x.open()
	must(t, l.SetEvent(l.Events[0].ID, "Party", StatusNamed))
	must(t, l.save(x.dst))
	x.copy(l)
	must(t, os.Rename(filepath.Join(x.dst, "Party"), filepath.Join(x.dst, "Anna")))
	block := filepath.Join(x.dst, stateDir, "state.json.tmp")
	must(t, os.MkdirAll(filepath.Join(block, "x"), 0o755))
	if _, err := l.Relocate(); err == nil || l.Events[0].Name != "Party" {
		t.Errorf("name %q, %v", l.Events[0].Name, err)
	}
	must(t, os.RemoveAll(block))
	x.copy(x.open())
	x.expect("Anna/2014-01-23_14-35-12.jpg")
}

func TestMovedFilesDoNotRenameEvents(t *testing.T) {
	x := newTree(t)
	x.photo("1.jpg", "2014:01:23 14:35:12", "1")
	x.photo("2.jpg", "2014:01:23 15:00:00", "2")
	l := x.open()
	must(t, l.Split(l.Events[0].ID, l.assets["2.jpg"].ID))
	must(t, l.SetEvent(l.Events[0].ID, "Lunch", StatusNamed))
	must(t, l.SetEvent(l.Events[1].ID, "Dinner", StatusNamed))
	must(t, l.save(x.dst))
	x.copy(l)
	dir := x.dst + string(filepath.Separator)
	must(t, os.Rename(filepath.Join(dir+"Lunch", "2014-01-23_14-35-12.jpg"), filepath.Join(dir+"Dinner", "a.jpg")))
	must(t, os.Remove(dir+"Lunch"))
	l = x.open()
	if l.Events[0].Name != "Lunch" || l.Events[1].Name != "Dinner" {
		t.Errorf("names %q, %q", l.Events[0].Name, l.Events[1].Name)
	}
	if p := x.copy(l); len(p.jobs) != 0 {
		t.Errorf("%d jobs", len(p.jobs))
	}
}

func TestVideoFileNames(t *testing.T) {
	x := newTree(t)
	seconds := time.Date(2014, 7, 12, 21, 30, 20, 0, time.UTC).Unix() + 2082844800
	movie := []byte("\x00\x00\x00\x08wide\x00\x00\x00\x1cmoov\x00\x00\x00\x14mvhd\x00\x00\x00\x00")
	movie = binary.BigEndian.AppendUint32(movie, uint32(seconds))
	movie = append(movie, 0, 0, 0, 0)
	for name, want := range map[string]string{
		"VID_20140712_233000.mp4": "2014-07-12_23-30-00",                                                                   // local time
		"VID_20140713_101010.mp4": media.WallClock(time.Unix(seconds-2082844800, 0).Local()).Format("2006-01-02_15-04-05"), // unrelated time
		"VID_20120501_101010.mp4": "2012-05-01_10-10-10",                                                                   // converted later
	} {
		x.write(name, movie)
		a := &Asset{Files: []File{{Rel: name}}}
		must(t, a.load(x.src))
		localize([]*Asset{a})
		if got := a.targetStem(); got != want {
			t.Errorf("%s: %s, want %s", name, got, want)
		}
	}
}

func TestShift(t *testing.T) {
	x := newTree(t)
	x.photo("1.jpg", "2014:01:23 23:30:00", "1")
	x.photo("2.jpg", "2014:01:23 10:00:00", "2")
	l := x.open()
	must(t, l.Shift([]string{l.assets["1.jpg"].ID}, 90))
	if len(l.Events) != 2 || l.assets["1.jpg"].targetStem() != "2014-01-24_01-00-00" {
		t.Errorf("%d events, %s", len(l.Events), l.assets["1.jpg"].targetStem())
	}
}

func TestFailedSaveChangesNothing(t *testing.T) {
	x := newTree(t)
	x.photo("1.jpg", "2014:01:23 23:30:00", "1")
	x.photo("2.jpg", "2014:01:23 10:00:00", "2")
	l := x.open()
	must(t, l.Update(func() error { return l.SetEvent(l.Events[0].ID, "Party", StatusNamed) }))
	shift := func() error { return l.Update(func() error { return l.Shift([]string{l.assets["1.jpg"].ID}, 90) }) }
	before, err := json.Marshal(l.state)
	must(t, err)

	block := filepath.Join(x.dst, stateDir, "state.json.tmp") // a folder in the way of the new state
	must(t, os.MkdirAll(filepath.Join(block, "x"), 0o755))
	if shift() == nil {
		t.Fatal("the state was saved")
	}
	after, err := json.Marshal(l.state)
	must(t, err)
	if a := l.assets["1.jpg"]; string(after) != string(before) || a.targetStem() != "2014-01-23_23-30-00" || a.Source != SourceMeta {
		t.Errorf("a failed change stays: %s, %s", a.targetStem(), after)
	}

	must(t, os.RemoveAll(block))
	must(t, shift())
	if got := x.open().assets["1.jpg"].targetStem(); got != "2014-01-24_01-00-00" {
		t.Errorf("shifted to %s", got)
	}
}

func TestLocalize(t *testing.T) {
	at := func(s string) time.Time {
		d, err := time.Parse("2006:01:02 15:04:05", s)
		must(t, err)
		return d
	}
	tokyo := 9 * time.Hour
	photo := &Asset{Time: at("2014:07:12 10:00:00"), offset: &tokyo, Source: SourceMeta}
	near := &Asset{utc: at("2014:07:12 16:00:00")}
	far := &Asset{utc: at("2015:07:12 16:00:00")}
	localize([]*Asset{near, photo, far})
	if want := at("2014:07:13 01:00:00"); !near.Time.Equal(want) {
		t.Errorf("near: %v", near.Time)
	}
	if want := media.WallClock(far.utc.Local()); !far.Time.Equal(want) {
		t.Errorf("far: %v", far.Time)
	}
}

func TestPhotoLibrary(t *testing.T) {
	x := newTree(t)
	const id = "3F2504E0-4F89-11D3-9A0C-0305E82C3301"
	lib := "My.photoslibrary/"
	x.photo(lib+"originals/3/"+id+".jpeg", "2014:01:23 14:35:12", "1")
	x.write(lib+"originals/3/"+id+"_3.mov", []byte("not really a movie, but long enough"))
	x.photo(lib+"resources/derivatives/x.jpeg", "2014:01:23 14:35:12", "small")
	x.write(lib+"database/Photos.sqlite", []byte("db"))
	l := x.open()
	if len(l.assets) != 1 || len(l.Scan.Assets[0].Files) != 2 {
		t.Errorf("assets %v, problems %v", l.assets, l.Scan.Problems)
	}
	if got := DefaultDestination("/x/My.photoslibrary"); got != "/x/My-sorted" {
		t.Errorf("destination %s", got)
	}
}

func TestMacClone(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("needs macOS")
	}
	d := t.TempDir()
	src, dst := filepath.Join(d, "a"), filepath.Join(d, "b")
	must(t, os.WriteFile(src, []byte("photo"), 0o644))
	if !clone(src, dst) {
		t.Fatal("clone failed")
	}
	if b, err := os.ReadFile(dst); err != nil || string(b) != "photo" {
		t.Errorf("%q, %v", b, err)
	}
}

func TestPrivatePhotosStayPrivate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs file modes")
	}
	x := newTree(t)
	x.photo("1.jpg", "2014:01:23 14:35:12", "1")
	must(t, os.Chmod(filepath.Join(x.src, "1.jpg"), 0o600))
	l := x.open()
	must(t, l.SetEvent(l.Events[0].ID, "X", StatusNamed))
	x.copy(l)
	st, err := os.Stat(filepath.Join(x.dst, "X", "2014-01-23_14-35-12.jpg"))
	must(t, err)
	if st.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", st.Mode())
	}
}

func TestSameNameSharesFolder(t *testing.T) {
	x := newTree(t)
	x.photo("1.jpg", "2014:08:14 10:00:00", "1")
	x.photo("2.jpg", "2014:08:17 10:00:00", "2")
	x.photo("3.jpg", "2015:03:01 10:00:00", "3")
	l := x.open()
	must(t, l.SetEvent(l.Events[0].ID, "Julia", StatusNamed))
	must(t, l.SetEvent(l.Events[1].ID, "Julia", StatusNamed))
	must(t, l.save(x.dst))
	x.copy(l)

	// Copies of version 1.1 move out of their dated folders. What the user
	// had put elsewhere stays there.
	p := func(rel string) string { return filepath.Join(x.dst, filepath.FromSlash(rel)) }
	x.old(l, "1.jpg", "2014/2014-08-14 Julia/2014-08-14_10-00-00.jpg", "")
	x.old(l, "2.jpg", "best/lake.jpg", "2014/2014-08-17 Julia/2014-08-17_10-00-00")
	l = x.open()
	must(t, l.SetEvent(l.Events[2].ID, "julia", StatusNamed))
	if p := x.copy(l); p.Moves != 1 || p.Copies != 1 {
		t.Errorf("moves %d, copies %d", p.Moves, p.Copies)
	}
	x.expect("julia/2014-08-14_10-00-00.jpg", "julia/2015-03-01_10-00-00.jpg", "best/lake.jpg")
	if exists(p("2014")) {
		t.Error("the empty folder stays")
	}
	must(t, l.save(x.dst))

	// Renaming the shared folder renames all its events.
	must(t, os.Rename(p("julia"), p("Julia K")))
	must(t, os.Rename(p("best/lake.jpg"), p("Julia K/lake.jpg")))
	l = x.open()
	for _, e := range l.Events {
		if e.Name != "Julia K" {
			t.Errorf("name %q", e.Name)
		}
	}
	if p := x.copy(l); len(p.jobs) != 0 {
		t.Errorf("%d jobs", len(p.jobs))
	}
}

func TestCleanName(t *testing.T) {
	for in, want := range map[string]string{"Anna: 30/40?": "Anna- 30-40-", " .hidden. ": "hidden", "con": "_con", "Aux.old": "_Aux.old", "Console": "Console", "_misc": "__misc", "..": ""} {
		if got := cleanName(in); got != want || cleanName(got) != got {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

// old puts a copy where version 1.1 had it.
func (x *tree) old(l *Library, src, dst, intended string) {
	x.t.Helper()
	c := l.ledger.entries[src]
	from, to := filepath.Join(x.dst, filepath.FromSlash(c.Dst)), filepath.Join(x.dst, filepath.FromSlash(dst))
	must(x.t, os.MkdirAll(filepath.Dir(to), 0o755))
	must(x.t, os.Rename(from, to))
	removeEmpty(filepath.Dir(from), x.dst)
	c.Dst, c.For = dst, intended
	must(x.t, l.ledger.add(c))
}

func TestMigrateRenamedFolder(t *testing.T) {
	x := newTree(t)
	for _, n := range []string{"1", "2", "3"} {
		x.photo(n+".jpg", "2014:01:23 14:35:1"+n, n)
	}
	l := x.open()
	must(t, l.SetEvent(l.Events[0].ID, ".Anna", StatusNamed))
	must(t, l.save(x.dst))
	x.copy(l)
	const dir = "2014/2014-01-23 .Anna/"
	x.old(l, "1.jpg", dir+"2014-01-23_14-35-11.jpg", dir+"2014-01-23_14-35-11") // was found in a renamed folder
	x.old(l, "2.jpg", dir+"cake.jpg", dir+"2014-01-23_14-35-12")
	x.old(l, "3.jpg", "best/song.jpg", dir+"2014-01-23_14-35-13")
	want := []string{"Anna/2014-01-23_14-35-11.jpg", "Anna/cake.jpg", "best/song.jpg"}
	for range 2 {
		l = x.open()
		x.copy(l)
		x.expect(want...)
	}

	// The photo in "best" stays there when the event folder gets another name.
	must(t, os.Rename(filepath.Join(x.dst, "Anna"), filepath.Join(x.dst, "Party")))
	for range 2 {
		l = x.open()
		x.copy(l)
		x.expect("Party/2014-01-23_14-35-11.jpg", "Party/cake.jpg", "best/song.jpg")
	}

	// An event of that name does not change the folder of the user.
	x.photo("4.jpg", "2015:01:23 14:35:12", "4")
	l = x.open()
	must(t, l.SetEvent(l.Events[1].ID, "BEST", StatusNamed))
	if n, err := l.fixCase(true); n != 0 || err != nil {
		t.Errorf("%d folders to rename, %v", n, err)
	}
}

func TestMovedFilesKeepOldFolder(t *testing.T) {
	x := newTree(t)
	x.photo("1.jpg", "2014:01:23 14:35:12", "1")
	l := x.open()
	must(t, l.SetEvent(l.Events[0].ID, "Party", StatusNamed))
	must(t, l.save(x.dst))
	x.copy(l)
	x.old(l, "1.jpg", "2014/2014-01-23 Party/2014-01-23_14-35-12.jpg", "")
	must(t, os.Mkdir(filepath.Join(x.dst, "best"), 0o755))
	must(t, os.Rename(filepath.Join(x.dst, "2014", "2014-01-23 Party", "2014-01-23_14-35-12.jpg"), filepath.Join(x.dst, "best", "a.jpg")))
	l = x.open()
	if x.copy(l); l.Events[0].Name != "Party" {
		t.Errorf("name %q", l.Events[0].Name)
	}
	x.expect("best/a.jpg")
}

func TestLinkIntoSource(t *testing.T) {
	x := newTree(t)
	x.photo("1.jpg", "2014:01:23 14:35:12", "1")
	l := x.open()
	must(t, l.SetEvent(l.Events[0].ID, "Party", StatusNamed))
	if err := os.Symlink(x.src, filepath.Join(x.dst, "Party")); err != nil {
		t.Skip(err)
	}
	src, err := filepath.EvalSymlinks(x.src)
	must(t, err)
	l.Src = src
	p, err := l.Plan()
	must(t, err)
	l.Run(t.Context(), p, func(_ string, _ int64, err error) {
		if err == nil {
			t.Error("copied into the source")
		}
	})
	if err := l.runJob(job{src: "1.jpg", old: "Party/1.jpg", dst: "Anna/1.jpg"}); err == nil {
		t.Error("moved an original")
	}
	if got := files(t, x.src); len(got) != 1 {
		t.Errorf("source: %v", got)
	}
}

func TestMigratedCopyFollowsDate(t *testing.T) {
	x := newTree(t)
	x.photo("1.jpg", "2014:01:23 14:35:12", "1")
	l := x.open()
	must(t, l.SetEvent(l.Events[0].ID, "Anna", StatusNamed))
	must(t, l.save(x.dst))
	x.copy(l)
	x.old(l, "1.jpg", "2014/2014-01-23 Anna/2014-01-23_14-35-12.jpg", "2014/2014-01-23 Anna/2014-01-23_14-35-12")
	l = x.open()
	must(t, l.Update(func() error { return l.Shift([]string{l.assets["1.jpg"].ID}, 60) }))
	x.copy(l)
	x.expect("Anna/2014-01-23_15-35-12.jpg")
}
