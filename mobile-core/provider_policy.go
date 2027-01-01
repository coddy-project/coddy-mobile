package main

import (
	"github.com/EvilFreelancer/coddy-agent/internal/llm"
	"github.com/EvilFreelancer/coddy-agent/sdk/providerconsent"
)

// The native library hosts one runtime. Install once, before startup probes,
// and read the current decision even after an in-process runtime restart.
func init() {
	if err := installMobileProviderTransport(); err != nil {
		panic(err)
	}
	if err := providerconsent.Install(func(recipient providerconsent.Recipient) bool {
		return llm.MobileProviderConsent.Load() &&
			(!mobileStrictProviderTransport || recipient.Kind == providerconsent.HTTP)
	}); err != nil {
		panic(err)
	}
}
