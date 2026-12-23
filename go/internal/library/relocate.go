package library

import (
	"errors"
	"io/fs"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// Relocate finds copies that the user moved or renamed outside of fotosort, so
// they are not copied again. An event whose folder got another name takes it
// over; everything else stays where the user put it.
func (l *Library) Relocate() (changed bool, err error) {
	missing := map[int64][]ledgerLine{}
	owned := map[string]bool{}
	for _, c := range l.ledger.entries {
		if isFile(filepath.Join(l.Dst, filepath.FromSlash(c.Dst))) {
			owned[c.Dst] = true
		} else {
			missing[c.Size] = append(missing[c.Size], c)
		}
	}
	if len(missing) == 0 {
		return false, nil
	}
	found := map[string]ledgerLine{} // by source
	err = filepath.WalkDir(l.Dst, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil //nolint:nilerr // what cannot be read cannot be found
		}
		if strings.HasPrefix(d.Name(), ".") && p != l.Dst {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(l.Dst, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		st, err := d.Info()
		if err != nil || owned[rel] || len(missing[st.Size()]) == 0 {
			return nil //nolint:nilerr // see above
		}
		sum, err := hashFile(p)
		if err != nil {
			return nil //nolint:nilerr // see above
		}
		// Of several identical files, the one with the same name fits best.
		best := -1
		for i, c := range missing[st.Size()] {
			if l.sum(&c) == sum && (best < 0 || path.Base(c.Dst) == path.Base(rel)) {
				best = i
			}
			missing[st.Size()][i] = c
		}
		if best >= 0 {
			c := missing[st.Size()][best]
			missing[st.Size()] = append(missing[st.Size()][:best:best], missing[st.Size()][best+1:]...)
			c.Dst = rel
			found[c.Src] = c
		}
		return nil
	})
	if err != nil || len(found) == 0 {
		return false, err
	}
	groups := map[string][]*Event{}
	for _, e := range l.Events {
		if e.Status == StatusNamed {
			dir := strings.ToLower(l.Folder(e))
			groups[dir] = append(groups[dir], e)
		}
	}
	// Names are saved before the places: after a failure, the copies are found
	// again. The other way round, they would move back to the old name.
	renamed := map[string]string{}
	err = l.Update(func() error {
		for before, g := range groups {
			if l.adoptName(g, found) {
				renamed[before] = l.Folder(g[0])
			}
		}
		return nil
	})
	if err != nil {
		return false, err
	}
	// Copies that were moved out of a renamed folder before stay where they are.
	for _, c := range l.ledger.entries {
		p := undated(c.For)
		if name, ok := renamed[strings.ToLower(path.Dir(p))]; ok {
			c.For = path.Join(name, path.Base(p))
			if err := l.ledger.add(c); err != nil {
				return false, err
			}
		}
	}
	place := func(a *Asset, dir string) error {
		for _, f := range a.Files {
			c, ok := found[f.Rel]
			if !ok {
				continue
			}
			c.For = ""
			if dir != "" {
				c.For = path.Join(dir, a.targetStem())
			}
			if err := l.ledger.add(c); err != nil {
				return err
			}
			delete(found, f.Rel)
		}
		return nil
	}
	for _, e := range l.Events {
		for _, a := range l.Sorted(e) {
			err = errors.Join(err, place(a, l.folderFor(e, a)))
		}
	}
	for _, a := range l.Scan.Assets {
		if a.Source == SourceNone {
			err = errors.Join(err, place(a, noDateDir))
		}
	}
	return true, err
}

// adoptName renames the events of one folder if all copies in it are together
// in another folder, which means that the user renamed it.
func (l *Library) adoptName(events []*Event, found map[string]ledgerLine) bool {
	dir, before := "", l.Folder(events[0])
	for _, e := range events {
		for _, k := range e.Assets {
			for _, f := range l.assets[k].Files {
				old, copied := l.ledger.entries[f.Rel]
				if !copied || !strings.EqualFold(undated(path.Dir(old.Dst)), before) {
					continue // was not in this folder
				}
				c, ok := found[f.Rel]
				to := undated(path.Dir(c.Dst))
				if !ok || dir != "" && dir != to || exists(filepath.Join(l.Dst, filepath.FromSlash(path.Dir(old.Dst)))) {
					return false // files were moved, not the folder
				}
				dir = to
			}
		}
	}
	if dir == "" || cleanName(dir) != dir {
		return false
	}
	for _, other := range l.Events {
		if !slices.Contains(events, other) && strings.EqualFold(l.Folder(other), dir) {
			return false
		}
	}
	for k, m := range l.Missing {
		if m.Status == StatusNamed && strings.EqualFold(cleanName(m.Name), before) {
			m.Name = dir
			l.Missing[k] = m
		}
	}
	for _, e := range events {
		e.Name = dir
	}
	return true
}

// sum returns the checksum of a copy. Version 1.0 did not record it, but the
// original has the same as long as it was not edited.
func (l *Library) sum(c *ledgerLine) string {
	if c.Sum == "" {
		if p := filepath.Join(l.Src, filepath.FromSlash(c.Src)); unchanged(p, *c) {
			c.Sum, _ = hashFile(p)
		}
	}
	return c.Sum
}
