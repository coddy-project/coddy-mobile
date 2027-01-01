package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/EvilFreelancer/coddy-agent/sdk/providerconsent"
)

func TestMobileStockProviderPolicy(t *testing.T) {
	home := filepath.Join(t.TempDir(), "coddy")
	if err := os.Mkdir(home, 0700); err != nil {
		t.Fatal(err)
	}
	c, err := loadConsent(home, false)
	if err != nil {
		t.Fatal(err)
	}
	check := func(want error) {
		t.Helper()
		for _, kind := range []providerconsent.Kind{
			providerconsent.HTTP, providerconsent.ACP, providerconsent.PiCLI,
			providerconsent.CredentialHelper, providerconsent.CursorCLI, providerconsent.GrokCLI,
		} {
			expected := want
			if mobileStrictProviderTransport && kind != providerconsent.HTTP {
				expected = providerconsent.ErrDenied
			}
			if err := providerconsent.Check(providerconsent.Recipient{Kind: kind, Origin: "https://provider.invalid"}); !errors.Is(err, expected) {
				t.Errorf("%s: %v, want %v", kind, err, expected)
			}
		}
	}
	check(providerconsent.ErrDenied)
	if err := c.set(true); err != nil {
		t.Fatal(err)
	}
	check(nil)
	if err := c.set(false); err != nil {
		t.Fatal(err)
	}
	check(providerconsent.ErrDenied)
}
