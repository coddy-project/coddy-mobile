//go:build http

package httpserver

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/EvilFreelancer/coddy-agent/internal/mobilevault"
)

func TestMobileRemotePersistentAndSessionSeparation(t *testing.T) {
	home := t.TempDir()
	t.Setenv("CODDY_HOME", home)
	key := bytes.Repeat([]byte{7}, 32)
	mobilevault.Reset()
	if err := mobilevault.Init(key); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(mobilevault.Reset)
	s := &Server{}
	remembered, err := s.MobileRemote("connect", "https://remembered.example", "saved", "saved-secret", "", true)
	if err != nil {
		t.Fatal(err)
	}
	sessionRoute, err := s.MobileRemote("connect", "https://session.example", "session", "session-secret", "", false)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(home, "mobile-remotes.enc"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(data, []byte("saved-secret")) || bytes.Contains(data, []byte("session-secret")) {
		t.Fatal("plaintext token on disk")
	}
	mobilevault.Reset()
	if err := mobilevault.Init(key); err != nil {
		t.Fatal(err)
	}
	restarted := &Server{}
	list, err := restarted.MobileRemote("list", "", "", "", "", false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(list, remembered) || strings.Contains(list, sessionRoute) || strings.Contains(list, "saved-secret") {
		t.Fatalf("incorrect restored list %s", list)
	}
	if _, err := restarted.MobileRemote("connect", "https://remembered.example", "", "", remembered, false); err != nil {
		t.Fatal(err)
	}
	if got, err := restarted.MobileRemote("attention", "https://remembered.example", "", "", remembered, false); err != nil || got != "saved-secret" {
		t.Fatalf("restored token %q %v", got, err)
	}
	restarted.configForgetRemote = func(string) error { return nil }
	if _, err := restarted.MobileRemote("forget", "https://remembered.example", "", "", "", false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(home, "mobile-remotes.enc")); !os.IsNotExist(err) {
		t.Fatalf("registry not removed: %v", err)
	}
	if _, err := restarted.MobileRemote("attention", "https://remembered.example", "", "", remembered, false); err == nil {
		t.Fatal("forgotten route still active")
	}
}
