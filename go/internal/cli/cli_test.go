package cli

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/benascode/fotosort/go/internal/web"
)

func TestCommands(t *testing.T) {
	tempHome(t)
	for _, c := range []struct {
		args string
		code int
		want string
	}{
		{"version", 0, "fotosort dev\n"},
		{"-version", 0, "fotosort dev\n"},
		{"help", 0, usage},
		{"--help", 0, usage},
		{"start -h", 0, usage},
		{"stop --help", 0, usage},
		{"stop", 0, "not running"},
		{"stop now", 2, "does not take these"},
		{"language", 0, "The language is en."},
		{"language fr", 1, "en or de"},
		{"language de", 0, "Die Sprache ist de."},
		{"help", 0, usageGerman},
		{"stop", 0, "läuft nicht"},
		{"language en", 0, "The language is en."},
		{"-wrong", 2, "fotosort help"},
		{"a b c", 2, "too many folders"},
		{filepath.Join(t.TempDir(), "missing"), 1, "missing"},
	} {
		var out bytes.Buffer
		if code := Run(strings.Fields(c.args), &out, &out); code != c.code || !strings.Contains(out.String(), c.want) {
			t.Errorf("%s: exit code %d, %s", c.args, code, out.String())
		}
	}
}

func tempHome(t *testing.T) {
	for _, v := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_CACHE_HOME", "AppData", "LocalAppData"} {
		t.Setenv(v, t.TempDir())
	}
}

func TestGermanTexts(t *testing.T) {
	src, err := os.ReadFile("cli.go")
	if err != nil {
		t.Fatal(err)
	}
	texts := regexp.MustCompile(`\bsay\(out, ("(?:[^"\\]|\\.)+")`).FindAllSubmatch(src, -1)
	if len(texts) != len(german)-1 {
		t.Errorf("%d texts, %d translated", len(texts), len(german)-1)
	}
	for _, m := range texts {
		text, err := strconv.Unquote(string(m[1]))
		if err != nil || strings.Count(german[text], "%") != strings.Count(text, "%") || german[text] == "" {
			t.Errorf("not translated: %q, %v", text, err)
		}
	}
}

// TestMain lets the test program play fotosort for TestBackground.
func TestMain(m *testing.M) {
	if os.Getenv(backgroundVar) != "" {
		os.Exit(Run(os.Args[1:], os.Stdout, os.Stderr))
	}
	os.Exit(m.Run())
}

func TestBackground(t *testing.T) {
	tempHome(t)
	var out bytes.Buffer
	if code := Run([]string{"-background", "-no-browser", "missing"}, &out, &out); code != 1 || !strings.Contains(out.String(), "missing") {
		t.Errorf("missing folder: exit code %d, %s", code, out.String())
	}
	out.Reset()
	photos := filepath.Join(t.TempDir(), "photos")
	if err := os.Mkdir(photos, 0o700); err != nil {
		t.Fatal(err)
	}
	if code := Run([]string{"-background", "-no-browser", photos}, &out, &out); code != 0 || !strings.Contains(out.String(), "http://127.0.0.1:") {
		t.Errorf("exit code %d, %s", code, out.String())
	}
	out.Reset()
	if code := Run([]string{"stop"}, &out, &out); code != 0 || !strings.Contains(out.String(), "has ended") {
		t.Errorf("stop: exit code %d, %s", code, out.String())
	}
}

func TestStop(t *testing.T) {
	tempHome(t)
	ended := make(chan int, 1)
	go func() { ended <- Run([]string{"-no-browser"}, io.Discard, io.Discard) }()
	var i *web.Instance
	for range 100 {
		if r, err := web.Running(); err == nil && len(r) > 0 {
			i = r[0]
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if i == nil {
		t.Fatal("fotosort is not found")
	}
	url, err := i.Ticket()
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, err := client.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	_ = r.Body.Close()
	if r.StatusCode != http.StatusSeeOther {
		t.Errorf("ticket: %s", r.Status)
	}
	var out bytes.Buffer
	if code := Run([]string{"stop"}, &out, &out); code != 0 {
		t.Errorf("stop: %s", out.String())
	}
	select {
	case code := <-ended:
		if code != 0 {
			t.Errorf("exit code %d", code)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("fotosort did not end")
	}
	if r, err := web.Running(); err != nil || len(r) > 0 {
		t.Error("fotosort is still announced")
	}
}
