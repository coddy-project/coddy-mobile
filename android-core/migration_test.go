package main

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/EvilFreelancer/coddy-agent/internal/config"
)

func TestMigrateMobileSettings(t *testing.T) {
	t.Setenv("CODDY_NEURALDEEP_BASE_URL", "")
	home, project := t.TempDir(), t.TempDir()
	key := bytes.Repeat([]byte{1}, 32)
	const secret = "sk-migration-test"
	const model = "personal/example/model"
	legacy := writeLegacyMobileSettings(t, home, key, map[string]any{
		"providers":  []map[string]any{{"name": "personal", "type": "neuraldeep", "api_base": "https://api.neuraldeep.tech/v1", "api_key": secret, "timeout_ms": 1234}},
		"models":     []map[string]any{{"model": model, "max_tokens": 5678, "temperature": 0.25, "stream": false, "reasoning_levels": []string{}}},
		"agent":      map[string]any{"model": model, "llm_retry_base_ms": 123, "llm_retry_max": 0},
		"revision":   "legacy-revision",
		"httpserver": map[string]any{},
	})

	if err := migrateMobileSettings(home, project, key); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(home, "config.yaml")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("config permissions = %o, want 0600", info.Mode().Perm())
	}
	cfg, err := config.LoadWithPaths(config.Paths{Home: home, CWD: project, ConfigPath: path})
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Providers) != 1 || len(cfg.Models) != 1 {
		t.Fatal("expected one provider and one model")
	}
	p, m := cfg.Providers[0], cfg.Models[0]
	if p.APIKey != secret || p.APIBase != "https://api.neuraldeep.tech/v1" || p.TimeoutMS != 1234 || p.Proxy != "none" || p.UsageLimitsPanel == nil || *p.UsageLimitsPanel {
		t.Fatal("provider credentials, selected endpoint, or connection policy changed")
	}
	if m.Model != model || m.MaxTokens != 5678 || m.Temperature != 0.25 || m.Stream == nil || *m.Stream ||
		m.ReasoningLevels == nil || len(*m.ReasoningLevels) != 0 || cfg.Agent.Model != model ||
		cfg.Agent.LLMRetryBaseMS != 123 || cfg.Agent.LLMRetryMax == nil || *cfg.Agent.LLMRetryMax != 0 {
		t.Fatal("model or agent settings changed")
	}
	assertMobileMigrationFile(t, filepath.Join(home, "mobile-settings.enc"), legacy)
	stock := []byte("# edited after migration\n")
	if err := os.WriteFile(path, stock, 0600); err != nil {
		t.Fatal(err)
	}
	if err := migrateMobileSettings(home, project, nil); err != nil {
		t.Fatalf("rerunning with existing config: %v", err)
	}
	assertMobileMigrationFile(t, path, stock)
	assertMobileMigrationFile(t, filepath.Join(home, "mobile-settings.enc"), legacy)
}

func TestMigrateMobileSettingsLeavesFilesAlone(t *testing.T) {
	key := bytes.Repeat([]byte{1}, 32)
	for _, tc := range []struct {
		name    string
		key     []byte
		doc     any
		wantErr bool
	}{
		{name: "first run without legacy settings"},
		{name: "short key", key: key[:16], doc: map[string]any{}, wantErr: true},
		{name: "wrong key", key: bytes.Repeat([]byte{2}, 32), doc: map[string]any{}, wantErr: true},
		{name: "unsupported desktop settings", key: key, doc: map[string]any{"httpserver": map[string]any{"enable": true}}, wantErr: true},
		{name: "untrusted provider endpoint", key: key, doc: map[string]any{"providers": []map[string]any{{"name": "personal", "type": "openai", "api_key": "sk-migration-test", "api_base": "https://example.test/v1"}}}, wantErr: true},
		{name: "unsafe provider", key: key, doc: map[string]any{"providers": []map[string]any{{"name": "personal", "type": "openai", "api_key_command": "secret-reader"}}}, wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			var legacy []byte
			if tc.doc != nil {
				legacy = writeLegacyMobileSettings(t, home, key, tc.doc)
			}
			if err := migrateMobileSettings(home, t.TempDir(), tc.key); (err != nil) != tc.wantErr {
				t.Fatalf("migration error = %v, want error %v", err, tc.wantErr)
			}
			if _, err := os.Lstat(filepath.Join(home, "config.yaml")); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("config.yaml exists or could not be inspected: %v", err)
			}
			if legacy != nil {
				assertMobileMigrationFile(t, filepath.Join(home, "mobile-settings.enc"), legacy)
			}
		})
	}
}

func TestMigrateMobileSettingsDoesNotFollowExistingConfigLink(t *testing.T) {
	home, project := t.TempDir(), t.TempDir()
	key := bytes.Repeat([]byte{1}, 32)
	writeLegacyMobileSettings(t, home, key, map[string]any{})
	path, target := filepath.Join(home, "config.yaml"), filepath.Join(project, "missing.yaml")
	if err := os.Symlink(target, path); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if err := migrateMobileSettings(home, project, key); err != nil {
		t.Fatal(err)
	}
	if got, err := os.Readlink(path); err != nil || got != target {
		t.Fatalf("destination link changed: %q, %v", got, err)
	}
	if _, err := os.Stat(target); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("link target exists or could not be inspected: %v", err)
	}
}

func TestMigrateMobileSettingsPublishKeepsConcurrentConfig(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, "config.yaml")
	stock := []byte("# stock config published after migration checked the path\n")
	if err := os.WriteFile(path, stock, 0600); err != nil {
		t.Fatal(err)
	}
	if err := publishMobileMigrationConfig(path, []byte("# migrated settings\n")); err != nil {
		t.Fatal(err)
	}
	assertMobileMigrationFile(t, path, stock)
	entries, err := os.ReadDir(home)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatal("migration left a staging file")
	}
}

func writeLegacyMobileSettings(t *testing.T, home string, key []byte, doc any) []byte {
	t.Helper()
	plain, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	gcm, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		t.Fatal(err)
	}
	prefix := []byte("coddy-mobile-settings-v1\x00")
	sealed := gcm.Seal(bytes.Clone(prefix), nil, plain, prefix)
	if err := os.WriteFile(filepath.Join(home, "mobile-settings.enc"), sealed, 0600); err != nil {
		t.Fatal(err)
	}
	return sealed
}

func assertMobileMigrationFile(t *testing.T, path string, want []byte) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("contents of %s changed", filepath.Base(path))
	}
}
