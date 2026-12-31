//go:build android || mobilevaulttest

package llm

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/EvilFreelancer/coddy-agent/internal/mobilevault"
)

func TestMobileProviderVaultSession(t *testing.T) {
	if err := mobilevault.Init(nil); err != nil {
		t.Fatal(err)
	}
	defer mobilevault.Reset()
	const secret = "fake-provider-key"
	for _, tc := range []struct {
		name   string
		save   func(string) error
		load   func(string) (string, error)
		remove func(string) error
	}{
		{"neuraldeep", func(p string) error { return SaveNeuralDeepAuth(p, secret, "", "", "") }, LoadNeuralDeepKey, RemoveNeuralDeepAuth},
		{"opencode", func(p string) error { return SaveOpenCodeAuth(p, secret) }, LoadOpenCodeKey, RemoveOpenCodeAuth},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "nested", "auth.json")
			if err := tc.save(p); err != nil {
				t.Fatal(err)
			}
			requireNoProviderFile(t, p)
			if got, err := tc.load(p); err != nil || got != secret {
				t.Fatalf("credential did not round-trip: %v", err)
			}
			for range 2 {
				if err := tc.remove(p); err != nil {
					t.Fatal(err)
				}
			}
			if got, err := tc.load(p); err != nil || got != "" {
				t.Fatalf("credential not cleared: %v", err)
			}
		})
	}
}

func TestMobileProviderVaultTokenReplacement(t *testing.T) {
	if err := mobilevault.Init(nil); err != nil {
		t.Fatal(err)
	}
	defer mobilevault.Reset()
	const initial = "fake-initial-token"
	const rotated = "fake-rotated-token"
	t.Run("codex", func(t *testing.T) {
		p := filepath.Join(t.TempDir(), "auth.json")
		if err := SaveCodexAuthFile(p, []byte(`{"tokens":{"access_token":"`+initial+`"}}`)); err != nil {
			t.Fatal(err)
		}
		if !CodexLoginStored(p, false) {
			t.Fatal("Codex session credential not recognized")
		}
		s := newManagedCodexAuthSource(p, false, nil)
		cred, _, err := s.load()
		if err != nil || cred.Tokens.AccessToken != initial {
			t.Fatalf("initial load failed: %v", err)
		}
		cred.Tokens.AccessToken = rotated
		if err := s.save(p, cred); err != nil {
			t.Fatal(err)
		}
		cred, _, err = s.load()
		if err != nil || cred.Tokens.AccessToken != rotated {
			t.Fatalf("replacement not loaded: %v", err)
		}
		requireNoProviderFile(t, p)
		if err := RemoveCodexAuth(p); err != nil {
			t.Fatal(err)
		}
		if CodexLoginStored(p, false) {
			t.Fatal("Codex credential not cleared")
		}
	})
	t.Run("devin", func(t *testing.T) {
		p := filepath.Join(t.TempDir(), "auth.json")
		for _, token := range []string{initial, rotated} {
			if err := saveDevinAuth(p, devinAuthFile{SessionToken: token}); err != nil {
				t.Fatal(err)
			}
			got, err := loadDevinAuth(p)
			if err != nil || got == nil || got.SessionToken != token {
				t.Fatalf("load failed: %v", err)
			}
		}
		requireNoProviderFile(t, p)
		if err := RemoveDevinAuth(p); err != nil {
			t.Fatal(err)
		}
		if got, err := loadDevinAuth(p); err != nil || got != nil {
			t.Fatalf("credential not cleared: %v", err)
		}
	})
	t.Run("kimi", func(t *testing.T) {
		s := NewKimiCredentialStore(filepath.Join(privateKimiTestDir(t), "identity"))
		const region = "global"
		for i, token := range []string{initial, rotated} {
			attempt, err := s.BeginLogin(t.Context(), region)
			if err != nil {
				t.Fatal(err)
			}
			if err := s.CompleteLogin(t.Context(), region, attempt, KimiCredential{AccessToken: token, RefreshToken: "fake-refresh-token", ExpiresAt: time.Now().Add(time.Hour).Unix()}); err != nil {
				t.Fatal(err)
			}
			got, state, err := s.Load(region)
			if err != nil || state != KimiCredentialValid || got.AccessToken != token || got.Generation != uint64(i+1) {
				t.Fatalf("load failed (state %d): %v", state, err)
			}
		}
		requireNoProviderFile(t, s.CredentialPath(region))
		if err := s.Remove(region); err != nil {
			t.Fatal(err)
		}
		if _, state, err := s.Load(region); err != nil || state != KimiCredentialMissing {
			t.Fatalf("credential not cleared (state %d): %v", state, err)
		}
	})
}

func requireNoProviderFile(t *testing.T, p string) {
	t.Helper()
	if _, err := os.Stat(p); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("session credential reached disk: %v", err)
	}
}

func TestMobileProviderVaultPersistent(t *testing.T) {
	key := bytes.Repeat([]byte{7}, 32)
	if err := mobilevault.Init(key); err != nil {
		t.Fatal(err)
	}
	defer mobilevault.Reset()
	p := filepath.Join(t.TempDir(), "auth.json")
	const secret = "fake-persistent-key"
	if err := SaveOpenCodeAuth(p, secret); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte(secret)) {
		t.Fatal("plaintext credential on disk")
	}
	info, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("credential permissions: %o", info.Mode().Perm())
	}
	mobilevault.Reset()
	if err := mobilevault.Init(key); err != nil {
		t.Fatal(err)
	}
	if got, err := LoadOpenCodeKey(p); err != nil || got != secret {
		t.Fatalf("credential did not survive reinitialization: %v", err)
	}
	if err := RemoveOpenCodeAuth(p); err != nil {
		t.Fatal(err)
	}
	requireNoProviderFile(t, p)
}
