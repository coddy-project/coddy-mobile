//go:build http

package httpserver

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/EvilFreelancer/coddy-agent/credentials"
	"github.com/EvilFreelancer/coddy-agent/internal/config"
	"github.com/EvilFreelancer/coddy-agent/internal/mobilevault"
	"github.com/EvilFreelancer/coddy-agent/internal/session"
)

func TestMobileConfiguredForwardRequiresApproval(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer upstream-test-token" {
			t.Errorf("unexpected authorization %q", r.Header.Get("Authorization"))
		}
		_, _ = io.WriteString(w, "ok")
	}))
	defer upstream.Close()
	home := t.TempDir()
	t.Setenv("CODDY_HOME", home)
	mobilevault.Reset()
	if err := mobilevault.Init([]byte(strings.Repeat("k", 32))); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(mobilevault.Reset)
	paths := config.Paths{Home: home, CWD: home, ConfigPath: filepath.Join(home, "config.yaml"), Credentials: credentials.New("test", &forgetStore{deleted: map[string]bool{}})}
	data := "httpserver:\n  auth_token: local-test-token\n  remotes:\n    - name: test\n      url: " + upstream.URL + "/\n      token_ref: " + strings.Repeat("a", 32) + "\n"
	if err := os.WriteFile(paths.ConfigPath, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.LoadWithPaths(paths)
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.DiscardHandler)
	mgr := session.NewManager(cfg, noopSender{}, nil, log, home, nil)
	srv := New(cfg, mgr, log, home)
	local := httptest.NewServer(srv.Handler())
	defer local.Close()
	route := cfg.HTTPServer.Remotes[0].TokenRoute()
	request := func(route string) int {
		t.Helper()
		req, err := http.NewRequest(http.MethodGet, local.URL+route+"/v1/models", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Origin", local.URL)
		req.Header.Set("Authorization", "Bearer local-test-token")
		req.Header.Set("X-Coddy-Remote", "1")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		return resp.StatusCode
	}
	if got := request(route); got != http.StatusNotFound {
		t.Fatalf("unapproved status %d", got)
	}
	if _, err := srv.MobileRemote("connect", "https://wrong.example", "", "", route, false); err == nil {
		t.Fatal("wrong origin accepted")
	}
	if got, err := srv.MobileRemote("connect", upstream.URL, "", "", route, false); err != nil || got != route {
		t.Fatalf("connect %q %v", got, err)
	}
	if srv.mobileRemotes.active.Token != "" {
		t.Fatal("configured token retained in active state")
	}
	if got := request(route); got != http.StatusOK {
		t.Fatalf("approved status %d", got)
	}
	if got := request("/coddy/remotes/" + strings.Repeat("b", 64)); got != http.StatusNotFound {
		t.Fatalf("wrong route status %d", got)
	}
	if _, err := srv.MobileRemote("disconnect", "", "", "", "", false); err != nil {
		t.Fatal(err)
	}
	if got := request(route); got != http.StatusNotFound {
		t.Fatalf("disconnected status %d", got)
	}
	if _, err := srv.MobileRemote("connect", upstream.URL, "", "", route, false); err != nil {
		t.Fatal(err)
	}
	if _, err := srv.MobileRemote("forget", upstream.URL, "", "", "", false); err != nil {
		t.Fatal(err)
	}
	if len(srv.activeCfg().HTTPServer.Remotes) != 0 {
		t.Fatal("forgotten remote remains in active config")
	}
	if got := request(route); got != http.StatusNotFound {
		t.Fatalf("forgotten status %d", got)
	}
	configBytes, err := os.ReadFile(paths.ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(configBytes), upstream.URL) || !strings.Contains(string(configBytes), "local-test-token") {
		t.Fatalf("forget changed unexpected config: %s", configBytes)
	}
	manualRoute, err := srv.MobileRemote("connect", upstream.URL, "manual", "upstream-test-token", "", false)
	if err != nil {
		t.Fatal(err)
	}
	if got := request(manualRoute); got != http.StatusOK {
		t.Fatalf("manual status %d", got)
	}
	if got := request(route); got != http.StatusNotFound {
		t.Fatalf("old configured status %d", got)
	}
}
