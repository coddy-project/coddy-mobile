package llm

import (
	"os"
	"path/filepath"
	"runtime"

	"github.com/EvilFreelancer/coddy-agent/internal/mobilevault"
)

func mobileProviderVaultActive() bool { return runtime.GOOS == "android" || mobilevault.Active() }

func readProviderAuth(path string) ([]byte, error) {
	if mobileProviderVaultActive() {
		return mobilevault.Read(path)
	}
	return os.ReadFile(path)
}

func writeProviderVault(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	return mobilevault.Write(path, data)
}

func removeProviderAuth(path string) error {
	if mobileProviderVaultActive() {
		return mobilevault.Remove(path)
	}
	return os.Remove(path)
}
