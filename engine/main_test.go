package main

import (
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestEmbeddedMobile(t *testing.T) {
	root := t.TempDir()
	start := func() *runtimeServer {
		srv, err := startRuntime(root, make([]byte, 32), true)
		if err != nil {
			t.Fatal(err)
		}
		return srv
	}
	srv := start()
	defer func() { srv.close() }()
	client := &http.Client{Timeout: 20 * time.Second}
	request := func(path, body, secret, origin string, want int) (string, string) {
		t.Helper()
		method := "GET"
		if body != "" {
			method = "POST"
		}
		req, err := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		if secret != "" {
			req.AddCookie(&http.Cookie{Name: "coddy_mobile", Value: secret})
		}
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, err := io.ReadAll(res.Body)
		if err != nil || res.StatusCode != want {
			t.Fatalf("%s: %d %v %.500s", path, res.StatusCode, err, b)
		}
		return string(b), res.Header.Get("X-Coddy-Session-ID")
	}
	request("", "", "", "", 403)
	request("coddy/sessions", "", "wrong", "", 403)
	request("coddy/sessions", "", srv.Token, "http://127.0.0.1:1234", 403)
	request("coddy/sessions/foo/terminal", "{}", srv.Token, "", 403)
	// Reporting is a native user navigation, never an HTTP forwarding API.
	request("coddy/mobile/open-report", "", srv.Token, "", 403)
	request("coddy/mobile/response-reports", "{}", srv.Token, "", 403)
	page, _ := request("", "", srv.Token, "", 200)
	if !strings.Contains(page, "app.js") || strings.Contains(page, srv.Token) {
		t.Fatal("wrong shell")
	}
	request("app.js", "", srv.Token, "", 200)
	request("v1/models", "", srv.Token, "", 200)
	preview, _ := request("coddy/workspace/context?home=true", "", srv.Token, "", 200)
	var workspace struct {
		Path string `json:"path"`
	}
	if json.Unmarshal([]byte(preview), &workspace) != nil || workspace.Path != filepath.Join(root, "project") {
		t.Fatal(preview)
	}
	pick := "coddy/sessions/sess_mobile_test/workspace"
	request(pick, `{"path":"/"}`, srv.Token, "", 403)
	body, _ := json.Marshal(workspace)
	request(pick, string(body), srv.Token, "", 200)
	data, id := request("v1/responses", `{"model":"agent","input":"read README.md","stream":true}`, srv.Token, strings.TrimSuffix(srv.URL, "/"), 200)
	if id == "" || !strings.Contains(data, "README.md") || !strings.Contains(data, "data: [DONE]") {
		t.Fatalf("missing SSE: %.650s ... %s", data, data[max(0, len(data)-600):])
	}
	token := srv.Token
	srv.close()
	srv = start()
	request("", "", token, "", 403)
	history, _ := request("coddy/sessions/"+id+"/messages", "", srv.Token, "", 200)
	if !strings.Contains(history, "без доступа к сети") {
		t.Fatalf("missing read result: %.800s", history)
	}
}
