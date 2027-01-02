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
const refusalRecord = "coddy-provider-refusal-v4\n"

const (
	consentUndecided = "undecided"
	consentAccepted  = "accepted"
	consentRefused   = "refused"
	consentPending   = "withdrawal-pending"
	consentDemo      = "demo"
)

// The journal takes precedence over the old receipt. An incomplete or
// unreadable transaction never grants consent.
type providerConsent struct {
	mu          sync.Mutex
	withdrawals uint64
	onChange    func()
	legacy      string
	decision    string
	pending     string
	state       string
	demo        bool
}

func loadConsent(home string, demo bool) (*providerConsent, error) {
	llm.SetMobileProviderConsent(false)
	c := &providerConsent{
		legacy:   filepath.Join(home, "provider-consent"),
		decision: filepath.Join(home, "provider-consent-decision"),
		// The runtime keeps home under its app-private root. Journal intent
		// in the root so a permissions problem in home cannot hide it.
		pending: filepath.Join(filepath.Dir(home), "provider-consent-withdrawal"),
		demo:    demo,
	}
	if demo {
		c.state = consentDemo
		return c, nil
	}
	c.state = c.savedState()
	if c.state == consentAccepted {
		// If this home cannot journal a withdrawal, do not trust an old
		// acceptance while the storage remains unavailable for writes.
		file, err := os.CreateTemp(home, ".provider-consent-check-*")
		if err != nil {
			c.state = consentPending
		} else if err := errors.Join(file.Close(), os.Remove(file.Name())); err != nil {
			c.state = consentPending
		}
	}
	llm.SetMobileProviderConsent(c.state == consentAccepted)
	return c, nil
}

func readConsentRecord(path string) (string, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("consent record is not a regular file")
	}
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, 128))
	return string(data), err
}

func (c *providerConsent) savedState() string {
	if _, err := os.Lstat(c.pending); !errors.Is(err, os.ErrNotExist) {
		return consentPending
	}
	switch data, err := readConsentRecord(c.decision); {
	case err == nil && data == refusalRecord:
		return consentRefused
	case err == nil && data == consentRecord:
		return consentAccepted
	case !errors.Is(err, os.ErrNotExist):
		return consentPending
	}
	switch data, err := readConsentRecord(c.legacy); {
	case err == nil && data == consentRecord:
		return consentAccepted
	case err != nil && !errors.Is(err, os.ErrNotExist):
		return consentPending
	default:
		return consentUndecided
	}
}

func syncConsentDir(path string) error {
	dir, err := os.Open(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}

func beginConsentUpdate(path string) error {
	if info, err := os.Lstat(path); err == nil && !info.Mode().IsRegular() {
		return errors.New("consent journal is not a regular file")
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE, 0600)
	if err != nil {
		return err
	}
	// An existing marker may be left over from a failed sync. A retry must
	// make it durable before replacing a previous decision.
	return errors.Join(file.Sync(), file.Close(), syncConsentDir(path))
}

func writeConsentRecord(path, contents string) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".provider-consent-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if _, err = file.WriteString(contents); err == nil {
		err = file.Sync()
	}
	if err = errors.Join(err, file.Close()); err != nil {
		return err
	}
	if err := os.Rename(file.Name(), path); err != nil {
		return err
	}
	return syncConsentDir(path)
}

func (c *providerConsent) allowed() bool { return c.demo || llm.MobileProviderConsent.Load() }

func (c *providerConsent) set(accepted bool) error {
	// Publish before unlocking, even on a failed withdrawal that blocks sends.
	wasAllowed := c.allowed()
	defer func() {
		if c.onChange != nil && wasAllowed != c.allowed() {
			c.onChange()
		}
	}()
	record, state := refusalRecord, consentRefused
	if accepted {
		switch c.state {
		case consentAccepted:
			return nil
		case consentPending:
			return errors.New("confirm withdrawal before accepting again")
		}
		record, state = consentRecord, consentAccepted
	} else {
		c.withdrawals++
	}
	llm.SetMobileProviderConsent(false)
	c.state = consentPending
	if err := beginConsentUpdate(c.pending); err != nil {
		// The journal and the decision live in different directories. A
		// refusal is safe to save on its own, but still report the failure.
		if !accepted {
			return errors.Join(err, writeConsentRecord(c.decision, refusalRecord))
		}
		return err
	}
	// Re-acceptance replaces the refusal in place. The pending marker still
	// wins if the rename is visible but the record was not verified or synced.
	if err := writeConsentRecord(c.decision, record); err != nil {
		return err
	}
	if written, err := readConsentRecord(c.decision); err != nil || written != record {
		return errors.Join(errors.New("cannot verify saved decision"), err)
	}
	// Retire legacy approval before declaring success. A downgrade or loss
	// of the new record must not resurrect the old permission.
	if !accepted {
		if err := os.Remove(c.legacy); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if err := syncConsentDir(c.legacy); err != nil {
			return err
		}
	}
	if err := os.Remove(c.pending); err != nil && (accepted || !errors.Is(err, os.ErrNotExist)) {
		return err
	}
	if err := syncConsentDir(c.pending); err != nil {
		if accepted {
			// The removal may be visible even when sync failed. Keep the
			// acceptance blocked on restart if either directory can be written.
			if keep := beginConsentUpdate(c.pending); keep != nil {
				return errors.Join(err, keep, writeConsentRecord(c.decision, refusalRecord))
			}
		}
		return err
	}
	c.state = state
	llm.SetMobileProviderConsent(accepted)
	return nil
}

func (c *providerConsent) serve(w http.ResponseWriter, r *http.Request) {
	var decision struct {
		Accepted *bool `json:"accepted"`
		Version  int   `json:"version"`
	}
	var before uint64
	if r.Method == http.MethodPut {
		// Never hold the decision lock while reading an untrusted body. A
		// withdrawal during that read supersedes this request's approval.
		c.mu.Lock()
		before = c.withdrawals
		c.mu.Unlock()
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256))
		d.DisallowUnknownFields()
		if c.demo || r.Header.Get("Content-Type") != "application/json" || d.Decode(&decision) != nil || d.Decode(new(any)) != io.EOF || decision.Accepted == nil || decision.Version != consentVersion {
			writeSettingsResult(w, 400, "Invalid consent decision")
			return
		}
	}
	status := http.StatusOK
	c.mu.Lock()
	if decision.Accepted != nil {
		if *decision.Accepted && before != c.withdrawals {
			status = http.StatusConflict
		} else if c.set(*decision.Accepted) != nil {
			status = http.StatusInternalServerError
		}
	}
	result := map[string]any{"accepted": c.allowed(), "version": consentVersion, "demo": c.demo, "state": c.state}
	c.mu.Unlock()
	writeSettingsJSON(w, status, result)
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
