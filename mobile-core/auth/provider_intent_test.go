//go:build android || mobilevaulttest

package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/EvilFreelancer/coddy-agent/internal/mobilevault"
)

func TestMobileKimiRefreshIntent(t *testing.T) {
	for _, mode := range []struct {
		name string
		key  []byte
	}{{"session", nil}, {"device", bytes.Repeat([]byte{9}, 32)}} {
		t.Run(mode.name, func(t *testing.T) {
			if err := mobilevault.Init(mode.key); err != nil {
				t.Fatal(err)
			}
			defer mobilevault.Reset()
			store := NewKimiCredentialStore(privateKimiTestDir(t))
			const region = "global"
			login := func(cred KimiCredential) {
				t.Helper()
				id, err := store.BeginLogin(t.Context(), region)
				if err != nil {
					t.Fatal(err)
				}
				if err := store.CompleteLogin(t.Context(), region, id, cred); err != nil {
					t.Fatal(err)
				}
			}
			login(expiringKimiCredential())
			// The server received the refresh but did not deliver a usable response.
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, `{"access_token":`) }))
			defer srv.Close()
			r := newTestRefresher(t, store, srv.URL, srv.Client())
			if _, err := r.ForceAccessToken(t.Context()); !errors.Is(err, ErrKimiCredentialUncertain) {
				t.Fatalf("interrupted refresh: %v", err)
			}
			path := store.intentPath(region)
			if mode.key == nil {
				requireNoProviderFile(t, path)
			} else {
				raw, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				if json.Valid(raw) || bytes.Contains(raw, []byte("refresh_sha256")) {
					t.Fatal("plaintext refresh intent on disk")
				}
				mobilevault.Reset()
				if err := mobilevault.Init(mode.key); err != nil {
					t.Fatal(err)
				}
				store = NewKimiCredentialStore(store.Dir())
			}
			if _, state, err := store.Load(region); err != nil || state != KimiCredentialUncertain {
				t.Fatalf("recovery state %v: %v", state, err)
			}
			fresh := kimiTestCredential("fake-new-access", "fake-new-refresh", time.Now().Add(time.Hour).Unix())
			login(fresh)
			got, state, err := store.Load(region)
			if err != nil || state != KimiCredentialValid || got.Generation != 3 || got.AccessToken != fresh.AccessToken {
				t.Fatalf("replacement state %v generation %d: %v", state, got.Generation, err)
			}
			if _, err := mobilevault.Read(path); !errors.Is(err, fs.ErrNotExist) {
				t.Fatalf("intent not removed: %v", err)
			}
			requireNoProviderFile(t, path)
		})
	}
}

func TestMobileGrokEncryptedRefresh(t *testing.T) {
	if err := mobilevault.Init(bytes.Repeat([]byte{8}, 32)); err != nil {
		t.Fatal(err)
	}
	defer mobilevault.Reset()
	path := filepath.Join(t.TempDir(), "grok-auth.json")
	before := grokAccount{Key: "fake-grok-old-access", RefreshToken: "fake-grok-old-refresh", ExpiresAt: time.Now().Add(-time.Hour), Issuer: grokIssuer, ClientID: "fake-client"}
	body, err := json.Marshal(map[string]grokAccount{"test": before})
	if err != nil {
		t.Fatal(err)
	}
	if err := writeProviderVault(path, body); err != nil {
		t.Fatal(err)
	}
	s := grokStore{Path: path, Refresh: func(_ context.Context, client, token string) (string, string, time.Time, error) {
		if client != before.ClientID || token != before.RefreshToken {
			return "", "", time.Time{}, fmt.Errorf("unexpected refresh inputs")
		}
		return "fake-grok-new-access", "fake-grok-new-refresh", time.Now().Add(time.Hour), nil
	}}
	if got, err := s.access(t.Context()); err != nil || got != "fake-grok-new-access" {
		t.Fatalf("Grok refresh: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if json.Valid(raw) || bytes.Contains(raw, []byte("fake-grok-new")) {
		t.Fatal("plaintext Grok credential on disk")
	}
	got, _, _, err := readGrokAccount(path)
	if err != nil || got.Key != "fake-grok-new-access" || got.RefreshToken != "fake-grok-new-refresh" {
		t.Fatalf("Grok rotation did not persist: %v", err)
	}
}
