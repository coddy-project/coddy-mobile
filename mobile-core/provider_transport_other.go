//go:build !android && !mobileandroidpolicytest

package main

const mobileStrictProviderTransport = false

func installMobileProviderTransport() error { return nil }
