//go:build http

package httpserver

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/EvilFreelancer/coddy-agent/internal/mobilevault"
)

func TestMobileRemoteRotation(t *testing.T) {
	t.Setenv("CODDY_HOME", t.TempDir())
	mobilevault.Reset()
	if err := mobilevault.Init(bytes.Repeat([]byte{9}, 32)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(mobilevault.Reset)
	s := &Server{}
	for _, origin := range []string{"http://example.com", "https://user:pass@example.com", "https://example.com/path", "https://example.com?token=x", "https://example.com#fragment", "https://example.com\\evil"} {
		if _, err := s.MobileRemote("connect", origin, "", "x", "", false); err == nil {
			t.Errorf("unsafe origin accepted: %s", origin)
		}
	}
	const origin = "https://rotation.example"
	old, err := s.MobileRemote("connect", origin, "old", "old-secret", "", true)
	if err != nil {
		t.Fatal(err)
	}
	mobilevault.Reset()
	if err := mobilevault.Init(nil); err != nil {
		t.Fatal(err)
	}
	if _, err := (&Server{}).MobileRemote("connect", origin, "", "session-secret", "", false); err == nil {
		t.Fatal("rotated without access to encrypted registry")
	}
	if _, err := (&Server{}).MobileRemote("forget", origin, "", "", "", false); err == nil {
		t.Fatal("forgot without access to encrypted registry")
	}
	mobilevault.Reset()
	if err := mobilevault.Init(bytes.Repeat([]byte{9}, 32)); err != nil {
		t.Fatal(err)
	}
	save := mobileRemoteSave
	mobileRemoteSave = func([]mobileRemoteRecord) error { return errors.New("write failed") }
	if _, err := s.MobileRemote("connect", origin, "new", "new-secret", "", true); err == nil {
		t.Error("failed write accepted")
	}
	mobileRemoteSave = save
	if got, err := s.MobileRemote("attention", origin, "", "", old, false); err != nil || got != "old-secret" {
		t.Fatalf("failed write changed active token %q %v", got, err)
	}
	newRoute, err := s.MobileRemote("connect", origin, "new", "new-secret", "", true)
	if err != nil {
		t.Fatal(err)
	}
	list, err := s.MobileRemote("list", "", "", "", "", false)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(list, old) || !strings.Contains(list, newRoute) {
		t.Fatalf("old route survived rotation %s", list)
	}
	if _, err := s.MobileRemote("connect", origin, "", "", old, false); err == nil {
		t.Fatal("old token resurrected")
	}
	sessionRoute, err := s.MobileRemote("connect", origin, "session", "session-secret", "", false)
	if err != nil {
		t.Fatal(err)
	}
	list, err = s.MobileRemote("list", "", "", "", "", false)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(list, newRoute) || !strings.Contains(list, sessionRoute) {
		t.Fatalf("persisted entry survived session rotation %s", list)
	}
	mobilevault.Reset()
	if err := mobilevault.Init(bytes.Repeat([]byte{9}, 32)); err != nil {
		t.Fatal(err)
	}
	restarted := &Server{}
	list, err = restarted.MobileRemote("list", "", "", "", "", false)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(list, newRoute) || strings.Contains(list, sessionRoute) {
		t.Fatalf("rotated credentials resurrected %s", list)
	}
}
