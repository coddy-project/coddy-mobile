//go:build http

package httpserver

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/EvilFreelancer/coddy-agent/credentials"
	"github.com/EvilFreelancer/coddy-agent/internal/config"
	"github.com/EvilFreelancer/coddy-agent/internal/configapi"
	"github.com/EvilFreelancer/coddy-agent/internal/mobilevault"
	"github.com/EvilFreelancer/coddy-agent/internal/session"
)

type forgetStore struct {
	mu      sync.Mutex
	fail    bool
	deleted map[string]bool
}

func TestMobileForgetFailedSaveRetainsConfigAndCredential(t *testing.T) {
	home := t.TempDir()
	t.Setenv("CODDY_HOME", home)
	mobilevault.Reset()
	if err := mobilevault.Init([]byte(strings.Repeat("q", 32))); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(mobilevault.Reset)
	store := &forgetStore{deleted: map[string]bool{}}
	paths := config.Paths{Home: home, CWD: home, ConfigPath: filepath.Join(home, "config.yaml"), Credentials: credentials.New("test", store)}
	ref := strings.Repeat("a", 32)
	data := "httpserver:\n  remotes:\n    - name: old\n      url: https://old.example\n      token_ref: " + ref + "\n"
	if err := os.WriteFile(paths.ConfigPath, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.LoadWithPaths(paths)
	if err != nil {
		t.Fatal(err)
	}
	installed := false
	backend := &configapi.Backend{Live: func() *config.Config { return cfg }, Install: func(*config.Config) error { installed = true; return errors.New("install failed") }}
	t.Setenv("CODDY_HOME", filepath.Join(home, "missing"))
	if err := backend.DeleteRemotesByOrigin("https://old.example"); err == nil {
		t.Fatal("failed journal write reported success")
	}
	if installed || store.deleted[ref] {
		t.Fatal("config or credential changed after failed journal write")
	}
	t.Setenv("CODDY_HOME", home)
	if err := backend.DeleteRemotesByOrigin("https://old.example"); err == nil {
		t.Fatal("failed save reported success")
	}
	got, err := os.ReadFile(paths.ConfigPath)
	if err != nil || string(got) != data {
		t.Fatalf("original config not restored: %q, %v", got, err)
	}
	if store.deleted[ref] {
		t.Fatal("credential deleted despite failed save")
	}
	if len(cfg.HTTPServer.Remotes) != 1 {
		t.Fatal("live configuration changed")
	}
}

func (s *forgetStore) Put(credentials.Key, string) error { return errors.New("unexpected put") }
func (s *forgetStore) Get(k credentials.Key) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.deleted[k.Ref] {
		return "", credentials.ErrUnavailable
	}
	return "upstream-test-token", nil
}
func (s *forgetStore) Delete(k credentials.Key) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fail {
		return errors.New("delete failed")
	}
	s.deleted[k.Ref] = true
	return nil
}

func TestMobileForgetRetriesCredentialDeletionAfterRestart(t *testing.T) {
	home := t.TempDir()
	t.Setenv("CODDY_HOME", home)
	mobilevault.Reset()
	key := []byte(strings.Repeat("k", 32))
	if err := mobilevault.Init(key); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(mobilevault.Reset)
	store := &forgetStore{fail: true, deleted: map[string]bool{}}
	paths := config.Paths{Home: home, CWD: home, ConfigPath: filepath.Join(home, "config.yaml"), Credentials: credentials.New("test", store)}
	oldRef, otherRef := strings.Repeat("a", 32), strings.Repeat("b", 32)
	data := "httpserver:\n  auth_token: local-token\n  remotes:\n    - name: old\n      url: https://old.example\n      token_ref: " + oldRef + "\n    - name: other\n      url: https://other.example\n      token_ref: " + otherRef + "\n"
	if err := os.WriteFile(paths.ConfigPath, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.LoadWithPaths(paths)
	if err != nil {
		t.Fatal(err)
	}
	newServer := func(c *config.Config) *Server {
		log := slog.New(slog.DiscardHandler)
		mgr := session.NewManager(c, noopSender{}, nil, log, home, nil)
		return New(c, mgr, log, home)
	}
	srv := newServer(cfg)
	route := cfg.HTTPServer.Remotes[0].TokenRoute()
	if _, err := srv.MobileRemote("connect", "https://old.example", "", "", route, false); err != nil {
		t.Fatal(err)
	}
	if _, err := srv.MobileRemote("forget", "https://old.example", "", "", "", false); err == nil {
		t.Fatal("failed delete was not reported")
	}
	if _, err := srv.MobileRemote("attention", "https://old.example", "", "", route, false); err == nil {
		t.Fatal("failed forget left authorization active")
	}
	if len(srv.activeCfg().HTTPServer.Remotes) != 1 {
		t.Fatal("config deletion not committed")
	}
	mobilevault.Reset()
	if err := mobilevault.Init(key); err != nil {
		t.Fatal(err)
	}
	cfg, err = config.LoadWithPaths(paths)
	if err != nil {
		t.Fatal(err)
	}
	srv = newServer(cfg)
	store.mu.Lock()
	store.fail = false
	store.mu.Unlock()
	// The row is no longer in Settings, so the user cannot click Forget again.
	if _, err := srv.MobileRemote("list", "", "", "", "", false); err != nil {
		t.Fatalf("automatic retry after restart: %v", err)
	}
	store.mu.Lock()
	deletedOld, deletedOther := store.deleted[oldRef], store.deleted[otherRef]
	store.mu.Unlock()
	if !deletedOld || deletedOther {
		t.Fatalf("wrong credentials deleted: old=%v other=%v", deletedOld, deletedOther)
	}
}
