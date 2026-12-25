package main

import (
	"encoding/json"
	"github.com/EvilFreelancer/coddy-agent/external/swarm"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMobileStockServe(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", root)
	srv, err := launchMobile(root)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.stop()
	client := &http.Client{Timeout: 10 * time.Second}
	get := func(path string, auth bool, status int) []byte {
		t.Helper()
		req, err := http.NewRequest("GET", srv.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		if auth {
			req.AddCookie(&http.Cookie{Name: "coddy_mobile", Value: srv.Token})
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(resp.Body)
		if err != nil || resp.StatusCode != status {
			t.Fatalf("%s: %d %v %.200s", path, resp.StatusCode, err, b)
		}
		return b
	}
	get("coddy/config/schema", false, 403)
	get("coddy/mobile/consent", true, 200)
	get("coddy/config/schema", true, 403)
	decide := func(value string) {
		req, err := http.NewRequest("PUT", srv.URL+"coddy/mobile/consent", strings.NewReader(`{"accepted":`+value+`,"version":4}`))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: "coddy_mobile", Value: srv.Token})
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		if res.StatusCode != 200 {
			t.Fatal(res.Status)
		}
	}
	decide("true")
	get("coddy/onboarding/status", true, 200)
	get("coddy/providers/codex/codex-auth", true, 200)
	get("coddy/providers/neuraldeep/neuraldeep-auth", true, 200)
	get("coddy/statistics", true, 200)
	get("coddy/mcp", true, 200)
	if !swarm.Available {
		t.Fatal("swarm not compiled")
	}
	var schema struct {
		Properties map[string]json.RawMessage `json:"properties"`
	}
	if err := json.Unmarshal(get("coddy/config/schema", true, 200), &schema); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"providers", "models", "agent", "tools", "memory", "scheduler", "metrics", "gateways", "compaction", "skills", "subagents"} {
		if schema.Properties[k] == nil {
			t.Errorf("stock setting missing: %s", k)
		}
	}
	decide("false")
	get("coddy/providers/codex/codex-auth", true, 403)
}

func TestMobileStockRestart(t *testing.T) {
	root := t.TempDir()
	for _, key := range []string{"HOME", "TMPDIR", "CODDY_HOME"} {
		t.Setenv(key, root)
	}
	defer func() { mobileProcess.current = nil }()
	home := filepath.Join(root, "coddy")
	if err := os.Mkdir(home, 0700); err != nil {
		t.Fatal(err)
	}
	legacy := filepath.Join(home, "mobile-settings.enc")
	if err := os.WriteFile(legacy, []byte("unreadable"), 0600); err != nil {
		t.Fatal(err)
	}
	var last string
	for range 2 {
		reply, err := mobileCall(root, `{"op":"start"}`)
		if err != nil {
			t.Fatal(err)
		}
		status, err := mobileCall(root, `{"op":"status"}`)
		if err != nil || status.Event != "idle" || status.Active || status.Revision != 0 {
			t.Fatalf("native status after start: %+v, %v", status, err)
		}
		mobileProcess.current.stop()
		if reply.Token == last {
			t.Fatal("stale runtime")
		}
		last = reply.Token
		if data, err := os.ReadFile(legacy); err != nil || string(data) != "unreadable" {
			t.Fatal("unexpected modification of a test file")
		}
	}
}
