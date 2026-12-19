package main

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"sync"

	"github.com/EvilFreelancer/coddy-agent/internal/config"
)

const (
	settingsFilename = "mobile-settings.enc"
	settingsEnvelope = "coddy-mobile-settings-v1\x00"
	settingsLimit    = 1 << 20
)

// settingsDocument keeps the stock wire DTO fields without accepting desktop
// settings that can run commands, load files or change the runtime policy.
type settingsDocument struct {
	Providers []config.ProviderJSON `json:"providers"`
	Models    []config.ModelJSON    `json:"models"`
	Agent     config.AgentJSON      `json:"agent"`
	Revision  string                `json:"revision,omitempty"`
}

func (d settingsDocument) runtime(paths config.Paths) *config.Config {
	cfg := config.JSONDTOToConfig(&config.ConfigJSON{
		Providers: d.Providers, Models: d.Models, Agent: d.Agent,
	}, paths)
	cfg.Agent.ApplyDefaults()
	for i := range cfg.Providers {
		// Usage collectors can send the key to a separate account endpoint.
		cfg.Providers[i].Proxy = "none"
		var usagePanel bool
		cfg.Providers[i].UsageLimitsPanel = &usagePanel
	}
	return cfg
}

type settings struct {
	paths config.Paths
	file  string
	aead  cipher.AEAD
	demo  bool

	writes sync.Mutex // persist and apply publications in PUT order
	mu     sync.RWMutex
	doc    settingsDocument // immutable after publication
	stored bool
}

func loadSettings(paths config.Paths, key []byte, demo bool) (*settings, error) {
	s := &settings{paths: paths, demo: demo}
	if demo {
		cfg, err := config.ParseConfigYAML([]byte(demoConfig), paths)
		if err != nil {
			return nil, err
		}
		dto := config.ConfigToJSONDTO(cfg)
		s.doc = settingsDocument{Providers: dto.Providers, Models: dto.Models, Agent: dto.Agent}
		return s, nil
	}
	if len(key) != 32 {
		return nil, errors.New("mobile settings require a 32-byte storage key")
	}
	if !filepath.IsAbs(paths.Home) {
		return nil, errors.New("invalid mobile settings directory")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	// The AEAD generates and prefixes a fresh random nonce for every save.
	s.aead, err = cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, err
	}
	s.file = filepath.Join(paths.Home, settingsFilename)
	s.doc = settingsDocument{Providers: []config.ProviderJSON{}, Models: []config.ModelJSON{}, Revision: "initial"}
	f, err := os.Open(s.file)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	sealed, err := io.ReadAll(io.LimitReader(f, settingsLimit+1))
	closeErr := f.Close()
	if err != nil || closeErr != nil {
		return nil, errors.Join(err, closeErr)
	}
	prefix := []byte(settingsEnvelope)
	if len(sealed) > settingsLimit || !bytes.HasPrefix(sealed, prefix) {
		return nil, errors.New("invalid mobile settings envelope")
	}
	sealed = sealed[len(prefix):]
	plain, err := s.aead.Open(nil, nil, sealed, prefix)
	if err != nil {
		return nil, errors.New("mobile settings could not be decrypted")
	}
	defer clear(plain)
	doc, err := decodeSettings(bytes.NewReader(plain))
	if err != nil {
		return nil, err
	}
	if err := doc.validate(paths, settingsDocument{}); err != nil {
		return nil, err
	}
	doc.Revision = settingsRevision(sealed)
	s.doc, s.stored = doc, true
	return s, nil
}

func (s *settings) snapshot() (settingsDocument, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.doc, s.stored
}

// config returns a new config for each consumer. Runtime-only policy and
// edits to the returned config are never written back into the settings.
func (s *settings) config() *config.Config {
	doc, _ := s.snapshot()
	return doc.runtime(s.paths)
}

func (s *settings) serve(w http.ResponseWriter, r *http.Request, apply func(*config.Config)) {
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/coddy/config/schema":
		writeSettingsJSON(w, http.StatusOK, mobileSettingsSchema())
	case r.Method == http.MethodGet:
		doc, _ := s.snapshot()
		doc.Providers = append([]config.ProviderJSON{}, doc.Providers...)
		for i := range doc.Providers {
			if doc.Providers[i].APIKey != "" {
				doc.Providers[i].APIKey = config.RedactedValue
			}
		}
		if doc.Models == nil {
			doc.Models = []config.ModelJSON{}
		}
		if doc.Agent.MaxTurns == nil {
			maxTurns := config.AgentDefaultMaxTurns
			doc.Agent.MaxTurns = &maxTurns
		}
		writeSettingsJSON(w, http.StatusOK, doc)
	case r.Method == http.MethodPut || r.Method == http.MethodPost && r.URL.Path == "/coddy/config/validate":
		if s.demo {
			writeSettingsResult(w, http.StatusForbidden, "Demo settings are read-only")
			return
		}
		doc, err := decodeSettings(http.MaxBytesReader(w, r.Body, settingsLimit))
		if err != nil {
			writeSettingsResult(w, http.StatusBadRequest, err.Error())
			return
		}
		s.writes.Lock()
		defer s.writes.Unlock()
		old, _ := s.snapshot()
		if doc.Revision != "" && doc.Revision != old.Revision {
			writeSettingsResult(w, http.StatusConflict, "Settings changed; reload them before saving")
			return
		}
		if err := doc.validate(s.paths, old); err != nil {
			writeSettingsResult(w, http.StatusBadRequest, err.Error())
			return
		}
		if r.Method == http.MethodPut {
			revision, err := s.persist(doc)
			if err != nil {
				slog.Error("saving mobile settings", "error", err)
				writeSettingsResult(w, http.StatusInternalServerError, "Unable to save settings")
				return
			}
			doc.Revision = revision
			s.mu.Lock()
			s.doc, s.stored = doc, true
			s.mu.Unlock()
			if apply != nil {
				apply(doc.runtime(s.paths))
			}
		}
		writeSettingsResult(w, http.StatusOK, "")
	default:
		w.Header().Set("Allow", "GET, PUT")
		writeSettingsResult(w, http.StatusMethodNotAllowed, "Method not allowed")
	}
}

func (s *settings) onboarding(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		writeSettingsResult(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	doc, stored := s.snapshot()
	cfg := doc.runtime(s.paths)
	model := cfg.FindChatModel(cfg.Agent.Model)
	if model == nil {
		model = cfg.FindChatModel(cfg.FirstModelID())
	}
	ready := false
	if model != nil {
		p := cfg.FindProvider(model.ProviderName())
		ready = p != nil && p.APIKey != ""
	}
	missing := make([]string, 0)
	for _, p := range doc.Providers {
		if p.APIKey == "" {
			missing = append(missing, p.Name)
		}
	}
	writeSettingsJSON(w, http.StatusOK, struct {
		FirstRun            bool     `json:"first_run"`
		HasConfig           bool     `json:"has_config"`
		HasProviders        bool     `json:"has_providers"`
		HasModels           bool     `json:"has_models"`
		HasAgentModel       bool     `json:"has_agent_model"`
		HasAgentCredentials bool     `json:"has_agent_credentials"`
		MissingAPIKeys      []string `json:"missing_api_keys"`
	}{
		FirstRun: !stored && !s.demo, HasConfig: stored || s.demo, HasProviders: len(doc.Providers) > 0,
		HasModels: len(cfg.ChatModels()) > 0, HasAgentModel: model != nil, HasAgentCredentials: ready,
		MissingAPIKeys: missing,
	})
}

func decodeSettings(r io.Reader) (settingsDocument, error) {
	d := json.NewDecoder(r)
	d.DisallowUnknownFields()
	var dto *config.ConfigJSON
	if d.Decode(&dto) != nil || dto == nil || d.Decode(&struct{}{}) != io.EOF {
		return settingsDocument{}, errors.New("Invalid or unsupported mobile settings document")
	}
	doc := settingsDocument{Providers: dto.Providers, Models: dto.Models, Agent: dto.Agent, Revision: dto.Revision}
	// An ordinary ConfigJSON marshals some empty structs even with omitempty.
	// Tolerate those zero values but never let desktop sections reach runtime.
	dto.Providers, dto.Models, dto.Agent, dto.Revision = nil, nil, config.AgentJSON{}, ""
	if !reflect.DeepEqual(*dto, config.ConfigJSON{}) {
		return settingsDocument{}, errors.New("Only providers, models and agent settings can be changed on mobile")
	}
	return doc, nil
}

func mobileSettingsSchema() map[string]any {
	schema := config.UISchemaMap()
	keepSettingsProperties(schema, "providers", "models", "agent")
	sections := schema["properties"].(map[string]any)
	provider := sections["providers"].(map[string]any)["items"].(map[string]any)
	keepSettingsProperties(provider, "name", "type", "api_base", "api_key", "timeout_ms")
	properties := provider["properties"].(map[string]any)
	properties["type"].(map[string]any)["enum"] = []string{"openai", "anthropic", "neuraldeep", "opencode"}
	properties["api_base"].(map[string]any)["description"] = "Only official HTTPS endpoints for the selected provider are allowed."
	key := properties["api_key"].(map[string]any)
	delete(key, "x-coddy-provider-api-key-env-placeholder")
	key["description"] = "Enter a literal API key. <redacted> keeps the saved key for this provider and endpoint."
	model := sections["models"].(map[string]any)["items"].(map[string]any)
	keepSettingsProperties(model, "model", "max_tokens", "temperature", "max_context_tokens", "multimodal", "image_generation", "stream", "reasoning_levels", "reasoning_default", "allow_reasoning_off", "responses")
	return schema
}

func keepSettingsProperties(schema map[string]any, names ...string) {
	all := schema["properties"].(map[string]any)
	kept := make(map[string]any, len(names))
	for _, name := range names {
		kept[name] = all[name]
	}
	schema["properties"] = kept
	schema["x-coddy-property-order"] = names
}

// Each adapter has a small list of exact endpoints rather than trusting an
// arbitrary HTTPS origin, a redirect URL, or credentials from the environment.
func settingsProviderEndpoint(typ, base string) (string, bool) {
	var allowed []string
	switch typ {
	case "openai":
		allowed = []string{"https://api.openai.com/v1"}
	case "anthropic":
		allowed = []string{"https://api.anthropic.com"}
	case "neuraldeep":
		allowed = []string{"https://api.neuraldeep.ru/v1", "https://api.neuraldeep.tech/v1"}
	case "opencode":
		allowed = []string{"https://opencode.ai/inference/go/v1", "https://opencode.ai/inference/v1"}
	default:
		return "", false
	}
	if base == "" {
		return allowed[0], true
	}
	for _, endpoint := range allowed {
		if base == endpoint || base == endpoint+"/" {
			return endpoint, true
		}
	}
	return "", false
}

var (
	settingsAPIKey  = regexp.MustCompile(`^[!-#%-~]+$`) // printable ASCII, except $ (environment placeholders)
	settingsModelID = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._:/-]{0,255}$`)
)

type settingsPin struct{ typ, endpoint string }

func (d *settingsDocument) validate(paths config.Paths, old settingsDocument) error {
	previous := make(map[string]config.ProviderJSON, len(old.Providers))
	pins := make(map[string]settingsPin, len(old.Providers)+len(d.Providers))
	for _, p := range old.Providers {
		previous[p.Name] = p
		pins[p.APIKey] = settingsPin{p.Type, p.APIBase}
	}
	for i := range d.Providers {
		p := &d.Providers[i]
		if p.APIKeyCommand != "" || p.ACP != nil || p.Mode != "" || p.Region != "" || p.KimiIdentity != "" || p.UserAgent != "" ||
			p.Proxy != "" && p.Proxy != "none" || p.UsageLimitsPanel != nil && *p.UsageLimitsPanel {
			return errors.New("Unsupported mobile provider settings; only direct API-key connections are allowed")
		}
		if p.TimeoutMS < 0 || p.TimeoutMS > 86_400_000 {
			return errors.New("Provider timeout is out of range")
		}
		p.Name, p.Type = strings.TrimSpace(p.Name), strings.TrimSpace(p.Type)
		endpoint, ok := settingsProviderEndpoint(p.Type, strings.TrimSpace(p.APIBase))
		if !ok {
			return errors.New("Provider type or HTTPS endpoint is not supported on mobile")
		}
		// These two upstream adapters otherwise let a process-wide override win
		// over api_base. Reject it if it would change the selected endpoint.
		var override string
		switch p.Type {
		case "neuraldeep":
			override = os.Getenv("CODDY_NEURALDEEP_BASE_URL")
		case "opencode":
			override = os.Getenv("CODDY_OPENCODE_BASE_URL")
		}
		if override = strings.TrimSpace(override); override != "" && strings.TrimRight(override, "/") != endpoint {
			return errors.New("A process endpoint override conflicts with the selected mobile provider endpoint")
		}
		p.APIBase = endpoint
		pin := settingsPin{p.Type, endpoint}
		p.APIKey = strings.TrimSpace(p.APIKey)
		if p.APIKey == config.RedactedValue {
			stored := previous[p.Name]
			if stored.APIKey == "" || (settingsPin{stored.Type, stored.APIBase}) != pin {
				return errors.New("Enter a new API key for this provider and endpoint")
			}
			p.APIKey = stored.APIKey
		}
		if p.APIKey == config.RedactedValue || len(p.APIKey) > 4096 || !settingsAPIKey.MatchString(p.APIKey) {
			return errors.New("A literal API key is required for every mobile provider")
		}
		if prior, exists := pins[p.APIKey]; exists && prior != pin {
			return errors.New("An API key cannot be reused at another endpoint")
		}
		pins[p.APIKey] = pin
	}
	for i := range d.Models {
		m := &d.Models[i]
		if m.KimiMetadata != nil || m.Decisions != nil || m.Toolset != "" {
			return errors.New("Unsupported mobile model settings")
		}
		m.Model = strings.TrimSpace(m.Model)
		_, modelID, err := config.SplitModelRef(m.Model)
		if err != nil || !settingsModelID.MatchString(modelID) || strings.Contains(modelID, "//") {
			return errors.New("Invalid model ID")
		}
		for _, part := range strings.Split(modelID, "/") {
			if part == "." || part == ".." || part == "" {
				return errors.New("Invalid model ID")
			}
		}
		if m.MaxTokens < 0 || m.MaxTokens > 10_000_000 || m.MaxContextTokens < 0 || m.MaxContextTokens > 10_000_000 || m.Temperature < 0 || m.Temperature > 2 {
			return errors.New("Model token limits or temperature out of range")
		}
	}
	d.Agent.Model = strings.TrimSpace(d.Agent.Model)
	cfg := d.runtime(paths)
	if err := cfg.Agent.Validate(); err != nil {
		return errors.New("Invalid agent settings")
	}
	for _, ms := range []*int{&d.Agent.LLMRetryBaseMS, &d.Agent.LLMMinIntervalMS, d.Agent.LLMFirstTokenTimeoutMS, d.Agent.LLMStreamIdleTimeoutMS, d.Agent.WaitForLimitResetMaxMS} {
		if ms != nil && *ms > 86_400_000 {
			return errors.New("Agent duration is out of range")
		}
	}
	if err := cfg.ValidateModelsProvidersAndAgent(); err != nil {
		return errors.New("Invalid provider or model configuration")
	}
	if cfg.Agent.Model != "" && cfg.FindChatModel(cfg.Agent.Model) == nil {
		return errors.New("The default agent model must be a configured chat model")
	}
	return nil
}

// The revision is the public random nonce, not a hash of the plaintext or key.
func settingsRevision(sealed []byte) string { return hex.EncodeToString(sealed[:12]) }

func (s *settings) persist(doc settingsDocument) (string, error) {
	doc.Revision = ""
	plain, err := json.Marshal(doc)
	if err != nil {
		return "", err
	}
	defer clear(plain)
	prefix := []byte(settingsEnvelope)
	if len(plain)+len(prefix)+s.aead.Overhead() > settingsLimit {
		return "", errors.New("mobile settings are too large")
	}
	sealed := s.aead.Seal(prefix, nil, plain, prefix)
	if err := os.MkdirAll(s.paths.Home, 0700); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(s.paths.Home, ".mobile-settings-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(sealed)
	if err == nil {
		err = f.Sync()
	}
	if err := errors.Join(err, f.Close()); err != nil {
		return "", err
	}
	if err := os.Rename(f.Name(), s.file); err != nil {
		return "", err
	}
	return settingsRevision(sealed[len(prefix):]), nil
}

func writeSettingsResult(w http.ResponseWriter, status int, message string) {
	writeSettingsJSON(w, status, struct {
		OK    bool   `json:"ok"`
		Error string `json:"error,omitempty"`
	}{status == http.StatusOK, message})
}

func writeSettingsJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		slog.Warn("writing mobile settings response", "error", err)
	}
}
