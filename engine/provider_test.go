package main

import (
	"encoding/json"
	"github.com/EvilFreelancer/coddy-agent/internal/llm"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestProviderRoundTrip(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Model    string
			Messages []struct {
				Role    string
				Content json.RawMessage
			}
			Tools []struct{ Function struct{ Name string } }
		}
		if json.NewDecoder(r.Body).Decode(&request) != nil || request.Model != "mobile-test" || r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer test-fixture" {
			t.Error("unexpected model request")
		}
		if len(request.Messages) == 0 || request.Messages[0].Role != "system" || !strings.Contains(string(request.Messages[0].Content), "Coddy Mobile safety") {
			t.Error("mobile safety policy missing from provider input")
		}
		for _, tool := range request.Tools {
			if !mobileRestriction().Allows(tool.Function.Name) {
				t.Errorf("unexpected tool %q", tool.Function.Name)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"id":"fixture","object":"chat.completion","model":"mobile-test","choices":[{"index":0,"message":{"role":"assistant","content":"mobile-transport-ok"},"finish_reason":"stop"}]}`)
	}))
	defer upstream.Close()
	root := t.TempDir()
	key := make([]byte, 32)
	for i := 0; i < 2; i++ {
		func() {
			srv, err := startWithProvider(root, key, false, func(p llm.ProviderInput) (llm.Provider, error) {
				if p.BaseURL != "https://api.openai.com/v1" || p.ProxyURL != "none" {
					t.Error("incorrect provider route")
				}
				p.BaseURL = upstream.URL + "/v1"
				return llm.NewProvider(p)
			})
			if err != nil {
				t.Fatal(err)
			}
			defer srv.close()
			call := func(method, path, body string, want int) string {
				t.Helper()
				r, err := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
				if err != nil {
					t.Fatal(err)
				}
				r.AddCookie(&http.Cookie{Name: "coddy_mobile", Value: srv.Token})
				r.Header.Set("Content-Type", "application/json")
				res, err := (&http.Client{Timeout: 15 * time.Second}).Do(r)
				if err != nil {
					t.Fatal(err)
				}
				defer res.Body.Close()
				data, err := io.ReadAll(res.Body)
				if err != nil || res.StatusCode != want || strings.Contains(string(data), "test-fixture") {
					t.Fatalf("%s: %v %d %.240s", path, err, res.StatusCode, data)
				}
				return string(data)
			}
			if i == 0 {
				call("POST", "coddy/providers/models", `{}`, 403)
				call("POST", "v1/responses", `{"model":"agent","input":"test"}`, 403)
				call("PUT", "coddy/mobile/consent", `{}`, 400)
				call("PUT", "coddy/mobile/consent", `{"accepted":true,"version":0}`, 400)
				call("PUT", "coddy/mobile/consent", `{"accepted":true,"version":2}`, 200)
				call("POST", "coddy/providers/models", `{"name":"bad","type":"openai","api_key_command":"invalid"}`, 400)
				call("PUT", "coddy/config", `{"providers":[{"name":"cloud","type":"openai","api_key":"test-fixture"}],"models":[{"model":"cloud/mobile-test","stream":false,"max_tokens":512}],"agent":{"model":"cloud/mobile-test","prompt_suggestions":false,"llm_retry_max":0}}`, 200)
			}
			if !strings.Contains(call("GET", "coddy/mobile/consent", "", 200), `"accepted":true`) {
				t.Fatal("consent was not saved")
			}
			call("GET", "coddy/config", "", 200)
			if !strings.Contains(call("GET", "v1/models", "", 200), "cloud/mobile-test") {
				t.Fatal("model not published")
			}
			answer := call("POST", "v1/responses", `{"model":"agent","input":"test","stream":true}`, 200)
			if !strings.Contains(answer, "mobile-transport-ok") || srv.activity.snapshot().Event != "done" {
				t.Fatalf("turn: %s", answer[max(0, len(answer)-620):])
			}
			if i == 1 {
				call("PUT", "coddy/mobile/consent", `{"accepted":false,"version":2}`, 200)
				call("POST", "v1/responses", `{"model":"agent","input":"test"}`, 403)
				call("POST", "coddy/providers/models", `{}`, 403)
			}
		}()
	}
}

func TestListingPolicy(t *testing.T) {
	s, err := loadSettings(mobileSettingsPaths(t), make([]byte, 32), false)
	if err != nil {
		t.Fatal(err)
	}
	h := s.catalog(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, err := io.ReadAll(r.Body)
		if err != nil || !strings.Contains(string(b), `"proxy":"none"`) || !strings.Contains(string(b), `"api_base":"https://api.openai.com/v1"`) {
			t.Fatal("wrong listing route")
		}
		w.WriteHeader(204)
	}))
	for _, tt := range []struct {
		body   string
		status int
	}{
		{`{"name":"cloud","type":"openai","api_key":"test-fixture"}`, 204},
		{`{"name":"cloud","type":"openai","api_base":"https://other.invalid","api_key":"test-fixture"}`, 400},
	} {
		w := httptest.NewRecorder()
		h(w, httptest.NewRequest("POST", "/coddy/providers/models", strings.NewReader(tt.body)))
		if w.Code != tt.status {
			t.Error(w.Code, w.Body.String())
		}
	}
}
