package main

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"

	"github.com/EvilFreelancer/coddy-agent/internal/config"
)

const (
	mobileMigrationEnvelope = "coddy-mobile-settings-v1\x00"
	mobileMigrationLimit    = 1 << 20
)

// migrateMobileSettings leaves the original encrypted settings untouched. A
// stock config, including one created concurrently, always takes precedence.
func migrateMobileSettings(home, project string, key []byte) error {
	if !filepath.IsAbs(home) {
		return errors.New("mobile settings migration requires an absolute home directory")
	}
	paths := config.Paths{Home: home, CWD: project, ConfigPath: filepath.Join(home, "config.yaml")}
	if _, err := os.Lstat(paths.ConfigPath); err == nil {
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("inspect stock config before migration: %w", err)
	}

	legacy := filepath.Join(home, "mobile-settings.enc")
	info, err := os.Lstat(legacy)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("inspect legacy mobile settings: %w", err)
	}
	if !info.Mode().IsRegular() || info.Size() > mobileMigrationLimit {
		return errors.New("invalid legacy mobile settings file")
	}
	if len(key) != 32 {
		return errors.New("mobile settings migration requires a 32-byte storage key")
	}
	f, err := os.Open(legacy)
	if err != nil {
		return fmt.Errorf("open legacy mobile settings: %w", err)
	}
	sealed, err := io.ReadAll(io.LimitReader(f, mobileMigrationLimit+1))
	if err := errors.Join(err, f.Close()); err != nil {
		return fmt.Errorf("read legacy mobile settings: %w", err)
	}
	prefix := []byte(mobileMigrationEnvelope)
	if len(sealed) > mobileMigrationLimit || !bytes.HasPrefix(sealed, prefix) {
		return errors.New("invalid legacy mobile settings envelope")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return err
	}
	gcm, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return err
	}
	plain, err := gcm.Open(nil, nil, sealed[len(prefix):], prefix)
	if err != nil {
		return errors.New("legacy mobile settings could not be decrypted")
	}
	defer clear(plain)

	cfg, err := decodeMobileMigrationConfig(plain, paths)
	if err != nil {
		return err
	}
	data, err := config.MarshalConfigYAML(cfg)
	if err != nil {
		return errors.New("legacy mobile settings could not be serialized as stock config")
	}
	defer clear(data)
	return publishMobileMigrationConfig(paths.ConfigPath, data)
}

func decodeMobileMigrationConfig(plain []byte, paths config.Paths) (*config.Config, error) {
	decoder := json.NewDecoder(bytes.NewReader(plain))
	decoder.DisallowUnknownFields()
	var dto *config.ConfigJSON
	if decoder.Decode(&dto) != nil || dto == nil || decoder.Decode(&struct{}{}) != io.EOF {
		return nil, errors.New("invalid legacy mobile settings document")
	}
	mobile := config.ConfigJSON{Providers: dto.Providers, Models: dto.Models, Agent: dto.Agent}
	// The legacy API accepted empty desktop sections from the stock UI, but
	// never let nonempty desktop settings reach runtime.
	dto.Providers, dto.Models, dto.Agent, dto.Revision = nil, nil, config.AgentJSON{}, ""
	if !reflect.DeepEqual(*dto, config.ConfigJSON{}) {
		return nil, errors.New("legacy mobile settings contain unsupported desktop settings")
	}
	if err := validateMobileMigrationProviders(mobile.Providers); err != nil {
		return nil, err
	}
	for _, model := range mobile.Models {
		if model.KimiMetadata != nil || model.Decisions != nil || model.Toolset != "" {
			return nil, errors.New("legacy mobile model contains unsupported settings")
		}
	}
	cfg := config.JSONDTOToConfig(&mobile, paths)
	cfg.Agent.Model = strings.TrimSpace(cfg.Agent.Model)
	agent := cfg.Agent
	agent.ApplyDefaults()
	if agent.Validate() != nil || cfg.ValidateModelsProvidersAndAgent() != nil ||
		(cfg.Agent.Model != "" && cfg.FindChatModel(cfg.Agent.Model) == nil) {
		return nil, errors.New("legacy mobile settings contain invalid provider, model, or agent settings")
	}
	return cfg, nil
}

var mobileMigrationAPIKey = regexp.MustCompile(`^[!-#%-~]+$`)

func validateMobileMigrationProviders(providers []config.ProviderJSON) error {
	type destination struct{ kind, endpoint string }
	pins := make(map[string]destination, len(providers))
	for i := range providers {
		p := &providers[i]
		if p.APIKeyCommand != "" || p.ACP != nil || p.Mode != "" || p.Region != "" || p.KimiIdentity != "" || p.UserAgent != "" ||
			(p.Proxy != "" && p.Proxy != "none") || (p.UsageLimitsPanel != nil && *p.UsageLimitsPanel) {
			return errors.New("legacy mobile provider contains unsupported connection settings")
		}
		p.Type = strings.TrimSpace(p.Type)
		endpoint, override := mobileMigrationEndpoint(p.Type, strings.TrimSpace(p.APIBase))
		if endpoint == "" {
			return errors.New("legacy mobile provider does not use a supported HTTPS endpoint")
		}
		if base := strings.TrimSpace(override); base != "" && strings.TrimRight(base, "/") != endpoint {
			return errors.New("process endpoint override conflicts with a legacy mobile provider endpoint")
		}
		p.APIKey = strings.TrimSpace(p.APIKey)
		if p.APIKey == config.RedactedValue || len(p.APIKey) == 0 || len(p.APIKey) > 4096 || !mobileMigrationAPIKey.MatchString(p.APIKey) {
			return errors.New("legacy mobile provider is missing a valid literal API key")
		}
		pin := destination{p.Type, endpoint}
		if prior, exists := pins[p.APIKey]; exists && prior != pin {
			return errors.New("legacy mobile provider reuses credentials at another endpoint")
		}
		pins[p.APIKey] = pin
		p.APIBase = endpoint
		p.Proxy = "none"
		usagePanel := false
		p.UsageLimitsPanel = &usagePanel
	}
	return nil
}

func mobileMigrationEndpoint(kind, base string) (endpoint, override string) {
	var allowed []string
	switch kind {
	case "openai":
		allowed = []string{"https://api.openai.com/v1"}
	case "anthropic":
		allowed = []string{"https://api.anthropic.com"}
	case "neuraldeep":
		allowed = []string{"https://api.neuraldeep.ru/v1", "https://api.neuraldeep.tech/v1"}
		override = os.Getenv("CODDY_NEURALDEEP_BASE_URL")
	case "opencode":
		allowed = []string{"https://opencode.ai/inference/go/v1", "https://opencode.ai/inference/v1"}
		override = os.Getenv("CODDY_OPENCODE_BASE_URL")
	}
	for _, candidate := range allowed {
		if base == "" || base == candidate || base == candidate+"/" {
			return candidate, override
		}
	}
	return "", ""
}

func publishMobileMigrationConfig(path string, data []byte) (err error) {
	f, err := os.CreateTemp(filepath.Dir(path), ".mobile-migration-*")
	if err != nil {
		return fmt.Errorf("create private stock config staging file: %w", err)
	}
	defer func() {
		if removeErr := os.Remove(f.Name()); removeErr != nil {
			err = errors.Join(err, fmt.Errorf("remove stock config staging file: %w", removeErr))
		}
	}()
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return fmt.Errorf("write stock config staging file: %w", err)
	}
	// Unlike Rename, Link cannot replace a config another writer just created.
	if err := os.Link(f.Name(), path); err != nil && !errors.Is(err, os.ErrExist) {
		return fmt.Errorf("publish migrated stock config: %w", err)
	}
	return nil
}
