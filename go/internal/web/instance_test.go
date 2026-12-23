package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func TestInstances(t *testing.T) {
	for _, v := range []string{"HOME", "XDG_CONFIG_HOME", "AppData"} {
		t.Setenv(v, t.TempDir())
	}
	for range 2 {
		ctx, quit := context.WithCancel(t.Context())
		s, err := New(ctx, quit, "test")
		must(t, err)
		srv := httptest.NewServer(s.Handler())
		defer srv.Close()
		retract, err := s.Announce(srv.Listener.Addr().String())
		must(t, err)
		go func() {
			<-ctx.Done()
			retract()
		}()
	}
	var strange atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") != "" || r.URL.Path != "/api/hello" {
			strange.Add(1)
		}
		_, _ = w.Write([]byte(`"ABC"`))
	}))
	defer other.Close()
	redirect := httptest.NewServer(http.RedirectHandler(other.URL+"/redirected", http.StatusTemporaryRedirect))
	defer redirect.Close()
	dir, err := configDir()
	must(t, err)
	p := filepath.Join(dir, "running-1.json")
	for _, host := range []string{
		"127.0.0.1:80@example.org", "example.org:80", "localhost:80", "127.0.0.1",
		other.Listener.Addr().String(), redirect.Listener.Addr().String(),
	} {
		must(t, os.WriteFile(p, []byte(`{"host":"`+host+`","key":"x"}`), 0o600))
		if n := len(running(t)); n != 2 {
			t.Errorf("%s: %d running", host, n)
		}
	}
	if strange.Load() > 0 {
		t.Error("another program got the key or a redirected request")
	}
	old := time.Now().Add(-48 * time.Hour)
	must(t, os.Chtimes(p, old, old))
	running(t)
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Error("an old record stays")
	}
	for _, i := range running(t) {
		must(t, i.Quit())
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "running-*")); len(left) > 0 || len(running(t)) > 0 {
		t.Errorf("left: %v", left)
	}
}

func running(t *testing.T) []*Instance {
	t.Helper()
	r, err := Running()
	must(t, err)
	return r
}
