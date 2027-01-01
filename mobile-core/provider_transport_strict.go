//go:build android || mobileandroidpolicytest

package main

import "github.com/EvilFreelancer/coddy-agent/sdk/providertransport"

const mobileStrictProviderTransport = true

func installMobileProviderTransport() error {
	return providertransport.Install(providertransport.Policy{AllowLoopback: true})
}
