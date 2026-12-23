package web

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/benascode/fotosort/go/internal/library"
	"github.com/benascode/fotosort/go/internal/media"
)

type folderList struct {
	Path        string   `json:"path"`
	Parent      string   `json:"parent"`
	Folders     []string `json:"folders"`
	Places      []string `json:"places"`
	Media       int      `json:"media"`
	Destination string   `json:"destination"`
}

// listFolder feeds the folder chooser of the page.
func listFolder(p string) (*folderList, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	if p == "" {
		p = home
	}
	if p, err = filepath.Abs(p); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(p)
	if err != nil {
		return nil, err
	}
	l := &folderList{Path: p, Parent: filepath.Dir(p), Folders: []string{}, Destination: library.DefaultDestination(p)}
	if l.Parent == p {
		l.Parent, l.Destination = "", ""
	}
	for _, e := range entries {
		x := media.Ext(e.Name())
		switch {
		case strings.HasPrefix(e.Name(), "."):
		case e.IsDir(), e.Type()&os.ModeSymlink != 0 && isFolder(filepath.Join(p, e.Name())):
			l.Folders = append(l.Folders, e.Name())
		case media.Photo[x] || media.Video[x]:
			l.Media++
		}
	}
	candidates := []string{home}
	for _, d := range []string{"Pictures", "Documents", "Downloads", "Desktop"} {
		candidates = append(candidates, filepath.Join(home, d))
	}
	switch runtime.GOOS {
	case "windows":
		for c := 'A'; c <= 'Z'; c++ {
			candidates = append(candidates, string(c)+`:\`)
		}
	case "darwin":
		candidates = append(candidates, "/Volumes")
	default:
		candidates = append(candidates, "/media/"+filepath.Base(home), "/run/media/"+filepath.Base(home), "/mnt")
	}
	for _, c := range candidates {
		if isFolder(c) {
			l.Places = append(l.Places, c)
		}
	}
	return l, nil
}

func isFolder(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

// recentFolders is a pair of folders that was used before.
type recentFolders struct {
	Source      string `json:"source"`
	Destination string `json:"destination"`
}

func recentPath() (string, error) {
	dir, err := os.UserConfigDir()
	return filepath.Join(dir, "fotosort", "recent.json"), err
}

func loadRecent() []recentFolders {
	out := []recentFolders{}
	if p, err := recentPath(); err == nil {
		if b, err := os.ReadFile(p); err == nil && json.Unmarshal(b, &out) != nil {
			return []recentFolders{}
		}
	}
	return slices.DeleteFunc(out, func(r recentFolders) bool { return !isFolder(r.Source) || !isFolder(r.Destination) })
}

// rememberRecent is a convenience, so failures are ignored.
func rememberRecent(src, dst string) {
	r := recentFolders{src, dst}
	list := slices.DeleteFunc(loadRecent(), func(x recentFolders) bool { return x == r })
	list = append([]recentFolders{r}, list...)
	p, err := recentPath()
	if err != nil || os.MkdirAll(filepath.Dir(p), 0o700) != nil {
		return
	}
	if b, err := json.Marshal(list[:min(5, len(list))]); err == nil {
		_ = os.WriteFile(p, b, 0o600)
	}
}
