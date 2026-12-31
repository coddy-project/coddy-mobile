//go:build http

package httpserver

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"github.com/EvilFreelancer/coddy-agent/internal/mobilevault"
)

func TestMobileManualRemoteLifecycle(t *testing.T) {
	t.Setenv("CODDY_HOME", t.TempDir())
	mobilevault.Reset()
	if err := mobilevault.Init(nil); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(mobilevault.Reset)
	s := &Server{}
	const origin = "https://remote.example"
	const token = "remote-secret"
	route, err := s.MobileRemote("connect", origin, "Remote", token, "", false)
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^/coddy/remotes/[0-9a-f]{64}$`).MatchString(route) {
		t.Fatalf("bad route %q", route)
	}
	got, err := s.MobileRemote("attention", origin, "", "", route, false)
	if err != nil || got != token {
		t.Fatalf("attention = %q, %v", got, err)
	}
	if _, err := s.MobileRemote("attention", "https://other.example", "", "", route, false); err == nil {
		t.Fatal("attention accepted unapproved origin")
	}
	listed, err := s.MobileRemote("list", origin, "", "", "", false)
	if err != nil || strings.Contains(listed, token) {
		t.Fatalf("unsafe list %q, %v", listed, err)
	}
	var records []struct {
		Name            string `json:"name"`
		URL             string `json:"url"`
		TokenRoute      string `json:"token_route"`
		TokenConfigured bool   `json:"token_configured"`
	}
	if err := json.Unmarshal([]byte(listed), &records); err != nil || len(records) != 1 || records[0].URL != origin || records[0].TokenRoute != route || !records[0].TokenConfigured {
		t.Fatalf("bad list %q, %v", listed, err)
	}
	if _, err := s.MobileRemote("disconnect", origin, "", "", route, false); err != nil {
		t.Fatal(err)
	}
	if _, err := s.MobileRemote("attention", origin, "", "", route, false); err == nil {
		t.Fatal("disconnected route still authorized")
	}
}
