package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestServer(t *testing.T) {
	d := t.TempDir()
	src, dst := filepath.Join(d, "photos"), filepath.Join(d, "sorted")
	must(t, os.Mkdir(src, 0o755))
	must(t, os.WriteFile(filepath.Join(src, "IMG_20140123_143512.jpg"), []byte("not really a photo"), 0o644))
	for _, v := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_CACHE_HOME", "AppData", "LocalAppData"} { // recent folders and previews
		t.Setenv(v, t.TempDir())
	}
	s, err := New(t.Context(), func() {}, "test")
	must(t, err)
	s.key = "secret"
	defer s.Close()
	h := s.Handler()
	key, session := "", "1"
	do := func(method, target, host, body string, header bool) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, target, strings.NewReader(body))
		r.Host = host
		if header {
			r.Header.Set("X-Fotosort", session)
		}
		if key != "" {
			r.Header.Set("Cookie", "fotosort-1234="+key)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	const local = "127.0.0.1:1234"
	if w := do("GET", "/api/state", local, "", true); w.Code != http.StatusForbidden {
		t.Errorf("missing key: %d", w.Code)
	}
	if w := do("GET", "/?key=wrong", local, "", true); w.Code != http.StatusForbidden {
		t.Errorf("wrong key: %d", w.Code)
	}
	if w := do("GET", "/?key=secret", local, "", true); w.Code != http.StatusSeeOther || len(w.Result().Cookies()) != 1 {
		t.Errorf("right key: %d", w.Code)
	}
	ticket := strings.TrimPrefix(s.Ticket(local), "http://"+local)
	for _, want := range []int{http.StatusSeeOther, http.StatusForbidden} {
		if w := do("GET", ticket, local, "", false); w.Code != want {
			t.Errorf("ticket: %d, want %d", w.Code, want)
		}
	}
	key = "secret"
	if w := do("GET", "/api/state", "evil.example:1234", "", true); w.Code != http.StatusForbidden {
		t.Errorf("foreign host: %d", w.Code)
	}
	if w := do("POST", "/api/copy", local, "", false); w.Code != http.StatusForbidden {
		t.Errorf("missing header: %d", w.Code)
	}
	if w := do("GET", "/api/state", local, "", false); w.Code != http.StatusConflict {
		t.Errorf("state without a folder: %d", w.Code)
	}
	if w := do("POST", "/api/open", local, `{"source":""}`, true); w.Code != http.StatusBadRequest {
		t.Errorf("no folder: %d", w.Code)
	}
	if w := do("POST", "/api/language", local, `"fr"`, true); w.Code != http.StatusBadRequest || Language() != "en" {
		t.Errorf("unknown language: %d", w.Code)
	}
	if w := do("POST", "/api/language", local, `"de"`, true); w.Code != http.StatusOK || Language() != "de" {
		t.Errorf("language: %d", w.Code)
	}
	body, err := json.Marshal(recentFolders{src, dst})
	must(t, err)
	if w := do("POST", "/api/open", local, string(body), true); w.Code != http.StatusOK {
		t.Fatalf("open: %d %s", w.Code, w.Body)
	}
	s.work.Wait()
	if r := loadRecent(); len(r) != 1 {
		t.Errorf("recent folders: %v", r)
	}
	if w := do("POST", "/api/event", local, `{"id":1,"name":"Old tab","status":"named"}`, true); w.Code != http.StatusConflict {
		t.Errorf("change from another session: %d", w.Code)
	}
	session = s.session
	var list folderList
	must(t, json.Unmarshal(do("GET", "/api/folders?path="+url.QueryEscape(filepath.Dir(src)), local, "", false).Body.Bytes(), &list))
	if !slices.Contains(list.Folders, "photos") {
		t.Errorf("folders: %+v", list)
	}
	if w := do("GET", "/", local, "", false); w.Code != http.StatusOK {
		t.Errorf("page: %d", w.Code)
	}
	if w := do("GET", "/api/file/..%2f..%2fetc%2fpasswd", local, "", false); w.Code != http.StatusNotFound {
		t.Errorf("unknown file: %d", w.Code)
	}
	if w := do("POST", "/api/event", local, `{"id":1,"name":"  ","status":"named"}`, true); w.Code != http.StatusBadRequest {
		t.Errorf("empty name: %d", w.Code)
	}
	w := do("POST", "/api/event", local, `{"id":1,"name":"Party","status":"named"}`, true)
	var got struct{ Events []eventView }
	must(t, json.Unmarshal(w.Body.Bytes(), &got))
	if len(got.Events) != 1 || got.Events[0].Folder != "Party" {
		t.Errorf("state: %+v", got)
	}
	if w := do("POST", "/api/copy", local, "", true); w.Code != http.StatusOK {
		t.Errorf("copy: %d %s", w.Code, w.Body)
	}
	s.work.Wait()
	if _, err := os.Stat(filepath.Join(dst, "Party", "2014-01-23_14-35-12.jpg")); err != nil {
		t.Error(err)
	}
}

// TestTranslations looks for texts of the page that are missing in German.
func TestTranslations(t *testing.T) {
	read := func(name string) string {
		b, err := webFiles.ReadFile("static/" + name)
		must(t, err)
		return string(b)
	}
	german := read("i18n.js")
	var texts []string
	for _, m := range regexp.MustCompile(`\bt\("([^"]+)"`).FindAllStringSubmatch(read("app.js"), -1) {
		texts = append(texts, m[1])
	}
	for _, m := range regexp.MustCompile(`<\w+([^>]*) data-t="([^"]+)"[^>]*>([^<]*)`).FindAllStringSubmatch(read("index.html"), -1) {
		for attribute := range strings.FieldsSeq(m[2]) {
			text := m[3]
			if attribute != "text" {
				text = regexp.MustCompile(`\b` + attribute + `="([^"]+)"`).FindStringSubmatch(m[1])[1]
			}
			texts = append(texts, text)
		}
	}
	if len(texts) < 60 {
		t.Errorf("only %d texts found", len(texts))
	}
	for _, text := range texts {
		if !strings.Contains(german, "\n  \""+text+"\": \"") {
			t.Errorf("not translated: %q", text)
		}
	}
}

func TestServeMedia(t *testing.T) {
	for content, want := range map[string]string{
		"<!doctype html><h1>a page</h1>": "application/octet-stream",
		"\xff\xd8\xff\xe0 a photo":       "image/jpeg",
	} {
		p := filepath.Join(t.TempDir(), "file.unknown")
		must(t, os.WriteFile(p, []byte(content), 0o644))
		w := httptest.NewRecorder()
		serveMedia(w, httptest.NewRequest(http.MethodGet, "/api/file/1", nil), p)
		if got := w.Header().Get("Content-Type"); got != want || w.Body.String() != content {
			t.Errorf("%s, want %s", got, want)
		}
	}
}

func TestQuitWhenClosed(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	ctx, quit := context.WithCancel(t.Context())
	s, err := New(ctx, quit, "test")
	must(t, err)
	page, closePage := context.WithCancel(ctx)
	closed := make(chan struct{})
	go func() {
		s.getAlive(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/alive", nil).WithContext(page))
		close(closed)
	}()
	for open := 0; open == 0; time.Sleep(time.Millisecond) {
		s.mu.Lock()
		open = s.pages
		s.mu.Unlock()
	}
	go s.QuitWhenClosed(100 * time.Millisecond)
	select {
	case <-ctx.Done():
		t.Fatal("ended although a page is open")
	case <-time.After(400 * time.Millisecond):
	}
	closePage()
	<-closed
	select {
	case <-ctx.Done():
	case <-time.After(5 * time.Second):
		t.Error("still running without a page")
	}
}
