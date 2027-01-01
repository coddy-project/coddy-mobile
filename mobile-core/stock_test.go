package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/EvilFreelancer/coddy-agent/external/swarm"
	serveupdates "github.com/EvilFreelancer/coddy-agent/internal/serve/updates"
)

func TestMobileStockServe(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", root)
	srv, err := launchMobile(root)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.stop()
	// The embedded host must not register the standalone updater, even in dev builds.
	if serveupdates.Updates() != nil {
		t.Error("embedded server started the binary updater before consent")
	}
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
	get("coddy/update", true, http.StatusNotFound)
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

func TestMobileStockWithdrawalCancelsProviderAndSurvivesRestart(t *testing.T) {
	root := t.TempDir()
	for _, key := range []string{"HOME", "TMPDIR", "CODDY_HOME"} {
		t.Setenv(key, root)
	}
	started, cancelled, release := make(chan struct{}, 1), make(chan struct{}, 1), make(chan struct{})
	var catalogs atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer fake-fixture" {
			t.Error("fake provider did not receive the fixture credential")
		}
		switch r.URL.Path {
		case "/v1/models":
			catalogs.Add(1)
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"object":"list","data":[{"id":"local","object":"model"}]}`)
		case "/v1/chat/completions":
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "data: {\"id\":\"fake\",\"object\":\"chat.completion.chunk\",\"choices\":[{\"index\":0,\"delta\":{\"content\":\"Some output\"}}]}\n\n")
			w.(http.Flusher).Flush()
			started <- struct{}{}
			select {
			case <-r.Context().Done():
				cancelled <- struct{}{}
			case <-release:
			}
		default:
			t.Errorf("unexpected provider route %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer provider.Close()
	defer close(release)
	home := filepath.Join(root, "coddy")
	if err := os.Mkdir(home, 0700); err != nil {
		t.Fatal(err)
	}
	config := fmt.Sprintf(`providers:
  - name: fake
    type: openai
    api_base: %q
    api_key: fake-fixture
models:
  - model: fake/local
    stream: true
    max_tokens: 128
agent:
  model: fake/local
  prompt_suggestions: false
  llm_retry_max: 0
`, provider.URL+"/v1")
	if err := os.WriteFile(filepath.Join(home, "config.yaml"), []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	launch := func() *mobileRuntime {
		t.Helper()
		srv, err := launchMobile(root)
		if err != nil {
			t.Fatal(err)
		}
		return srv
	}
	srv := launch()
	defer func() { srv.stop() }()
	const wait = 20 * time.Second
	client := &http.Client{Timeout: 2 * wait}
	newRequest := func(method, path, body string) *http.Request {
		t.Helper()
		req, err := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.AddCookie(&http.Cookie{Name: "coddy_mobile", Value: srv.Token})
		req.Header.Set("Content-Type", "application/json")
		return req
	}
	call := func(method, path, body string, status int, contains string) {
		t.Helper()
		res, err := client.Do(newRequest(method, path, body))
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		data, err := io.ReadAll(res.Body)
		if err != nil || res.StatusCode != status || !strings.Contains(string(data), contains) {
			t.Fatalf("%s %s: got %d %q %v, want %d containing %q", method, path, res.StatusCode, data, err, status, contains)
		}
	}
	const consent = "coddy/mobile/consent"
	const refuse = `{"accepted":false,"version":4}`
	const catalog = "coddy/providers/fake/models"
	call("GET", catalog, "", 403, "")
	if got := catalogs.Load(); got != 0 {
		t.Fatalf("provider received %d model requests before consent", got)
	}
	call("PUT", consent, `{"accepted":true,"version":4}`, 200, `"state":"accepted"`)
	call("GET", catalog, "", 200, `"local"`)
	turn := make(chan error, 1)
	req := newRequest("POST", "v1/responses", `{"model":"agent","input":"test","stream":true}`)
	go func() {
		res, err := client.Do(req)
		if err == nil {
			defer res.Body.Close()
			if res.StatusCode != 200 {
				body, _ := io.ReadAll(res.Body)
				err = fmt.Errorf("turn returned %d: %s", res.StatusCode, body)
			} else {
				_, err = io.Copy(io.Discard, res.Body)
			}
		}
		turn <- err
	}()
	select {
	case <-started:
	case err := <-turn:
		t.Fatalf("turn finished without reaching the provider: %v", err)
	case <-time.After(wait):
		t.Fatal("turn never reached the fake provider")
	}
	marker := filepath.Join(home, "provider-consent-decision")
	// A stale legacy receipt should not win after a failed canonical update.
	if err := os.WriteFile(filepath.Join(home, "provider-consent"), []byte(consentRecord), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(marker); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(marker, 0700); err != nil {
		t.Fatal(err)
	}
	beforeWithdrawal := catalogs.Load()
	call("PUT", consent, refuse, 500, `"state":"withdrawal-pending"`)
	select {
	case <-cancelled:
	case <-time.After(wait):
		t.Fatal("withdrawal did not cancel the admitted provider stream")
	}
	select {
	case err := <-turn:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(wait):
		t.Fatal("stock turn did not close the client stream")
	}
	call("GET", catalog, "", 403, "")
	srv.stop()
	srv = launch()
	call("GET", consent, "", 200, `"state":"withdrawal-pending"`)
	call("GET", catalog, "", 403, "")
	if err := os.Remove(marker); err != nil {
		t.Fatal(err)
	}
	call("PUT", consent, refuse, 200, `"state":"refused"`)
	srv.stop()
	srv = launch()
	call("GET", consent, "", 200, `"state":"refused"`)
	call("GET", catalog, "", 403, "")
	if got := catalogs.Load(); got != beforeWithdrawal {
		t.Fatalf("provider received %d model requests after withdrawal", got-beforeWithdrawal)
	}
}
