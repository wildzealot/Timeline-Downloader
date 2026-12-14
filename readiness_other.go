//go:build !windows

package main

func windowsStoreOrigin() bool { return false }

func localSignature() string { return "unknown" }
