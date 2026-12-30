package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/EvilFreelancer/coddy-agent/internal/llm"
)

func TestProviderConsentRequiresFreshDecisionAfterDisclosureChange(t *testing.T) {
	t.Cleanup(func() { llm.SetMobileProviderConsent(false) })
	home := filepath.Join(t.TempDir(), "coddy")
	if err := os.Mkdir(home, 0700); err != nil {
		t.Fatal(err)
	}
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

func TestProviderConsentWithdrawalSurvivesStaleReceipt(t *testing.T) {
	t.Cleanup(func() { llm.SetMobileProviderConsent(false) })
	home := filepath.Join(t.TempDir(), "coddy")
	if err := os.Mkdir(home, 0700); err != nil {
		t.Fatal(err)
	}
	consent, err := loadConsent(home, false)
	if err != nil {
		t.Fatal(err)
	}
	call := func(method, body string, status int, state string) {
		t.Helper()
		r := httptest.NewRequest(method, "/coddy/mobile/consent", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		consent.serve(w, r)
		if w.Code != status || state != "" && !strings.Contains(w.Body.String(), `"state":"`+state+`"`) {
			t.Fatalf("%s consent: got %d %s, want %d %s", method, w.Code, w.Body, status, state)
		}
	}
	call(http.MethodPut, `{"accepted":true,"version":4}`, http.StatusOK, "")
	call(http.MethodPut, `{"accepted":false,"version":4}`, http.StatusOK, "")
	if err := os.WriteFile(filepath.Join(home, "provider-consent"), []byte(consentRecord), 0600); err != nil {
		t.Fatal(err)
	}
	consent, err = loadConsent(home, false)
	if err != nil || consent.allowed() {
		t.Fatalf("stale acceptance re-enabled the provider after withdrawal: %v", err)
	}
	call(http.MethodGet, "", http.StatusOK, "refused")
	call(http.MethodPut, `{"accepted":true,"version":4}`, http.StatusOK, "accepted")
}

func TestProviderConsentInterruptedWithdrawalFailsClosedOnRestart(t *testing.T) {
	t.Cleanup(func() { llm.SetMobileProviderConsent(false) })
	home := filepath.Join(t.TempDir(), "coddy")
	if err := os.Mkdir(home, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "provider-consent"), []byte(consentRecord), 0600); err != nil {
		t.Fatal(err)
	}
	consent, err := loadConsent(home, false)
	if err != nil {
		t.Fatal(err)
	}
	call := func(method, body string, status int, state string) {
		t.Helper()
		r := httptest.NewRequest(method, "/coddy/mobile/consent", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		consent.serve(w, r)
		if w.Code != status || state != "" && !strings.Contains(w.Body.String(), `"state":"`+state+`"`) {
			t.Fatalf("%s consent: got %d %s, want %d %s", method, w.Code, w.Body, status, state)
		}
	}
	marker := filepath.Join(home, "provider-consent-decision")
	if err := os.Mkdir(marker, 0700); err != nil {
		t.Fatal(err)
	}
	call(http.MethodPut, `{"accepted":false,"version":4}`, http.StatusInternalServerError, "withdrawal-pending")
	if consent.allowed() {
		t.Fatal("failed refusal left the provider enabled in this process")
	}
	consent, err = loadConsent(home, false)
	if err != nil || consent.allowed() {
		t.Fatalf("ambiguous refusal re-enabled the provider: %v", err)
	}
	call(http.MethodGet, "", http.StatusOK, "withdrawal-pending")
	if err := os.Remove(marker); err != nil {
		t.Fatal(err)
	}
	call(http.MethodPut, `{"accepted":false,"version":4}`, http.StatusOK, "refused")
}

func TestProviderConsentReadOnlyHomeFailsClosed(t *testing.T) {
	t.Cleanup(func() { llm.SetMobileProviderConsent(false) })
	home := filepath.Join(t.TempDir(), "coddy")
	if err := os.Mkdir(home, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "provider-consent"), []byte(consentRecord), 0600); err != nil {
		t.Fatal(err)
	}
	consent, err := loadConsent(home, false)
	if err != nil || !consent.allowed() {
		t.Fatalf("initial acceptance was not loaded: %v", err)
	}
	if err := os.Chmod(home, 0500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(home, 0700); err != nil {
			t.Error(err)
		}
	})
	if file, err := os.CreateTemp(home, "permission-check"); err == nil {
		file.Close()
		os.Remove(file.Name())
		t.Skip("current user can write a read-only directory")
	}
	r := httptest.NewRequest(http.MethodPut, "/coddy/mobile/consent", strings.NewReader(`{"accepted":false,"version":4}`))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	consent.serve(w, r)
	if w.Code != http.StatusInternalServerError || consent.allowed() || !strings.Contains(w.Body.String(), `"state":"withdrawal-pending"`) {
		t.Fatalf("failure should not report success or allow a send: %d %s", w.Code, w.Body)
	}
	consent, err = loadConsent(home, false)
	if err != nil || consent.allowed() || consent.state != consentPending {
		t.Fatalf("read-only storage should not reinstate acceptance: %v", err)
	}
	if err := os.Chmod(home, 0700); err != nil {
		t.Fatal(err)
	}
	consent, err = loadConsent(home, false)
	if err != nil || consent.allowed() || consent.state != consentPending {
		t.Fatalf("restoring directory permissions should not reinstate acceptance: %v", err)
	}
	if err := consent.set(false); err != nil || consent.state != consentRefused {
		t.Fatalf("retry should confirm refusal after restoring permissions: %v", err)
	}
}

func TestProviderConsentInterruptedBeforeDecisionRename(t *testing.T) {
	t.Cleanup(func() { llm.SetMobileProviderConsent(false) })
	home := filepath.Join(t.TempDir(), "coddy")
	if err := os.Mkdir(home, 0700); err != nil {
		t.Fatal(err)
	}
	consent, err := loadConsent(home, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := consent.set(true); err != nil {
		t.Fatal(err)
	}
	// Model a process stopping after durably journaling intent but before
	// replacing its accepted decision.
	if err := beginConsentUpdate(consent.pending); err != nil {
		t.Fatal(err)
	}
	consent, err = loadConsent(home, false)
	if err != nil || consent.allowed() || consent.state != consentPending {
		t.Fatalf("interrupted withdrawal did not block the earlier acceptance: %v", err)
	}
	if err := consent.set(true); err == nil {
		t.Fatal("an unconfirmed withdrawal must be resolved before re-acceptance")
	}
	if err := consent.set(false); err != nil || consent.state != consentRefused {
		t.Fatalf("retry did not save refusal: %v", err)
	}
}

func TestProviderConsentFailedReacceptanceDoesNotExposeLegacyReceipt(t *testing.T) {
	t.Cleanup(func() { llm.SetMobileProviderConsent(false) })
	home := filepath.Join(t.TempDir(), "coddy")
	if err := os.Mkdir(home, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "provider-consent"), []byte(consentRecord), 0600); err != nil {
		t.Fatal(err)
	}
	consent, err := loadConsent(home, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := consent.set(false); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(home, 0500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(home, 0700) })
	if file, err := os.CreateTemp(home, "permission-check"); err == nil {
		file.Close()
		os.Remove(file.Name())
		t.Skip("current user can write a read-only directory")
	}
	if err := consent.set(true); err == nil || consent.allowed() {
		t.Fatalf("re-acceptance should fail with read-only storage: %v", err)
	}
	if err := os.Chmod(home, 0700); err != nil {
		t.Fatal(err)
	}
	consent, err = loadConsent(home, false)
	if err != nil || consent.allowed() || consent.state != consentPending {
		t.Fatalf("failed re-acceptance exposed legacy approval: %v", err)
	}
}

func TestProviderConsentInterruptedReacceptanceFailsClosed(t *testing.T) {
	t.Cleanup(func() { llm.SetMobileProviderConsent(false) })
	home := filepath.Join(t.TempDir(), "coddy")
	if err := os.Mkdir(home, 0700); err != nil {
		t.Fatal(err)
	}
	consent, err := loadConsent(home, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := consent.set(false); err != nil {
		t.Fatal(err)
	}
	// The acceptance rename is visible, but the transaction did not reach
	// the point where it could clear the journal and enable requests.
	if err := beginConsentUpdate(consent.pending); err != nil {
		t.Fatal(err)
	}
	if err := writeConsentRecord(consent.decision, consentRecord); err != nil {
		t.Fatal(err)
	}
	consent, err = loadConsent(home, false)
	if err != nil || consent.allowed() || consent.state != consentPending {
		t.Fatalf("interrupted re-acceptance granted consent: %v", err)
	}
	if err := consent.set(false); err != nil || consent.state != consentRefused {
		t.Fatalf("retry should confirm refusal after an interrupted re-acceptance: %v", err)
	}
}

func TestProviderConsentUnavailableJournalDoesNotRestoreAcceptance(t *testing.T) {
	t.Cleanup(func() { llm.SetMobileProviderConsent(false) })
	home := filepath.Join(t.TempDir(), "coddy")
	if err := os.Mkdir(home, 0700); err != nil {
		t.Fatal(err)
	}
	c, err := loadConsent(home, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.set(true); err != nil {
		t.Fatal(err)
	}
	// A missing parent makes journal creation fail even for a privileged user.
	c.pending = filepath.Join(home, "unavailable", "journal")
	if err := c.set(false); err == nil || c.allowed() || c.state != consentPending {
		t.Fatalf("journal failure must be reported and block requests: %v", err)
	}
	c, err = loadConsent(home, false)
	if err != nil || c.allowed() || c.state != consentRefused {
		t.Fatalf("old acceptance returned after a journal failure: %+v, %v", c, err)
	}
}

func TestProviderConsentWithdrawalRetiresLegacyApproval(t *testing.T) {
	t.Cleanup(func() { llm.SetMobileProviderConsent(false) })
	home := filepath.Join(t.TempDir(), "coddy")
	if err := os.Mkdir(home, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "provider-consent"), []byte(consentRecord), 0600); err != nil {
		t.Fatal(err)
	}
	c, err := loadConsent(home, false)
	if err != nil || !c.allowed() {
		t.Fatalf("upgrade: %v", err)
	}
	if err := c.set(false); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(c.decision); err != nil {
		t.Fatal(err)
	}
	if c, err = loadConsent(home, false); err != nil || c.allowed() {
		t.Fatalf("old approval usable after a confirmed withdrawal: %v", err)
	}
}

func TestProviderConsentLateAcceptanceCannotUndoWithdrawal(t *testing.T) {
	t.Cleanup(func() { llm.SetMobileProviderConsent(false) })
	home := filepath.Join(t.TempDir(), "coddy")
	if err := os.Mkdir(home, 0700); err != nil {
		t.Fatal(err)
	}
	c, err := loadConsent(home, false)
	if err != nil {
		t.Fatal(err)
	}
	put := func(body io.Reader) int {
		r := httptest.NewRequest(http.MethodPut, "/coddy/mobile/consent", body)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		c.serve(w, r)
		return w.Code
	}
	r, w := io.Pipe()
	defer r.Close()
	defer w.Close()
	result := make(chan int, 1)
	go func() { result <- put(r) }()
	if _, err := io.WriteString(w, `{"accepted":true,`); err != nil {
		t.Fatal(err)
	}
	if got := put(strings.NewReader(`{"accepted":false,"version":4}`)); got != http.StatusOK {
		t.Fatalf("withdrawal: %d", got)
	}
	if _, err := io.WriteString(w, `"version":4}`); err != nil {
		t.Fatal(err)
	}
	w.Close()
	if status := <-result; status < 400 || c.allowed() || c.savedState() != consentRefused {
		t.Fatalf("delayed approval: HTTP %d, saved %s", status, c.savedState())
	}
}
