// Package library groups photos into events and copies them into folders.
package library

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/benascode/fotosort/go/internal/media"
)

const stateDir = ".fotosort" // in the destination

type manualDate struct {
	Time    time.Time `json:"time"`
	HasTime bool      `json:"hasTime"`
}

// state is saved after every change, so work can be interrupted at any time.
type state struct {
	Source string                `json:"source"`
	NextID int                   `json:"nextId"`
	Events []*Event              `json:"events"`
	Dates  map[string]manualDate `json:"dates"`
	// Missing remembers the event of files that could not be found, for
	// example because a folder was not readable for a while.
	Missing map[string]Event `json:"missing"`
}

func loadState(dst, src string) (*state, error) {
	s := &state{Source: src, NextID: 1, Dates: map[string]manualDate{}, Missing: map[string]Event{}}
	b, err := os.ReadFile(filepath.Join(dst, stateDir, "state.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, s); err != nil {
		return nil, fmt.Errorf("damaged state file: %w", err)
	}
	if s.Source != src {
		return nil, fmt.Errorf("%s already belongs to the source %s; choose another destination", dst, s.Source)
	}
	if s.Dates == nil {
		s.Dates = map[string]manualDate{}
	}
	if s.Missing == nil {
		s.Missing = map[string]Event{}
	}
	return s, nil
}

func (s *state) save(dst string) error {
	b, err := json.MarshalIndent(s, "", " ")
	if err != nil {
		return err
	}
	dir := filepath.Join(dst, stateDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp := filepath.Join(dir, "state.json.tmp")
	// Created anew, so that a link in its place is not followed.
	if err := os.Remove(tmp); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, "state.json"))
}

// ledger records which source file was copied to which place. It is append
// only: the last entry for a source file counts.
type ledger struct {
	path    string
	entries map[string]ledgerLine // by source
}

type ledgerLine struct {
	Src   string `json:"src"`
	Dst   string `json:"dst"`
	Size  int64  `json:"size"` // of the source when it was copied
	MTime int64  `json:"mtime"`
	Sum   string `json:"sum,omitempty"`
	// For is where the copy belonged when the user moved it elsewhere. It
	// stays there until the decision in fotosort changes.
	For string `json:"for,omitempty"`
}

func openLedger(dst string) (*ledger, error) {
	l := &ledger{path: filepath.Join(dst, stateDir, "copied.jsonl"), entries: map[string]ledgerLine{}}
	f, err := os.Open(l.path)
	if errors.Is(err, fs.ErrNotExist) {
		return l, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		var e ledgerLine
		if json.Unmarshal(sc.Bytes(), &e) == nil && e.Src != "" && filepath.IsLocal(filepath.FromSlash(e.Dst)) { // a crash may leave a partial line
			l.entries[e.Src] = e
		}
	}
	return l, sc.Err()
}

func (l *ledger) add(e ledgerLine) error {
	b, err := json.Marshal(e)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	// The leading newline separates the entry from a partial line.
	_, err = f.WriteString("\n" + string(b))
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	l.entries[e.Src] = e
	return nil
}

// Library is the scanned source together with the user's decisions.
type Library struct {
	*state
	Src, Dst string
	Scan     *ScanResult
	assets   map[string]*Asset // by key
	byID     map[string]*Asset
	ledger   *ledger
}

// Open reads the photos and combines them with earlier decisions.
func Open(src, dst string, progress func(done, total int)) (*Library, error) {
	st, err := loadState(dst, src)
	if err != nil {
		return nil, err
	}
	led, err := openLedger(dst)
	if err != nil {
		return nil, err
	}
	known := map[string]bool{}
	for _, e := range st.Events {
		for _, k := range e.Assets {
			known[k] = true
		}
	}
	for k := range st.Dates {
		known[k] = true
	}
	for k := range st.Missing {
		known[k] = true
	}
	res, err := scan(src, func(rel string) bool { return known[rel] }, progress)
	if err != nil {
		return nil, err
	}
	l := &Library{state: st, Src: src, Dst: dst, Scan: res, ledger: led, assets: map[string]*Asset{}, byID: map[string]*Asset{}}
	for _, a := range res.Assets {
		// A JPEG that was added next to a known raw file now leads the group.
		for _, f := range a.Files[1:] {
			if !known[a.Key()] && known[f.Rel] {
				st.renameKey(f.Rel, a.Key())
				known[a.Key()] = true
			}
		}
		l.assets[a.Key()] = a
		l.byID[a.ID] = a
		if a.Source == SourceNone && !a.Scanned.IsZero() && st.decided(a.Key()) {
			a.Time, a.HasTime, a.Source = a.Scanned, true, SourceMeta // sorted by an earlier version
		}
		if d, ok := st.Dates[a.Key()]; ok {
			a.Time, a.HasTime, a.Source = d.Time, d.HasTime, SourceManual
		}
	}
	l.reconcile()
	spelling := map[string]string{} // the first event decides
	for _, e := range l.Events {
		if e.Status == StatusNamed {
			k := strings.ToLower(e.Name)
			if spelling[k] == "" {
				spelling[k] = e.Name
			}
			e.Name = spelling[k]
		}
	}
	if _, err := l.Relocate(); err != nil {
		return nil, err
	}
	return l, l.save(dst)
}

// Update changes decisions and saves them. If either fails, everything is as
// before: a repeated time shift, for example, must not add up.
func (l *Library) Update(change func() error) error {
	type date struct {
		t       time.Time
		hasTime bool
		source  Source
	}
	before := *l.state
	before.Dates, before.Missing = maps.Clone(l.Dates), maps.Clone(l.Missing)
	before.Events = nil
	for _, e := range l.Events {
		c := *e
		c.Assets = slices.Clone(e.Assets)
		before.Events = append(before.Events, &c)
	}
	dates := make([]date, len(l.Scan.Assets))
	for i, a := range l.Scan.Assets {
		dates[i] = date{a.Time, a.HasTime, a.Source}
	}
	err := change()
	if err == nil {
		if err = l.save(l.Dst); err != nil {
			err = fmt.Errorf("saving failed, nothing was changed: %w", err)
		}
	}
	if err != nil {
		*l.state = before
		for i, a := range l.Scan.Assets {
			a.Time, a.HasTime, a.Source = dates[i].t, dates[i].hasTime, dates[i].source
		}
	}
	return err
}

// Asset returns an asset by its ID, or nil. It needs no lock.
func (l *Library) Asset(id string) *Asset { return l.byID[id] }

// Path returns the place of the file that represents an asset.
func (l *Library) Path(a *Asset) string { return filepath.Join(l.Src, filepath.FromSlash(a.Key())) }

// decided tells whether an asset is in an event that was named or skipped.
func (s *state) decided(key string) bool {
	if m, ok := s.Missing[key]; ok {
		return m.Status != StatusOpen
	}
	return slices.ContainsFunc(s.Events, func(e *Event) bool {
		return e.Status != StatusOpen && slices.Contains(e.Assets, key)
	})
}

func (s *state) renameKey(old, key string) {
	for _, e := range s.Events {
		for i, k := range e.Assets {
			if k == old {
				e.Assets[i] = key
			}
		}
	}
	if d, ok := s.Dates[old]; ok {
		s.Dates[key] = d
		delete(s.Dates, old)
	}
	if m, ok := s.Missing[old]; ok {
		s.Missing[key] = m
		delete(s.Missing, old)
	}
}

// updateMissing lets missing files follow changes of their event.
func (s *state) updateMissing(id int, e *Event) {
	for k, m := range s.Missing {
		if m.ID == id {
			s.Missing[k] = Event{ID: e.ID, Name: e.Name, Status: e.Status}
		}
	}
}

// reconcile adapts saved events to files that were added or removed.
func (l *Library) reconcile() {
	fresh := len(l.Events) == 0
	seen := map[string]bool{}
	for _, e := range l.Events {
		e.Assets = slices.DeleteFunc(e.Assets, func(k string) bool {
			a := l.assets[k]
			if a == nil {
				l.Missing[k] = Event{ID: e.ID, Name: e.Name, Status: e.Status}
				return true
			}
			gone := a.Source == SourceNone || seen[k]
			seen[k] = true
			return gone
		})
	}
	var added []*Asset
	for _, a := range l.Scan.Assets {
		if a.Source == SourceNone || seen[a.Key()] {
			continue
		}
		if m, ok := l.Missing[a.Key()]; ok {
			delete(l.Missing, a.Key())
			e, err := l.event(m.ID)
			if err != nil {
				e = &Event{ID: m.ID, Name: m.Name, Status: m.Status}
				l.Events = append(l.Events, e)
			}
			e.Assets = append(e.Assets, a.Key())
			l.sortEvent(e)
			continue
		}
		if fresh || !l.join(a) {
			added = append(added, a)
		}
	}
	sortAssets(added)
	for _, g := range proposeEvents(added) {
		l.newEvent(g)
	}
	l.tidy()
}

func (l *Library) newEvent(as []*Asset) *Event {
	e := &Event{ID: l.NextID, Status: StatusOpen}
	l.NextID++
	for _, a := range as {
		e.Assets = append(e.Assets, a.Key())
	}
	l.Events = append(l.Events, e)
	return e
}

// join puts an asset into the event that covers its day, if there is one.
func (l *Library) join(a *Asset) bool {
	for _, e := range l.Events {
		if len(e.Assets) == 0 {
			continue
		}
		first, last := l.Span(e)
		if d := media.DayOf(a.Time); !d.Before(media.DayOf(first)) && !d.After(media.DayOf(last)) {
			e.Assets = append(e.Assets, a.Key())
			l.sortEvent(e)
			return true
		}
	}
	return false
}

// Sorted returns the assets of an event, oldest first.
func (l *Library) Sorted(e *Event) []*Asset {
	as := make([]*Asset, 0, len(e.Assets))
	for _, k := range e.Assets {
		as = append(as, l.assets[k])
	}
	sortAssets(as)
	return as
}

func (l *Library) sortEvent(e *Event) {
	as := l.Sorted(e)
	e.Assets = e.Assets[:0]
	for _, a := range as {
		e.Assets = append(e.Assets, a.Key())
	}
}

// Span returns the times of the first and the last asset.
func (l *Library) Span(e *Event) (first, last time.Time) {
	return l.assets[e.Assets[0]].Time, l.assets[e.Assets[len(e.Assets)-1]].Time
}

// tidy removes empty events and restores the chronological order.
func (l *Library) tidy() {
	l.Events = slices.DeleteFunc(l.Events, func(e *Event) bool { return len(e.Assets) == 0 })
	for _, e := range l.Events {
		l.sortEvent(e)
	}
	slices.SortStableFunc(l.Events, func(a, b *Event) int {
		x, y := l.assets[a.Assets[0]], l.assets[b.Assets[0]]
		if c := x.Time.Compare(y.Time); c != 0 {
			return c
		}
		return strings.Compare(x.Key(), y.Key())
	})
}

func (l *Library) event(id int) (*Event, error) {
	for _, e := range l.Events {
		if e.ID == id {
			return e, nil
		}
	}
	return nil, fmt.Errorf("event %d does not exist", id)
}

// SetEvent names, skips or reopens an event.
func (l *Library) SetEvent(id int, name string, status Status) error {
	e, err := l.event(id)
	if err != nil {
		return err
	}
	name = strings.Join(strings.Fields(name), " ")
	switch status {
	case StatusNamed:
		if cleanName(name) == "" {
			return errors.New("please enter a name")
		}
	case StatusOpen, StatusSkipped:
	default:
		return fmt.Errorf("invalid status %q", status)
	}
	e.Name, e.Status = name, status
	l.updateMissing(id, e)
	if status == StatusNamed {
		l.respell(name)
	}
	return nil
}

// respell gives all events of a folder the same name. File systems disagree
// whether "Party" and "party" are the same.
func (l *Library) respell(name string) {
	same := func(e Event) bool {
		return e.Status == StatusNamed && strings.EqualFold(e.Name, name)
	}
	for _, e := range l.Events {
		if same(*e) {
			e.Name = name
		}
	}
	for k, m := range l.Missing {
		if same(m) {
			m.Name = name
			l.Missing[k] = m
		}
	}
}

// Merge moves the assets of the second event into the first one.
func (l *Library) Merge(id, other int) error {
	a, err := l.event(id)
	if err != nil {
		return err
	}
	b, err := l.event(other)
	if err != nil {
		return err
	}
	if a == b {
		return errors.New("cannot merge an event with itself")
	}
	if a.Status != StatusNamed && b.Status == StatusNamed {
		a.Name, a.Status = b.Name, b.Status
	}
	a.Assets = append(a.Assets, b.Assets...)
	b.Assets = nil
	l.updateMissing(a.ID, a)
	l.updateMissing(b.ID, a)
	l.tidy()
	return nil
}

// Split starts a new event at the given asset.
func (l *Library) Split(id int, assetID string) error {
	e, err := l.event(id)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(e.Assets, func(k string) bool { return l.assets[k].ID == assetID })
	if i <= 0 {
		return errors.New("cannot split here")
	}
	rest := l.newEvent(nil)
	rest.Assets = slices.Clone(e.Assets[i:])
	e.Assets = e.Assets[:i]
	l.tidy()
	return nil
}

// SplitDays turns every day of an event into an event of its own.
func (l *Library) SplitDays(id int) error {
	e, err := l.event(id)
	if err != nil {
		return err
	}
	as := l.Sorted(e)
	e.Assets = nil
	cur := e
	for i, a := range as {
		if i > 0 && !media.DayOf(as[i-1].Time).Equal(media.DayOf(a.Time)) {
			cur = l.newEvent(nil)
		}
		cur.Assets = append(cur.Assets, a.Key())
	}
	l.tidy()
	return nil
}

// SkipSmall skips all open events with at most n photos.
func (l *Library) SkipSmall(n int) int {
	c := 0
	for _, e := range l.Events {
		if e.Status == StatusOpen && len(e.Assets) <= n {
			e.Status = StatusSkipped
			c++
		}
	}
	return c
}

// SetDate dates assets by hand. An empty date means: use the suggestion.
func (l *Library) SetDate(ids []string, date string) error {
	var day time.Time
	if date != "" {
		var err error
		if day, err = time.Parse(time.DateOnly, date); err != nil || !media.InRange(day) {
			return errors.New("invalid date")
		}
	}
	return l.redate(ids, func(a *Asset) (time.Time, bool, error) {
		switch {
		case date == "":
			return a.Suggestion(), true, nil
		case a.HasTime:
			return day.Add(a.Time.Sub(media.DayOf(a.Time))), true, nil
		}
		return day, false, nil
	})
}

// Shift corrects a camera clock or a time zone.
func (l *Library) Shift(ids []string, minutes int) error {
	return l.redate(ids, func(a *Asset) (time.Time, bool, error) {
		if a.Source == SourceNone || !a.HasTime {
			return time.Time{}, false, errors.New("please select only files with a known time")
		}
		t := a.Time.Add(time.Duration(minutes) * time.Minute)
		if !media.InRange(t) {
			return time.Time{}, false, errors.New("invalid date")
		}
		return t, true, nil
	})
}

func (l *Library) redate(ids []string, date func(a *Asset) (t time.Time, hasTime bool, err error)) error {
	type change struct {
		a       *Asset
		t       time.Time
		hasTime bool
	}
	var changes []change
	for _, id := range ids {
		a := l.byID[id]
		if a == nil {
			return fmt.Errorf("unknown photo %q", id)
		}
		t, hasTime, err := date(a)
		if err != nil {
			return err
		}
		changes = append(changes, change{a, t, hasTime})
	}
	picked := map[string]bool{}
	var moved []*Asset
	for _, c := range changes {
		a := c.a
		picked[a.Key()] = true
		if a.Source == SourceNone || !media.DayOf(a.Time).Equal(media.DayOf(c.t)) {
			moved = append(moved, a)
		}
		a.Time, a.HasTime, a.Source = c.t, c.hasTime, SourceManual
		l.Dates[a.Key()] = manualDate{a.Time, a.HasTime}
	}
	leaving := map[string]bool{}
	for _, a := range moved {
		leaving[a.Key()] = true
	}
	for _, e := range l.Events {
		// An event that is corrected as a whole keeps its name.
		if !slices.ContainsFunc(e.Assets, func(k string) bool { return !picked[k] }) {
			for _, k := range e.Assets {
				delete(leaving, k)
			}
			continue
		}
		e.Assets = slices.DeleteFunc(e.Assets, func(k string) bool { return leaving[k] })
	}
	l.tidy()
	sortAssets(moved)
	for _, a := range moved {
		if leaving[a.Key()] && !l.join(a) {
			l.newEvent([]*Asset{a})
		}
	}
	l.tidy()
	return nil
}
