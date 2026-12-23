package web

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

var errLanguage = errors.New("please choose en or de")

func languagePath() (string, error) {
	dir, err := os.UserConfigDir()
	return filepath.Join(dir, "fotosort", "language"), err
}

// Language returns the language that the user chose for the page and the
// command line: "en", the default, or "de".
func Language() string {
	if p, err := languagePath(); err == nil {
		if b, err := os.ReadFile(p); err == nil && strings.TrimSpace(string(b)) == "de" {
			return "de"
		}
	}
	return "en"
}

// SetLanguage remembers the language.
func SetLanguage(l string) error {
	if l != "en" && l != "de" {
		return errLanguage
	}
	p, err := languagePath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	return os.WriteFile(p, []byte(l+"\n"), 0o600)
}

func (s *Server) getLanguage(w http.ResponseWriter, _ *http.Request) { writeJSON(w, Language()) }

func (s *Server) postLanguage(w http.ResponseWriter, r *http.Request) {
	var l string
	err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&l)
	if err == nil {
		err = SetLanguage(l)
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	writeJSON(w, l)
}
