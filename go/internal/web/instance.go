package web

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Instance is a running fotosort of the same user. It is recorded in a file
// that only this user can read.
type Instance struct {
	Host string `json:"host"`
	Key  string `json:"key"`
	path string
}

const recordPrefix, recordSuffix = "running-", ".json"

func configDir() (string, error) {
	dir, err := os.UserConfigDir()
	return filepath.Join(dir, "fotosort"), err
}

func readInstance(p string) (*Instance, bool) {
	i := Instance{path: p}
	b, err := os.ReadFile(p)
	if err != nil || json.Unmarshal(b, &i) != nil || i.Key == "" {
		return nil, false
	}
	a, err := netip.ParseAddrPort(i.Host) // the key must not leave this computer
	return &i, err == nil && a.Addr() == netip.AddrFrom4([4]byte{127, 0, 0, 1}) && a.String() == i.Host
}

// Announce lets other calls of fotosort find this one until retract is called.
func (s *Server) Announce(host string) (retract func(), err error) {
	dir, err := configDir()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	b, err := json.Marshal(Instance{Host: host, Key: s.key})
	if err != nil {
		return nil, err
	}
	p := filepath.Join(dir, recordPrefix+rand.Text()+recordSuffix)
	if err := os.WriteFile(p, b, 0o600); err != nil {
		return nil, err
	}
	return func() { _ = os.Remove(p) }, nil
}

// Running returns every fotosort that is running.
func Running() ([]*Instance, error) {
	dir, err := configDir()
	if err != nil {
		return nil, err
	}
	files, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	var running []*Instance
	for _, f := range files {
		if !strings.HasPrefix(f.Name(), recordPrefix) || !strings.HasSuffix(f.Name(), recordSuffix) {
			continue
		}
		p := filepath.Join(dir, f.Name())
		if i, ok := readInstance(p); ok && i.verify() == nil {
			running = append(running, i)
		} else if info, err := f.Info(); err == nil && time.Since(info.ModTime()) > 24*time.Hour {
			_ = os.Remove(p) // left behind by a crash
		}
	}
	return running, nil
}

// proof shows that somebody knows the key without telling it.
func proof(key, challenge string) string {
	h := hmac.New(sha256.New, []byte(key))
	h.Write([]byte(challenge))
	return hex.EncodeToString(h.Sum(nil))
}

// verify makes sure that fotosort answers and not another program that got the
// port after a crash.
func (i *Instance) verify() error {
	challenge := rand.Text()
	b, err := i.send(http.MethodGet, "hello?challenge="+challenge, "")
	if err != nil {
		return err
	}
	if !hmac.Equal(b, []byte(proof(i.Key, challenge))) {
		return errors.New("another program answers")
	}
	return nil
}

// Ticket returns an address of the page that works once.
func (i *Instance) Ticket() (string, error) {
	b, err := i.post("ticket")
	if err != nil {
		return "", err
	}
	var ticket string
	if err := json.Unmarshal(b, &ticket); err != nil || ticket == "" || strings.Trim(ticket, "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567") != "" {
		return "", errors.New("unexpected answer")
	}
	return address(i.Host, ticket), nil
}

// Quit ends the program and waits until it has released its folders.
func (i *Instance) Quit() error {
	if _, err := i.post("quit"); err != nil {
		return err
	}
	for range 300 {
		if _, err := os.Stat(i.path); errors.Is(err, os.ErrNotExist) {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return errors.New("fotosort is still finishing its work")
}

func (i *Instance) post(name string) ([]byte, error) {
	if err := i.verify(); err != nil {
		return nil, err
	}
	_, port, err := net.SplitHostPort(i.Host)
	if err != nil {
		return nil, err
	}
	return i.send(http.MethodPost, name, cookieName(port)+"="+i.Key)
}

func (i *Instance) send(method, name, cookie string) ([]byte, error) {
	r, err := http.NewRequest(method, "http://"+i.Host+"/api/"+name, nil)
	if err != nil {
		return nil, err
	}
	r.Header.Set("X-Fotosort", "1")
	if cookie != "" {
		r.Header.Set("Cookie", cookie)
	}
	client := &http.Client{
		Timeout:       3 * time.Second,
		Transport:     &http.Transport{DisableKeepAlives: true}, // no proxy
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	w, err := client.Do(r)
	if err != nil {
		return nil, err
	}
	defer w.Body.Close()
	if w.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fotosort answers %s", w.Status)
	}
	return io.ReadAll(io.LimitReader(w.Body, 1<<10))
}
