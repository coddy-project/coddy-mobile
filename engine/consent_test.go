package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/EvilFreelancer/coddy-agent/internal/llm"
)

func TestProviderConsentRequiresFreshDecisionAfterDisclosureChange(t *testing.T) {
	t.Cleanup(func() { llm.MobileProviderConsent.Store(false) })
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, "provider-consent"), []byte("coddy-provider-consent-v3\n"), 0600); err != nil {
		t.Fatal(err)
	}
	consent, err := loadConsent(home, false)
	if err != nil {
		t.Fatal(err)
	}
	call := func(method, body string, status int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, "/coddy/mobile/consent", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		consent.serve(w, r)
		if w.Code != status {
			t.Fatalf("%s consent: got %d, want %d: %s", method, w.Code, status, w.Body)
		}
		return w
	}
	var decision struct {
		Accepted bool `json:"accepted"`
		Version  int  `json:"version"`
	}
	if err := json.Unmarshal(call(http.MethodGet, "", http.StatusOK).Body.Bytes(), &decision); err != nil {
		t.Fatal(err)
	}
	if decision.Accepted || decision.Version != 4 || consent.allowed() {
		t.Fatalf("prior consent must not grant access after the disclosure changes: %+v", decision)
	}
	call(http.MethodPut, `{"accepted":true,"version":3}`, http.StatusBadRequest)
	if consent.allowed() {
		t.Fatal("an outdated disclosure must not grant access")
	}
	call(http.MethodPut, `{"accepted":true,"version":4}`, http.StatusOK)
	consent, err = loadConsent(home, false)
	if err != nil {
		t.Fatal(err)
	}
	if !consent.allowed() {
		t.Fatal("a fresh decision must persist across reloads")
	}
}
