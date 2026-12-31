package main

import (
	"bytes"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/EvilFreelancer/coddy-agent/credentials"
	"github.com/EvilFreelancer/coddy-agent/internal/config"
	"github.com/EvilFreelancer/coddy-agent/internal/mobilevault"
	"gopkg.in/yaml.v3"
)

const vaultOwner = "dev.coddy.mobile/v1"

func openMobileVault(home, mode, encoded string, reset bool) (*credentials.Host, error) {
	mobilevault.Reset()
	if mode == "" && runtime.GOOS != "android" && !reset && encoded == "" {
		return nil, nil
	}
	var key []byte
	switch mode {
	case "session":
		if encoded != "" {
			return nil, credentials.ErrUnavailable
		}
	case "device":
		var err error
		key, err = hex.DecodeString(encoded)
		if err != nil || len(key) != 32 {
			return nil, credentials.ErrUnavailable
		}
		defer clear(key)
	default:
		return nil, credentials.ErrUnavailable
	}
	if err := mobilevault.Init(key); err != nil {
		return nil, err
	}
	dir := filepath.Join(home, "mobile-credentials")
	check := filepath.Join(dir, "check")
	if reset {
		if err := os.RemoveAll(dir); err != nil {
			return nil, credentials.ErrUnavailable
		}
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, credentials.ErrUnavailable
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() {
		return nil, credentials.ErrUnavailable
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, credentials.ErrUnavailable
	}
	if len(entries) > 0 {
		// Never replace a missing or invalidated wrapping key implicitly.
		data, err := mobilevault.Read(check)
		if err != nil || string(data) != vaultOwner {
			return nil, credentials.ErrUnavailable
		}
	} else {
		// Finish the upgrade before publishing the check record. An interrupted
		// migration is safe to repeat and cannot start an unprotected server.
		if err := clearLegacyCredentials(home); err != nil {
			return nil, credentials.ErrUnavailable
		}
		if mode == "device" {
			if err := mobilevault.Write(check, []byte(vaultOwner)); err != nil {
				return nil, credentials.ErrUnavailable
			}
		}
	}
	if mode == "session" {
		return credentials.NewSession(vaultOwner), nil
	}
	return credentials.New(vaultOwner, mobilevault.Store(dir)), nil
}

// Match both atomic writers used by old releases, including interrupted writes.
var legacyAuth = regexp.MustCompile(`^(?:\.?(?:codex|devin|neuraldeep|opencode|kimi-(?:global|china))-auth\.json(?:-[0-9]+|\.tmp-[0-9]+|\.[0-9a-f]+~)?|kimi-(?:global|china)-refresh\.intent|\.kimi-[0-9a-f]+)$`)

// Earlier test builds used raw API keys, remote tokens and sign-in files.
// Discard those credentials, not the projects, chat history or provider list.
func clearLegacyCredentials(home string) error {
	entries, err := os.ReadDir(home)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		name := entry.Name()
		path := filepath.Join(home, name)
		switch {
		case name == "config.yaml" || name == "config.yaml.bak" || name == "config.yaml.prev" || strings.HasPrefix(name, "config.yaml.bak-"):
			if !entry.Type().IsRegular() {
				return credentials.ErrUnavailable
			}
			if err := sanitizeConfig(path); err != nil {
				return err
			}
		case name == "mobile-remotes.enc" || name == "mobile-remote-cleanup.enc" || strings.HasPrefix(name, ".config.yaml.tmp-") || strings.HasPrefix(name, ".config.yaml.bak.tmp-") || strings.HasPrefix(name, ".config.yaml.prev.tmp-"):
			if err := os.Remove(path); err != nil {
				return err
			}
		case name == "providers":
			if !entry.IsDir() {
				return credentials.ErrUnavailable
			}
			if err := filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if d.Type()&fs.ModeSymlink != 0 {
					return credentials.ErrUnavailable
				}
				if !d.IsDir() && legacyAuth.MatchString(d.Name()) {
					return os.Remove(p)
				}
				return nil
			}); err != nil {
				return err
			}
		}
	}
	return nil
}

func sanitizeConfig(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var doc map[string]any
	if err := dec.Decode(&doc); errors.Is(err, io.EOF) {
		return nil
	} else if err != nil {
		return credentials.ErrUnavailable
	}
	if dec.Decode(new(any)) != io.EOF {
		return credentials.ErrUnavailable
	}
	changed := false
	strip := func(rows any, keys ...string) {
		list, _ := rows.([]any)
		for _, raw := range list {
			row, _ := raw.(map[string]any)
			for _, k := range keys {
				if _, ok := row[k]; ok {
					delete(row, k)
					changed = true
				}
			}
		}
	}
	strip(doc["providers"], "api_key", "api_key_ref", "api_key_command")
	httpConfig, _ := doc["httpserver"].(map[string]any)
	strip(httpConfig["remotes"], "token", "token_ref")
	if !changed {
		return nil
	}
	clean, err := yaml.Marshal(doc)
	if err != nil {
		return credentials.ErrUnavailable
	}
	return config.AtomicWriteConfigYAML(path, clean)
}
