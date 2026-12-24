package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"

	"github.com/EvilFreelancer/coddy-agent/internal/llm"
)

// A change to the recipients or the disclosure requires fresh consent.
const consentVersion = 4
const consentRecord = "coddy-provider-consent-v4\n"

// Native hosts run one runtime per process. The transport check also covers
// background calls and new retries of a turn started before withdrawal.
type providerConsent struct {
	mu   sync.Mutex
	file string
	demo bool
}

func loadConsent(home string, demo bool) (*providerConsent, error) {
	c := &providerConsent{file: filepath.Join(home, "provider-consent"), demo: demo}
	llm.MobileProviderConsent.Store(false)
	if !demo {
		data, err := os.ReadFile(c.file)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		llm.MobileProviderConsent.Store(string(data) == consentRecord)
	}
	return c, nil
}

func (c *providerConsent) allowed() bool { return c.demo || llm.MobileProviderConsent.Load() }

func (c *providerConsent) set(accepted bool) error {
	if !accepted {
		llm.MobileProviderConsent.Store(false)
		if err := os.Remove(c.file); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	if err := os.WriteFile(c.file, []byte(consentRecord), 0600); err != nil {
		return err
	}
	llm.MobileProviderConsent.Store(true)
	return nil
}

func (c *providerConsent) serve(w http.ResponseWriter, r *http.Request) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if r.Method == http.MethodPut {
		var decision struct {
			Accepted *bool `json:"accepted"`
			Version  int   `json:"version"`
		}
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256))
		d.DisallowUnknownFields()
		if c.demo || r.Header.Get("Content-Type") != "application/json" || d.Decode(&decision) != nil || d.Decode(new(any)) != io.EOF || decision.Accepted == nil || decision.Version != consentVersion {
			writeSettingsResult(w, 400, "Invalid consent decision")
			return
		}
		if err := c.set(*decision.Accepted); err != nil {
			writeSettingsResult(w, 500, "Cannot save consent decision")
			return
		}
	}
	writeSettingsJSON(w, 200, map[string]any{"accepted": c.allowed(), "version": consentVersion, "demo": c.demo})
}

func (c *providerConsent) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !c.allowed() {
			writeSettingsResult(w, 403, "Provider consent required")
			return
		}
		next.ServeHTTP(w, r)
	})
}
