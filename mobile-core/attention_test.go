package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestMobileStockAttention(t *testing.T) {
	root := t.TempDir()
	for _, key := range []string{"HOME", "TMPDIR", "CODDY_HOME"} {
		t.Setenv(key, root)
	}
	reply, err := mobileCall(root, `{"op":"start"}`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { mobileProcess.current.stop(); mobileProcess.current = nil }()
	if err := mobileProcess.current.consent.set(true); err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, reply.URL+"coddy/attention", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.AddCookie(&http.Cookie{Name: "coddy_mobile", Value: reply.Token})
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var remote mobileReply
	if err := json.NewDecoder(resp.Body).Decode(&remote); err != nil || resp.StatusCode != 200 {
		t.Fatalf("attention: %d %v", resp.StatusCode, err)
	}
	native, err := mobileCall(root, `{"op":"status"}`)
	if err != nil || native != remote || native.Event != "idle" {
		t.Fatalf("native %+v, HTTP %+v, err %v", native, remote, err)
	}
	defer mobileProcess.current.status.WaitPermission()()
	if err := mobileProcess.current.consent.set(false); err != nil {
		t.Fatal(err)
	}
	native, err = mobileCall(root, `{"op":"status"}`)
	if err != nil || native != (mobileReply{Event: "idle"}) {
		t.Fatalf("withdrawal exposed stale turn attention: %+v, %v", native, err)
	}

}

func TestMobileWatchStatus(t *testing.T) {
	root := t.TempDir()
	for _, key := range []string{"HOME", "TMPDIR", "CODDY_HOME"} {
		t.Setenv(key, root)
	}
	if _, err := mobileCall(root, `{"op":"start"}`); err != nil {
		t.Fatal(err)
	}
	defer func() { mobileProcess.current.stop(); mobileProcess.current = nil }()
	if _, err := mobileCall(root+"/other", `{"op":"watchStatus"}`); err == nil {
		t.Fatal("foreign app root subscribed")
	}
	watch, err := mobileCall(root, `{"op":"watchStatus"}`)
	if err != nil {
		t.Fatalf("no native event source: %v", err)
	}
	encoded, err := json.Marshal(watch)
	var subscription struct{ FD int }
	if err != nil || json.Unmarshal(encoded, &subscription) != nil || subscription.FD <= 0 || watch.Token != "" {
		t.Fatalf("expected only a native read descriptor, got %s", encoded)
	}
	defer unix.Close(subscription.FD)
	var hint [2]byte
	if _, err := unix.Read(subscription.FD, hint[:]); err != unix.EAGAIN {
		t.Fatalf("idle watch should be nonblocking and quiet: %v", err)
	}
	srv := mobileProcess.current
	for _, decision := range []string{`{"accepted":true,"version":4}`, `{"accepted":false,"version":4}`} {
		req := httptest.NewRequest(http.MethodPut, srv.URL+"coddy/mobile/consent", strings.NewReader(decision))
		req.AddCookie(&http.Cookie{Name: "coddy_mobile", Value: srv.Token})
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		srv.guard(req.Host, http.NotFoundHandler()).ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("consent: %d %s", w.Code, w.Body)
		}
		if n, err := unix.Read(subscription.FD, hint[:]); n != 1 || err != nil {
			t.Fatalf("no consent signal: %v %v", n, err)
		}
	}
}

// A second approval can arrive before the first response reaches the client.
type consentResponse struct {
	*httptest.ResponseRecorder
	beforeWrite func()
}

func (r consentResponse) WriteHeader(status int) {
	r.beforeWrite()
	r.ResponseRecorder.WriteHeader(status)
}

func TestMobileConsentEdgesBeforeResponse(t *testing.T) {
	root := t.TempDir()
	for _, key := range []string{"HOME", "TMPDIR", "CODDY_HOME"} {
		t.Setenv(key, root)
	}
	if _, err := mobileCall(root, `{"op":"start"}`); err != nil {
		t.Fatal(err)
	}
	srv := mobileProcess.current
	defer func() { srv.stop(); mobileProcess.current = nil }()
	if err := srv.consent.set(true); err != nil {
		t.Fatal(err)
	}
	srv.status.BeginTurn()
	defer srv.status.EndTurn(false)
	_, old, _ := srv.status.MobileSnapshot()
	put := func(w http.ResponseWriter, decision string) {
		req := httptest.NewRequest(http.MethodPut, srv.URL+"coddy/mobile/consent", strings.NewReader(`{"accepted":`+decision+`,"version":4}`))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: "coddy_mobile", Value: srv.Token})
		srv.guard(req.Host, http.NotFoundHandler()).ServeHTTP(w, req)
	}
	put(consentResponse{httptest.NewRecorder(), func() {
		if _, current, _ := srv.status.MobileSnapshot(); current == old {
			t.Error("withdrawal still shares the old continuation before response")
		}
		put(httptest.NewRecorder(), "true")
	}}, "false")
	if _, current, _ := srv.status.MobileSnapshot(); current == old || !srv.consent.allowed() {
		t.Fatal("reapproval inherited the old continuation")
	}
}
