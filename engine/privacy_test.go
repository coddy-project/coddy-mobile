package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/EvilFreelancer/coddy-agent/internal/llm"
)

type reportRoundTrip func(*http.Request) (*http.Response, error)

func (f reportRoundTrip) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestReportBoundary(t *testing.T) {
	const id = "00112233445566778899aabbccddeeff"
	for _, tt := range []struct {
		input    string
		upstream int
		result   string
		want     int
	}{
		{`{"reason":"unsafe","excerpt":"ok"}`, 201, `{"id":"` + id + `","secret":"upstream"}`, 201},
		{`{"reason":"privacy"}`, 307, `redirect`, 502},
		{`{"reason":"privacy"}`, 201, `{"id":"invalid"}`, 502},
		{`{"reason":"privacy"}`, 503, `secret`, 502},
		{`{"reason":"other","api_key":"secret"}`, 0, "", 400},
		{`{"reason":"other","excerpt":"` + strings.Repeat("a", 2001) + `"}`, 0, "", 400},
		{`{"reason":"unknown"}`, 0, "", 400},
	} {
		count := 0
		h := reportHandler(reportRoundTrip(func(r *http.Request) (*http.Response, error) {
			count++
			body, err := io.ReadAll(r.Body)
			r.Body.Close()
			if err != nil || count != 1 || tt.upstream == 0 || string(body) != tt.input || r.URL.String() != reportEndpoint || r.Method != "POST" || len(r.Header) != 1 || r.Header.Get("Content-Type") != "application/json" {
				t.Fatal("unexpected external report")
			}
			return &http.Response{StatusCode: tt.upstream, Header: http.Header{"Location": []string{"https://invalid.invalid/"}}, Body: io.NopCloser(strings.NewReader(tt.result))}, nil
		}))
		r := httptest.NewRequest("POST", "/coddy/mobile/response-reports", strings.NewReader(tt.input))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Cookie", "coddy_mobile=secret")
		r.Header.Set("Authorization", "Bearer secret")
		w := httptest.NewRecorder()
		h(w, r)
		if w.Code != tt.want || strings.Contains(w.Body.String(), "secret") || (tt.upstream > 0) != (count == 1) || (tt.want == 201 && !strings.Contains(w.Body.String(), id)) {
			t.Fatalf("unexpected response %d: %s", w.Code, w.Body.String())
		}
	}
}

func TestWithdrawalStopsExistingProviderClient(t *testing.T) {
	dir := t.TempDir()
	c, err := loadConsent(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	client, err := llm.HTTPClientForProviderProxy("none")
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	defer server.Close()
	for _, accepted := range []bool{false, true, false} {
		if err := c.set(accepted); err != nil {
			t.Fatal(err)
		}
		res, err := client.Get(server.URL)
		if res != nil {
			res.Body.Close()
		}
		if (err == nil) != accepted {
			t.Fatalf("provider permission %t, err %v", accepted, err)
		}
	}
	c, err = loadConsent(dir, false)
	if err != nil || c.allowed() {
		t.Fatal("revoked consent restored")
	}
	w := httptest.NewRecorder()
	c.serve(w, httptest.NewRequest("GET", "/", nil))
	if !json.Valid(w.Body.Bytes()) {
		t.Fatal("invalid status")
	}
}
