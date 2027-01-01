package main

import (
	"archive/zip"
	"bytes"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMobileArchiveStagesOnlyZIP(t *testing.T) {
	root := t.TempDir()
	stage := newArchiveStage(root)
	t.Cleanup(func() { stage.mu.Lock(); defer stage.mu.Unlock(); stage.cleanup() })
	request := func(method, id, body string) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		req := httptest.NewRequest(method, "/coddy/mobile/archive?id="+id, strings.NewReader(body))
		stage.serve(w, req)
		return w
	}
	id := strings.Repeat("a", 32)
	if w := request("POST", id, ""); w.Code != 204 {
		t.Fatalf("create: %d", w.Code)
	}
	if w := request("PUT", id, strings.Repeat("X", archiveChunkLimit+1)); w.Code != 413 {
		t.Fatalf("oversized chunk: %d", w.Code)
	}
	if w := request("POST", id, ""); w.Code != 204 {
		t.Fatalf("create: %d", w.Code)
	}
	if w := request("PUT", id, "arbitrary body"); w.Code != 415 {
		t.Fatalf("non-ZIP body: %d", w.Code)
	}
	if w := request("DELETE", id, ""); w.Code != 404 {
		t.Fatalf("cleanup: %d", w.Code)
	}
	if w := request("POST", id, ""); w.Code != 204 {
		t.Fatalf("create: %d", w.Code)
	}
	var data bytes.Buffer
	archive := zip.NewWriter(&data)
	if _, err := archive.Create("notes.txt"); err != nil {
		t.Fatal(err)
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	for _, chunk := range []string{data.String()[:8], data.String()[8:]} {
		if w := request("PUT", id, chunk); w.Code != 204 {
			t.Fatalf("append: %d", w.Code)
		}
	}
	if w := request("PATCH", id, ""); w.Code != 204 {
		t.Fatalf("finish: %d", w.Code)
	}
	if b, err := os.ReadFile(filepath.Join(root, "archive-transfer", id+".ready")); err != nil || !bytes.Equal(b, data.Bytes()) {
		t.Fatalf("expected completed archive, got %q (%v)", b, err)
	}
	if w := request("PATCH", id, ""); w.Code != 404 {
		t.Fatalf("second finish: %d", w.Code)
	}
}

func TestMobileArchiveDropConsumedOnce(t *testing.T) {
	root := t.TempDir()
	stage := newArchiveStage(root)
	if err := os.MkdirAll(stage.dir, 0700); err != nil {
		t.Fatal(err)
	}
	id := strings.Repeat("a", 32)
	path := filepath.Join(stage.dir, id+".drop")
	if err := os.WriteFile(path, []byte("selected bytes"), 0600); err != nil {
		t.Fatal(err)
	}
	for n, code := range []int{200, 404} {
		w := httptest.NewRecorder()
		stage.serve(w, httptest.NewRequest("GET", "/coddy/mobile/archive?drop="+id, nil))
		if w.Code != code || n == 0 && w.Body.String() != "selected bytes" {
			t.Fatalf("read %d: status %d, body %s", n, w.Code, w.Body)
		}
	}
}

func TestArchiveInactivityAndOwnership(t *testing.T) {
	stage := newArchiveStage(t.TempDir())
	var callbacks []func()
	stage.schedule = func(delay time.Duration, expire func()) func() {
		if delay != archiveStageTTL {
			t.Errorf("unexpected delay: %s", delay)
		}
		callbacks = append(callbacks, expire)
		return func() {} // Simulate callbacks already queued when stopped.
	}
	id, other := strings.Repeat("a", 32), strings.Repeat("b", 32)
	request := func(method, id, body string, want int) {
		t.Helper()
		w := httptest.NewRecorder()
		stage.serve(w, httptest.NewRequest(method, "/coddy/mobile/archive?id="+id, strings.NewReader(body)))
		if w.Code != want {
			t.Fatalf("%s: got %d, want %d", method, w.Code, want)
		}
	}
	request("POST", "../bad", "", 400)
	request("POST", strings.ToUpper(id), "", 400)
	request("POST", id, "", 204)
	request("POST", other, "", 409)
	request("DELETE", other, "", 404)
	request("PUT", id, "PK\x03\x04corrupt", 204)
	callbacks[0]()
	request("PATCH", id, "", 415)
	request("POST", id, "", 204)
	var data bytes.Buffer
	if err := zip.NewWriter(&data).Close(); err != nil {
		t.Fatal(err)
	}
	request("PUT", id, data.String(), 204)
	request("PATCH", id, "", 204)
	for _, expire := range callbacks[:len(callbacks)-1] {
		expire()
	}
	request("POST", other, "", 409)
	callbacks[len(callbacks)-1]()
	if _, err := os.Stat(filepath.Join(stage.dir, id+".ready")); !os.IsNotExist(err) {
		t.Fatalf("ready file survived expiry: %v", err)
	}
	request("POST", other, "", 204)
	request("DELETE", other, "", 204)
	request("POST", id, "", 204)
	request("PUT", id, "", 400)
	request("POST", other, "", 204)
	request("DELETE", other, "", 204)
}
