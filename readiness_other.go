//go:build !windows

package main

func downloadsFolder() string { return "" }

func windowsStoreOrigin() bool { return false }

func localSignature() string { return "unknown" }
