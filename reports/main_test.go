package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func response(code int, body string) *http.Response {
	return &http.Response{StatusCode: code, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}
}
func testRelay(t *testing.T, private bool) *relay {
	t.Helper()
	return &relay{repo: "owner/private", token: "fake", slots: make(chan struct{}, 8), client: &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "api.github.com" {
			t.Fatal(r.URL)
		}
		if r.Method == "GET" {
			if private {
				return response(200, `{"private":true}`), nil
			}
			return response(200, `{"private":false}`), nil
		}
		var p map[string]string
		if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(p["body"], "@evil") || !strings.Contains(p["body"], "406576696c") {
			t.Fatalf("unsafe body %q", p["body"])
		}
		if !strings.HasPrefix(p["title"], "Response report ") || len(p["title"]) != len("Response report ")+32 {
			t.Fatal(p)
		}
		return response(201, `{}`), nil
	})}}
}
func TestSubmission(t *testing.T) {
	s := testRelay(t, true)
	req := httptest.NewRequest("POST", endpoint, strings.NewReader(`{"reason":"other","excerpt":"@evil"}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	handler(s).ServeHTTP(w, req)
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body)
	}
	var result map[string]string
	if json.Unmarshal(w.Body.Bytes(), &result) != nil || len(result["id"]) != 32 {
		t.Fatal(w.Body)
	}
}
func TestPrivateFailClosed(t *testing.T) {
	s := testRelay(t, false)
	req := httptest.NewRequest("POST", endpoint, strings.NewReader(`{"reason":"other"}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	handler(s).ServeHTTP(w, req)
	if w.Code != 503 {
		t.Fatal(w.Code)
	}
}
func TestValidation(t *testing.T) {
	s := testRelay(t, true)
	cases := []string{`{}`, `{"reason":"other","x":1}`, `{"reason":"other","reason":"hate"}`, `{"reason":"other","excerpt":null}`, `{"reason":"other"} {}`, `{"reason":"other","excerpt":"` + strings.Repeat("a", 2001) + `"}`, "{\"reason\":\"other\",\"excerpt\":\"\xff\"}"}
	for _, body := range cases {
		r := httptest.NewRequest("POST", endpoint, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		handler(s).ServeHTTP(w, r)
		if w.Code != 400 {
			t.Fatalf("%q: %d", body, w.Code)
		}
	}
}
func TestMethodsAndLimits(t *testing.T) {
	s := testRelay(t, true)
	for _, tc := range []struct {
		method, body string
		code         int
	}{{"GET", "", 405}, {"OPTIONS", "", 204}, {"POST", strings.Repeat("a", maxBody+1), 413}} {
		r := httptest.NewRequest(tc.method, endpoint, strings.NewReader(tc.body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		handler(s).ServeHTTP(w, r)
		if w.Code != tc.code || w.Header().Get("Access-Control-Allow-Origin") != "*" {
			t.Fatal(tc, w.Code, w.Header())
		}
	}
}

func TestUpstreamFailure(t *testing.T) {
	for _, code := range []int{302, 403, 500} {
		calls := 0
		s := &relay{repo: "owner/private", token: "fake", slots: make(chan struct{}, 8), client: &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
			calls++
			if r.Method == "GET" {
				return response(200, `{"private":true}`), nil
			}
			return response(code, `secret upstream detail`), nil
		})}}
		req := httptest.NewRequest("POST", endpoint, strings.NewReader(`{"reason":"other"}`))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		handler(s).ServeHTTP(w, req)
		if w.Code != 503 || strings.Contains(w.Body.String(), "secret") || calls != 2 {
			t.Fatal(code, w.Code, w.Body, calls)
		}
	}
}
func TestBusy(t *testing.T) {
	s := testRelay(t, true)
	for i := 0; i < cap(s.slots); i++ {
		s.slots <- struct{}{}
	}
	r := httptest.NewRequest("POST", endpoint, strings.NewReader(`{"reason":"other"}`))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	handler(s).ServeHTTP(w, r)
	if w.Code != 503 {
		t.Fatal(w.Code)
	}
}
