package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/EvilFreelancer/coddy-agent/internal/config"
)

const mobileTestSecret = "mobile-test-provider-key"

func mobileSettingsPaths(t *testing.T) config.Paths {
	t.Helper()
	home := t.TempDir()
	return config.Paths{Home: home, CWD: home, ConfigPath: filepath.Join(home, "config.yaml")}
}

func mobileSettingsRequest(t *testing.T, s *settings, method, path, body string, status int, apply func(*config.Config)) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if path == "/coddy/onboarding/status" {
		s.onboarding(w, r)
	} else {
		s.serve(w, r, apply)
	}
	if w.Code != status || w.Header().Get("Cache-Control") != "no-store" || strings.Contains(w.Body.String(), mobileTestSecret) {
		t.Fatalf("%s %s: got %d, want %d (response must not contain credentials)", method, path, w.Code, status)
	}
	return w
}

func mobileSettingsDoc(t *testing.T, s *settings) *config.ConfigJSON {
	t.Helper()
	w := mobileSettingsRequest(t, s, http.MethodGet, "/coddy/config", "", 200, nil)
	var doc config.ConfigJSON
	if err := json.Unmarshal(w.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	return &doc
}

func mobileSettingsStatus(t *testing.T, s *settings, ready bool) {
	t.Helper()
	w := mobileSettingsRequest(t, s, http.MethodGet, "/coddy/onboarding/status", "", 200, nil)
	var dto struct {
		FirstRun            bool     `json:"first_run"`
		HasConfig           bool     `json:"has_config"`
		HasProviders        bool     `json:"has_providers"`
		HasModels           bool     `json:"has_models"`
		HasAgentModel       bool     `json:"has_agent_model"`
		HasAgentCredentials bool     `json:"has_agent_credentials"`
		MissingAPIKeys      []string `json:"missing_api_keys"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &dto); err != nil {
		t.Fatal(err)
	}
	flags := map[string]bool{"has_config": dto.HasConfig, "has_providers": dto.HasProviders, "has_models": dto.HasModels, "has_agent_model": dto.HasAgentModel, "has_agent_credentials": dto.HasAgentCredentials, "not first_run": !dto.FirstRun}
	for name, value := range flags {
		if value != ready {
			t.Errorf("%s = %v, want %v", name, value, ready)
		}
	}
	if dto.MissingAPIKeys == nil || len(dto.MissingAPIKeys) != 0 {
		t.Fatalf("unexpected missing_api_keys: %#v", dto.MissingAPIKeys)
	}
}

func TestMobileSettingsFirstRunAndRestart(t *testing.T) {
	paths := mobileSettingsPaths(t)
	key := bytes.Repeat([]byte{7}, 32)
	t.Setenv("OPENAI_API_KEY", "must-not-be-imported")
	s, err := loadSettings(paths, key, false)
	if err != nil {
		t.Fatal(err)
	}
	mobileSettingsStatus(t, s, false)
	initial := mobileSettingsDoc(t, s)
	if len(s.config().Providers) != 0 || len(initial.Providers) != 0 || initial.Agent.MaxTurns == nil {
		t.Fatal("fresh settings inherited credentials or lack agent defaults")
	}

	body := `{"revision":"` + initial.Revision + `","providers":[{"name":"nd","type":"neuraldeep","api_key":"` + mobileTestSecret + `"}],"models":[{"model":"nd/test-model","max_tokens":8000,"temperature":0.3,"stream":false}],"agent":{"model":"nd/test-model","max_turns":15}}`
	calls := 0
	apply := func(cfg *config.Config) {
		calls++
		p := cfg.FindProvider("nd")
		if p == nil || p.APIKey != mobileTestSecret || p.Proxy != "none" || p.APIBase != "https://api.neuraldeep.ru/v1" || p.EffectiveUsageLimitsPanel() {
			t.Fatal("runtime provider is not correctly scoped")
		}
		p.APIKey = "callback-mutated"
	}
	mobileSettingsRequest(t, s, http.MethodPost, "/coddy/config/validate", body, 200, apply)
	if _, err := os.Stat(filepath.Join(paths.Home, settingsFilename)); calls != 0 || !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("validation unexpectedly saved or applied: %v", err)
	}
	mobileSettingsRequest(t, s, http.MethodPut, "/coddy/config", body, 200, apply)
	mobileSettingsRequest(t, s, http.MethodPut, "/coddy/config", body, 409, apply)
	if calls != 1 || s.config().FindProvider("nd").APIKey != mobileTestSecret {
		t.Fatal("successful PUT did not isolate the live config")
	}
	mobileSettingsStatus(t, s, true)
	doc := mobileSettingsDoc(t, s)
	if len(doc.Providers) != 1 || doc.Providers[0].APIKey != config.RedactedValue || doc.Agent.MaxTurns == nil || *doc.Agent.MaxTurns != 15 || doc.Models[0].Stream == nil || *doc.Models[0].Stream {
		t.Fatal("GET did not return a redacted stock DTO")
	}

	file := filepath.Join(paths.Home, settingsFilename)
	before, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	doc.Agent.MaxTurns = new(int)
	save, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	mobileSettingsRequest(t, s, http.MethodPut, "/coddy/config", string(save), 200, apply)
	after, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(paths.Home)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(before, after) || bytes.Contains(after, []byte(mobileTestSecret)) || bytes.Contains(after, []byte("test-model")) || len(entries) != 1 || entries[0].Name() != settingsFilename {
		t.Fatal("settings were not persisted as one encrypted file")
	}
	if info, err := os.Stat(file); err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("settings file permissions are not private")
	}
	reloaded, err := loadSettings(paths, key, false)
	if err != nil {
		t.Fatal(err)
	}
	mobileSettingsStatus(t, reloaded, true)
	cfg := reloaded.config()
	if cfg.FindProvider("nd").APIKey != mobileTestSecret || cfg.Agent.MaxTurns != 0 || cfg.FindChatModel("nd/test-model").EffectiveStream() {
		t.Fatal("settings did not survive restart")
	}
	if _, err := loadSettings(paths, bytes.Repeat([]byte{1}, 32), false); err == nil {
		t.Fatal("wrong native key reopened settings")
	}
	after[len(after)-1] ^= 1
	if err := os.WriteFile(file, after, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadSettings(paths, key, false); err == nil {
		t.Fatal("modified ciphertext reopened settings")
	}
}

func TestMobileSettingsRejectsUnsafeInputAndKeyRebinding(t *testing.T) {
	s, err := loadSettings(mobileSettingsPaths(t), make([]byte, 32), false)
	if err != nil {
		t.Fatal(err)
	}
	put := func(body string, status int) {
		t.Helper()
		mobileSettingsRequest(t, s, http.MethodPut, "/coddy/config", body, status, nil)
	}
	put(`{"providers":[{"name":"nd","type":"neuraldeep","api_key":"`+mobileTestSecret+`"}]}`, 200)
	for _, body := range []string{
		`{"providers":[{"name":"nd","type":"neuraldeep","api_base":"https://api.neuraldeep.tech/v1","api_key":"<redacted>"}]}`,
		`{"providers":[{"name":"other","type":"neuraldeep","api_base":"https://api.neuraldeep.tech/v1","api_key":"` + mobileTestSecret + `"}]}`,
		`{"providers":[{"name":"other","type":"neuraldeep","api_key":"<redacted>"}]}`,
		`{"providers":[{"name":"nd","type":"openai","api_key":"<redacted>"}]}`,
		`{"providers":[{"name":"nd","type":"neuraldeep"}]}`,
		`{"providers":[{"name":"nd","type":"neuraldeep","api_key_command":"echo key","api_key":"literal"}]}`,
		`{"providers":[{"name":"nd","type":"neuraldeep","proxy":"https://example.test","api_key":"literal"}]}`,
		`{"providers":[{"name":"nd","type":"neuraldeep","api_key":"${ND_API_KEY}"}]}`,
		`{"providers":[{"name":"nd","type":"neuraldeep","api_base":"http://api.neuraldeep.ru/v1","api_key":"literal"}]}`,
		`{"providers":[{"name":"nd","type":"neuraldeep","api_base":"https://api.neuraldeep.ru@evil.test/v1","api_key":"literal"}]}`,
		`{"providers":[{"name":"nd","type":"neuraldeep","api_base":"https://api.neuraldeep.ru/v1?a=b","api_key":"literal"}]}`,
		`{"providers":[{"name":"nd","type":"neuraldeep","usage_limits_panel":true,"api_key":"literal"}]}`,
		`{"providers":[{"name":"host","type":"acp","acp":{"command":"sh"},"api_key":"literal"}]}`,
		`{"models":[{"model":"nd/test","toolset":"unrestricted"}]}`,
		`{"models":[{"model":"nd/test","decisions":{"enable":true}}]}`,
		`{"agent":{"model":"not-configured/model"}}`,
		`{"agent":{"max_turns":-1}}`,
		`{"agent":{"command":"sh"}}`,
		`{"hooks":{"pre_tool_use":[{"command":"sh"}]}}`,
		`{"toolsets":[{"name":"unsafe","tools":["run_command"]}]}`,
		`null`, `{} {}`,
	} {
		put(body, 400)
	}
	if s.config().FindProvider("nd").APIKey != mobileTestSecret {
		t.Fatal("rejected updates changed the settings")
	}
	put(`{"providers":[{"name":"nd","type":"neuraldeep","api_base":"https://api.neuraldeep.tech/v1","api_key":"replacement"}]}`, 200)
	if p := s.config().FindProvider("nd"); p.APIKey != "replacement" || p.APIBase != "https://api.neuraldeep.tech/v1" {
		t.Fatal("a fresh key did not allow changing to another allowlisted endpoint")
	}
}

func TestMobileSettingsDemoIsInMemoryOnly(t *testing.T) {
	paths := mobileSettingsPaths(t)
	if _, err := loadSettings(paths, nil, false); err == nil {
		t.Fatal("normal mode accepted a missing storage key")
	}
	s, err := loadSettings(paths, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	mobileSettingsStatus(t, s, true)
	if cfg := s.config(); cfg.Agent.Model != "localdemo/offline-demo" || cfg.FindProvider("localdemo") == nil {
		t.Fatal("demo configuration not loaded")
	}
	if got := mobileSettingsDoc(t, s).Providers[0].APIKey; got != config.RedactedValue {
		t.Fatal("demo credential was not redacted")
	}
	mobileSettingsRequest(t, s, http.MethodPut, "/coddy/config", "{}", 403, nil)
	if entries, err := os.ReadDir(paths.Home); err != nil || len(entries) != 0 {
		t.Fatalf("demo wrote files: %v", err)
	}
}

func TestMobileSettingsSchemaAndEndpointOverride(t *testing.T) {
	s, err := loadSettings(mobileSettingsPaths(t), make([]byte, 32), false)
	if err != nil {
		t.Fatal(err)
	}
	w := mobileSettingsRequest(t, s, http.MethodGet, "/coddy/config/schema", "", 200, nil)
	var schema struct {
		Properties map[string]json.RawMessage `json:"properties"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &schema); err != nil {
		t.Fatal(err)
	}
	if len(schema.Properties) != 3 || schema.Properties["agent"] == nil || schema.Properties["models"] == nil || schema.Properties["providers"] == nil || bytes.Contains(schema.Properties["providers"], []byte("api_key_command")) {
		t.Fatal("schema does not exclusively expose mobile settings")
	}
	t.Setenv("CODDY_NEURALDEEP_BASE_URL", "https://example.test")
	mobileSettingsRequest(t, s, http.MethodPut, "/coddy/config", `{"providers":[{"name":"nd","type":"neuraldeep","api_key":"`+mobileTestSecret+`"}]}`, 400, nil)
}
