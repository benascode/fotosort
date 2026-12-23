// Package web serves the page on which the user names the events.
package web

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/benascode/fotosort/go/internal/library"
	"github.com/benascode/fotosort/go/internal/preview"
)

//go:embed static
var webFiles embed.FS

type copyStatus struct {
	Session string   `json:"session"`
	Running bool     `json:"running"`
	Ended   bool     `json:"ended"`
	Done    int      `json:"done"`
	Total   int      `json:"total"`
	Bytes   int64    `json:"bytes"`
	Size    int64    `json:"size"`
	Errors  []string `json:"errors"`
}

type openStatus struct {
	Running bool   `json:"running"`
	Done    int    `json:"done"`
	Total   int    `json:"total"`
	Error   string `json:"error"`
}

// Server is the local web page.
type Server struct {
	mu       sync.Mutex       // guards the fields up to lastPage
	lib      *library.Library // nil until folders are chosen and read
	session  string           // changes with every opened folder
	lock     *os.File
	opening  openStatus
	status   copyStatus
	pages    int // open in the browser
	lastPage time.Time

	thumbs  *preview.Thumbnailer
	ctx     context.Context
	quit    func()
	version string
	key     string         // secret of this session
	ticket  atomic.Value   // replaces the key once, see Ticket
	work    sync.WaitGroup // reading and copying
}

// New prepares a server without a library. It calls quit when the user is done.
func New(ctx context.Context, quit func(), version string) (*Server, error) {
	thumbs, err := preview.New()
	if err != nil {
		return nil, err
	}
	return &Server{thumbs: thumbs, ctx: ctx, quit: quit, version: version, key: rand.Text()}, nil
}

// Address returns the address of the page including the key.
func (s *Server) Address(host string) string { return address(host, s.key) }

// Ticket returns an address that works only once. Other users of this computer
// can see the arguments of the command that opens the browser.
func (s *Server) Ticket(host string) string { return address(host, s.newTicket()) }

func (s *Server) newTicket() string {
	ticket := rand.Text()
	s.ticket.Store(ticket)
	time.AfterFunc(time.Minute, func() { s.ticket.CompareAndSwap(ticket, "") })
	return ticket
}

func (s *Server) postTicket(w http.ResponseWriter, _ *http.Request) { writeJSON(w, s.newTicket()) }

func address(host, key string) string { return "http://" + host + "/?key=" + key }

func cookieName(port string) string { return "fotosort-" + port }

// getAlive stays open as long as the page.
func (s *Server) getAlive(w http.ResponseWriter, r *http.Request) {
	s.count(1)
	defer s.count(-1)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	_ = http.NewResponseController(w).Flush()
	select {
	case <-r.Context().Done():
	case <-s.ctx.Done():
	}
}

func (s *Server) count(n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pages += n
	s.lastPage = time.Now()
}

// QuitWhenClosed ends the program when no page has been open for a while and
// there is no work left. It returns when the program ends.
func (s *Server) QuitWhenClosed(after time.Duration) {
	s.count(0)
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-time.After(after / 10):
		}
		s.mu.Lock()
		if s.pages > 0 || s.opening.Running || s.status.Running {
			s.lastPage = time.Now()
		}
		unused := time.Since(s.lastPage) > after
		s.mu.Unlock()
		if unused {
			s.quit()
			return
		}
	}
}

// Open checks the folders and reads them in the background.
func (s *Server) Open(src, dst string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.opening.Running || s.status.Running {
		return errors.New("please wait until fotosort has finished its work")
	}
	src, dst, err := library.CheckFolders(src, dst)
	if err != nil {
		return err
	}
	if s.lock != nil { // another folder is chosen
		_ = s.lock.Close()
		s.lock, s.lib = nil, nil
	}
	if s.lock, err = library.Lock(dst); err != nil {
		s.lock = nil
		return err
	}
	s.status, s.opening = copyStatus{}, openStatus{Running: true}
	fmt.Fprintf(os.Stderr, "Photos:      %s\nDestination: %s\n", src, dst)
	s.work.Go(func() {
		lib, err := library.Open(src, dst, func(done, total int) {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.opening.Done, s.opening.Total = done, total
		})
		s.mu.Lock()
		defer s.mu.Unlock()
		s.opening.Running = false
		if err != nil {
			fmt.Fprintln(os.Stderr, "Error:", err)
			s.opening.Error = err.Error()
			_ = s.lock.Close()
			s.lock = nil
			return
		}
		s.lib, s.session = lib, rand.Text()
		rememberRecent(src, dst)
		fmt.Fprintf(os.Stderr, "%d photos and videos, %d events, %d duplicate files\n", len(lib.Scan.Assets), len(lib.Events), len(lib.Scan.Duplicates))
	})
	return nil
}

// Close waits until the current file is copied.
func (s *Server) Close() {
	s.work.Wait()
	s.mu.Lock() // waits for a change that is being saved
	defer s.mu.Unlock()
	s.lib = nil
	if s.lock != nil {
		_ = s.lock.Close()
	}
}

// ready wraps handlers that need an open library. They hold the lock.
func (s *Server) ready(f http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.lib == nil {
			http.Error(w, "No folder is open.", http.StatusConflict)
			return
		}
		if r.Method != http.MethodGet && r.Header.Get("X-Fotosort") != s.session {
			http.Error(w, "Another folder was opened. Please reload this page.", http.StatusConflict)
			return
		}
		f(w, r)
	}
}

func (s *Server) getStatus(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	writeJSON(w, map[string]any{"opening": s.opening, "ready": s.lib != nil, "recent": loadRecent(), "version": s.version})
}

func (s *Server) getFolders(w http.ResponseWriter, r *http.Request) {
	l, err := listFolder(r.URL.Query().Get("path"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	writeJSON(w, l)
}

func (s *Server) postOpen(w http.ResponseWriter, r *http.Request) {
	var req recentFolders
	err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req)
	if err == nil && req.Source == "" {
		err = errors.New("please choose a folder")
	}
	if err == nil {
		err = s.Open(req.Source, req.Destination)
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	writeJSON(w, struct{}{})
}

func (s *Server) postQuit(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, struct{}{})
	s.quit()
}

// Handler serves the page and its API.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	web, err := fs.Sub(webFiles, "static")
	if err != nil {
		panic(err) // embedded at build time
	}
	mux.Handle("GET /", http.FileServerFS(web))
	mux.HandleFunc("GET /api/status", s.getStatus)
	mux.HandleFunc("GET /api/folders", s.getFolders)
	mux.HandleFunc("POST /api/open", s.postOpen)
	mux.HandleFunc("POST /api/quit", s.postQuit)
	mux.HandleFunc("GET /api/language", s.getLanguage)
	mux.HandleFunc("POST /api/language", s.postLanguage)
	mux.HandleFunc("POST /api/ticket", s.postTicket)
	mux.HandleFunc("GET /api/alive", s.getAlive)
	mux.HandleFunc("GET /api/state", s.ready(s.getState))
	mux.HandleFunc("GET /api/plan", s.ready(s.getPlan))
	mux.HandleFunc("GET /api/copy", s.ready(s.getCopy))
	mux.HandleFunc("GET /api/thumb/{id}", s.getThumb)
	mux.HandleFunc("GET /api/file/{id}", s.getFile)
	mux.HandleFunc("POST /api/copy", s.ready(s.startCopy))

	type request struct {
		ID     int            `json:"id"`
		Other  int            `json:"other"`
		Name   string         `json:"name"`
		Status library.Status `json:"status"`
		Asset  string         `json:"asset"`
		Assets []string       `json:"assets"`
		Date   string         `json:"date"`
		Max    int            `json:"max"`

		Minutes int `json:"minutes"`
	}
	for name, change := range map[string]func(r request) error{
		"event":     func(r request) error { return s.lib.SetEvent(r.ID, r.Name, r.Status) },
		"merge":     func(r request) error { return s.lib.Merge(r.ID, r.Other) },
		"split":     func(r request) error { return s.lib.Split(r.ID, r.Asset) },
		"splitdays": func(r request) error { return s.lib.SplitDays(r.ID) },
		"skipsmall": func(r request) error { s.lib.SkipSmall(r.Max); return nil },
		"date":      func(r request) error { return s.lib.SetDate(r.Assets, r.Date) },
		"shift":     func(r request) error { return s.lib.Shift(r.Assets, r.Minutes) },
	} {
		mux.HandleFunc("POST /api/"+name, s.ready(func(w http.ResponseWriter, r *http.Request) {
			var req request
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<20)).Decode(&req); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			if s.status.Running {
				http.Error(w, "Please wait until copying has finished.", http.StatusConflict)
				return
			}
			if err := s.lib.Update(func() error { return change(req) }); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			s.writeState(w)
		}))
	}
	return s.protect(mux)
}

// protect keeps other web sites away from the local server: the host check
// stops DNS rebinding, the header forces a CORS preflight that never succeeds.
// The key keeps out other users of this computer. It is part of the address
// that the command prints and moves to a cookie on the first request.
func (s *Server) protect(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, port, err := net.SplitHostPort(r.Host)
		if err != nil || host != "127.0.0.1" && host != "localhost" ||
			r.Method != http.MethodGet && r.Header.Get("X-Fotosort") == "" {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if r.Method == http.MethodGet && r.URL.Path == "/api/hello" {
			_, _ = io.WriteString(w, proof(s.key, r.URL.Query().Get("challenge")))
			return
		}
		cookie := cookieName(port)
		if k := r.URL.Query().Get("key"); s.validKey(k) || k != "" && s.ticket.CompareAndSwap(k, "") {
			http.SetCookie(w, &http.Cookie{Name: cookie, Value: s.key, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode}) //nolint:gosec // plain HTTP on the loopback interface
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		if c, err := r.Cookie(cookie); err != nil || !s.validKey(c.Value) {
			http.Error(w, "Please open the address that fotosort shows in the terminal.", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Security-Policy", "default-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
		w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) validKey(k string) bool {
	return subtle.ConstantTimeCompare([]byte(k), []byte(s.key)) == 1
}

type assetView struct {
	ID     string         `json:"id"`
	Name   string         `json:"name"`
	Time   string         `json:"time"` // empty if unknown
	Scan   bool           `json:"scan"`
	Clock  bool           `json:"clock"`
	Hint   string         `json:"hint"`
	Source library.Source `json:"source"`
	Video  bool           `json:"video"`
	Files  int            `json:"files"`
	Lat    float64        `json:"lat"`
	Lon    float64        `json:"lon"`
	GPS    bool           `json:"gps"`
}

type eventView struct {
	ID     int            `json:"id"`
	Name   string         `json:"name"`
	Status library.Status `json:"status"`
	First  string         `json:"first"`
	Last   string         `json:"last"`
	Folder string         `json:"folder"`
	Assets []assetView    `json:"assets"`
}

func view(a *library.Asset) assetView {
	v := assetView{ID: a.ID, Name: a.Key(), Clock: a.HasTime, Hint: a.Suggestion().Format(time.DateOnly), Scan: !a.Scanned.IsZero(), Source: a.Source,
		Video: a.Video, Files: len(a.Files), Lat: a.Lat, Lon: a.Lon, GPS: a.HasGPS}
	if a.Source != library.SourceNone {
		v.Time = a.Time.Format("2006-01-02T15:04:05")
	}
	return v
}

func (s *Server) writeState(w http.ResponseWriter) {
	l := s.lib
	events := make([]eventView, 0, len(l.Events))
	for _, e := range l.Events {
		first, last := l.Span(e)
		v := eventView{ID: e.ID, Name: e.Name, Status: e.Status, Folder: l.Folder(e),
			First: first.Format(time.DateOnly), Last: last.Format(time.DateOnly)}
		for _, a := range l.Sorted(e) {
			v.Assets = append(v.Assets, view(a))
		}
		events = append(events, v)
	}
	undated := []assetView{}
	for _, a := range l.Scan.Assets {
		if a.Source == library.SourceNone {
			undated = append(undated, view(a))
		}
	}
	writeJSON(w, map[string]any{
		"session": s.session, "source": l.Src, "destination": l.Dst, "events": events, "undated": undated,
		"duplicates": l.Scan.Duplicates, "ignored": append([]string{}, l.Scan.Ignored...),
		"problems": append([]string{}, l.Scan.Problems...),
	})
}

func (s *Server) getState(w http.ResponseWriter, _ *http.Request) {
	s.writeState(w)
}

func (s *Server) getPlan(w http.ResponseWriter, _ *http.Request) {
	if s.status.Running {
		http.Error(w, "Copying is in progress.", http.StatusConflict)
		return
	}
	changed, err := s.lib.Relocate()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	p, err := s.lib.Plan()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]any{"session": s.session, "changed": changed, "copies": p.Copies, "renames": p.Renames, "moves": p.Moves, "done": p.Done, "bytes": p.Bytes})
}

func (s *Server) getCopy(w http.ResponseWriter, _ *http.Request) {
	st := s.status
	st.Session = s.session
	writeJSON(w, st)
}

func (s *Server) startCopy(w http.ResponseWriter, _ *http.Request) {
	if s.status.Running {
		http.Error(w, "Copying is in progress.", http.StatusConflict)
		return
	}
	if _, err := s.lib.Relocate(); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if err := s.lib.RenameFolders(); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	p, err := s.lib.Plan()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.status = copyStatus{Running: true, Total: p.Copies + p.Moves, Size: p.Bytes, Errors: []string{}}
	lib := s.lib
	s.work.Go(func() {
		// Changes are refused while Running is set, so lib is not locked.
		lib.Run(s.ctx, p, func(src string, bytes int64, err error) {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.status.Done++
			s.status.Bytes += bytes
			if err != nil {
				s.status.Errors = append(s.status.Errors, fmt.Sprintf("%s: %v", src, err))
			}
		})
		s.mu.Lock()
		defer s.mu.Unlock()
		s.status.Running, s.status.Ended = false, true
	})
	st := s.status
	st.Session = s.session
	writeJSON(w, st)
}

func (s *Server) asset(w http.ResponseWriter, r *http.Request) (*library.Asset, string) {
	s.mu.Lock()
	lib := s.lib
	s.mu.Unlock()
	if lib != nil {
		if a := lib.Asset(r.PathValue("id")); a != nil {
			return a, lib.Path(a)
		}
	}
	http.NotFound(w, r)
	return nil, ""
}

func (s *Server) getThumb(w http.ResponseWriter, r *http.Request) {
	a, src := s.asset(w, r)
	if a == nil {
		return
	}
	px := 400
	if strings.HasPrefix(r.URL.RawQuery, "large") {
		px = 1800
	}
	p, err := s.thumbs.Get(r.Context(), src, a.ID, a.Video, px)
	if err != nil {
		code := http.StatusInternalServerError
		if errors.Is(err, preview.ErrNone) {
			code = http.StatusNotFound
		}
		http.Error(w, err.Error(), code)
		return
	}
	w.Header().Set("Cache-Control", "private, no-cache")
	serveMedia(w, r, p)
}

func (s *Server) getFile(w http.ResponseWriter, r *http.Request) {
	if a, src := s.asset(w, r); a != nil {
		serveMedia(w, r, src)
	}
}

// serveMedia serves nothing but media: a web page that is disguised as a photo
// must not be shown as a page.
func serveMedia(w http.ResponseWriter, r *http.Request, p string) {
	isMedia := func(t string) bool {
		return strings.HasPrefix(t, "image/") || strings.HasPrefix(t, "video/") || strings.HasPrefix(t, "audio/")
	}
	t := mime.TypeByExtension(filepath.Ext(p))
	if !isMedia(t) {
		t = "application/octet-stream"
		if f, err := os.Open(p); err == nil {
			head := make([]byte, 512)
			n, _ := io.ReadFull(f, head)
			_ = f.Close()
			if d := http.DetectContentType(head[:n]); isMedia(d) {
				t = d
			}
		}
	}
	w.Header().Set("Content-Type", t)
	http.ServeFile(w, r, p)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(v)
}
