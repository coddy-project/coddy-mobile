package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/EvilFreelancer/coddy-agent/internal/tooling"
	"github.com/EvilFreelancer/coddy-agent/internal/tools/shell"
)

const fixtureKey = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
const marker = "android-synthetic-only-12938476"

func stockRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, env := range []string{"HOME", "TMPDIR", "CODDY_HOME"} {
		t.Setenv(env, root)
	}
	t.Cleanup(func() {
		if mobileProcess.current != nil {
			mobileProcess.current.stop()
			mobileProcess.current = nil
		}
	})
	return root
}

func startVault(t *testing.T, root, key string) {
	t.Helper()
	mode := "device"
	if key == "" {
		mode = "session"
	}
	if _, err := mobileCall(root, `{"op":"start","storage":"`+mode+`","key":"`+key+`"}`); err != nil {
		t.Fatal(err)
	}
}

func stockAPI(t *testing.T, method, path, body string) []byte {
	t.Helper()
	srv := mobileProcess.current
	req, err := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.AddCookie(&http.Cookie{Name: "coddy_mobile", Value: srv.Token})
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("%s %s: %d (%v)", method, path, resp.StatusCode, err)
	}
	if bytes.Contains(data, []byte(marker)) {
		t.Errorf("%s leaked credential", path)
	}
	return data
}

func noStockMarker(t *testing.T, root string) {
	t.Helper()
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		data, err := os.ReadFile(path)
		if bytes.Contains(data, []byte(marker)) {
			t.Errorf("plaintext in %s", filepath.Base(path))
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	env, err := exec.Command("env").Output()
	if err != nil || bytes.Contains(env, []byte(marker)) {
		t.Fatal("unsafe child environment", err)
	}
	// Check inside the child, without capturing or logging the environment.
	args, err := json.Marshal(map[string]string{"command": "if env | grep -qF '" + marker + "'; then exit 1; else printf environment-clean; fi"})
	if err != nil {
		t.Fatal(err)
	}
	result, err := shell.RunCommandTool().Execute(t.Context(), string(args), &tooling.Env{CWD: root})
	if err != nil || !strings.Contains(result, "environment-clean") {
		t.Fatal("agent shell environment check failed")
	}
}

func TestMobileStockCapabilities(t *testing.T) {
	startVault(t, stockRoot(t), "")
	stockAPI(t, "PUT", "coddy/mobile/consent", `{"accepted":true,"version":4}`)
	srv := mobileProcess.current
	for _, crossSite := range []bool{false, true} {
		req, err := http.NewRequest(http.MethodGet, srv.URL+"coddy/info", nil)
		if err != nil {
			t.Fatal(err)
		}
		if crossSite {
			req.AddCookie(&http.Cookie{Name: "coddy_mobile", Value: srv.Token})
			req.Header.Set("Sec-Fetch-Site", "cross-site")
		}
		res, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusForbidden {
			t.Fatalf("untrusted info request (cross-site=%t): %s", crossSite, res.Status)
		}
	}
	var info struct {
		Capabilities map[string]string
	}
	if err := json.Unmarshal(stockAPI(t, "GET", "coddy/info", ""), &info); err != nil {
		t.Fatal(err)
	}
	c := info.Capabilities
	if c == nil {
		if _, err := os.Stat("../../external/httpserver/node_capabilities.go"); !os.IsNotExist(err) {
			t.Fatalf("capability-enabled build omitted its snapshot (source check: %v)", err)
		}
		t.Skip("legacy agent revision predates capability discovery")
	}
	if c["hostCredentials"] != "available" || c["remoteForward"] != "available" {
		t.Fatalf("authenticated WebView: %v", c)
	}
	if mobileStrictProviderTransport && (c["acp"] != "policy" || c["cursor"] != "policy" || c["pi"] != "policy") {
		t.Fatalf("stock Android provider policy: %v", c)
	}
}

func TestMobileStockAndroidCredentials(t *testing.T) {
	for _, key := range []string{fixtureKey, ""} {
		root := stockRoot(t)
		startVault(t, root, key)
		stockAPI(t, "PUT", "coddy/mobile/consent", `{"accepted":true,"version":4}`)
		for _, suffix := range []string{"-first", "-replaced"} {
			stockAPI(t, "PUT", "coddy/config", `{"providers":[{"name":"work","type":"openai","api_key":"`+marker+suffix+`"}],"httpserver":{"remotes":[{"name":"lab","url":"https://lab.invalid","token":"`+marker+suffix+`"}]}}`)
			data := stockAPI(t, "GET", "coddy/config", "")
			if !bytes.Contains(data, []byte(`"host_credentials":true`)) || !bytes.Contains(data, []byte(`"api_key_configured":true`)) {
				t.Error("stock host did not report protected credentials")
			}
			noStockMarker(t, root)
		}
		mobileProcess.current.stop()
		startVault(t, root, key)
		var cfg struct {
			Providers []struct {
				Configured bool `json:"api_key_configured"`
			} `json:"providers"`
		}
		if json.Unmarshal(stockAPI(t, "GET", "coddy/config", ""), &cfg) != nil || len(cfg.Providers) != 1 || cfg.Providers[0].Configured != (key != "") {
			t.Error("wrong credential lifetime after restart")
		}
		stockAPI(t, "PUT", "coddy/config", `{"providers":[{"name":"work","type":"openai","clear_api_key":true}]}`)
		noStockMarker(t, root)
		mobileProcess.current.stop()
		mobileProcess.current = nil
	}
}

func TestMobileStockAndroidRefusesMissingOrWrongKey(t *testing.T) {
	root := stockRoot(t)
	startVault(t, root, fixtureKey)
	mobileProcess.current.stop()
	for _, key := range []string{"", "abcd", strings.Repeat("d", 64)} {
		if _, err := mobileCall(root, `{"op":"start","storage":"device","key":"`+key+`"}`); err == nil {
			t.Fatal("opened protected storage without its key")
		}
	}
	startVault(t, root, fixtureKey)
}

func TestMobileStockAndroidUpgrade(t *testing.T) {
	root := stockRoot(t)
	legacy := []byte("# old " + marker + "\nproviders:\n  - name: work\n    type: openai\n    api_key: " + marker + "\nhttpserver:\n  remotes:\n    - name: box\n      url: https://box.invalid\n      token: " + marker + "\n")
	files := map[string][]byte{"coddy/config.yaml": legacy, "coddy/config.yaml.prev": legacy, "coddy/config.yaml.bak": legacy, "coddy/config.yaml.bak-123": legacy, "project/a": []byte("project"), "coddy/sessions/a/message": []byte("chat")}
	for _, name := range []string{".devin-auth.json-123456", "codex-auth.json.f013ab91~", ".kimi-f013ab91", "kimi-global-refresh.intent", "opencode-auth.json", ".neuraldeep-auth.json-283"} {
		files["coddy/providers/demo/"+name] = []byte(marker)
	}
	for path, body := range files {
		path = filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, body, 0600); err != nil {
			t.Fatal(err)
		}
	}
	startVault(t, root, fixtureKey)
	noStockMarker(t, root)
	for _, path := range []string{"project/a", "coddy/sessions/a/message"} {
		if data, err := os.ReadFile(filepath.Join(root, path)); err != nil || !bytes.Equal(data, files[path]) {
			t.Fatal("lost user data", path, err)
		}
	}
	data, err := os.ReadFile(filepath.Join(root, "coddy", "config.yaml"))
	if err != nil || !bytes.Contains(data, []byte("name: work")) {
		t.Fatal("provider settings not preserved", err)
	}
}

func TestMobileStockActivityLifetime(t *testing.T) {
	root := stockRoot(t)
	start := `{"op":"start","storage":"session","owner":"first"}`
	if _, err := mobileCall(root, start); err != nil {
		t.Fatal(err)
	}
	if _, err := mobileCall(root, `{"op":"start","storage":"device","key":"`+fixtureKey+`"}`); err == nil {
		t.Error("changed mode on a live server")
	}
	connect := `{"op":"remote","action":"connect","origin":"https://lab.invalid","owner":"first","token":"` + marker + `"}`
	r, err := mobileCall(root, connect)
	if err != nil || r.Result == "" {
		t.Fatal(err)
	}
	if _, err := mobileCall(root, strings.Replace(start, "first", "second", 1)); err != nil {
		t.Fatal(err)
	}
	if _, err := mobileCall(root, `{"op":"remote","action":"attention","origin":"https://lab.invalid","route":"`+r.Result+`"}`); err == nil {
		t.Error("old route survived recreation")
	}
	if _, err := mobileCall(root, connect); err == nil {
		t.Error("late connect from old activity accepted")
	}
	if _, err := mobileCall(root, strings.Replace(connect, "first", "second", 1)); err != nil {
		t.Fatal(err)
	}
	if _, err := mobileCall(root, `{"op":"detach","owner":"second"}`); err != nil {
		t.Fatal(err)
	}
	if _, err := mobileCall(root, strings.Replace(connect, "first", "second", 1)); err == nil {
		t.Error("detached activity reconnected")
	}
}

func TestMobileStockSessionForget(t *testing.T) {
	root := stockRoot(t)
	if _, err := mobileCall(root, `{"op":"start","storage":"session","owner":"probe"}`); err != nil {
		t.Fatal(err)
	}
	stockAPI(t, "PUT", "coddy/mobile/consent", `{"accepted":true,"version":4}`)
	stockAPI(t, "PUT", "coddy/config", `{"httpserver":{"remotes":[{"name":"lab","url":"https://lab.invalid","token":"`+marker+`"}]}}`)
	if _, err := mobileCall(root, `{"op":"remote","owner":"probe","action":"forget","origin":"https://lab.invalid"}`); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(stockAPI(t, "GET", "coddy/config", ""), []byte("lab.invalid")) {
		t.Fatal("session server still configured")
	}
	noStockMarker(t, root)
}
