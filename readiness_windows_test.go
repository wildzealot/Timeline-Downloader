package main

import (
	"os"
	"path/filepath"
	"testing"
	"timeline-downloader/internal/defender"
	"timeline-downloader/internal/winlogin"
)

// The Store build also runs this with the actual desktop linker settings.
func TestStoreBuildPolicy(t *testing.T) {
	if !winlogin.StoreBuild() {
		t.Skip("requires the Store build flags")
	}
	dir := t.TempDir()
	t.Setenv("LOCALAPPDATA", dir)
	a := &App{}
	_, client := winlogin.Registration()
	if !winlogin.StoreRegistrationMatches(client) || winlogin.StoreRegistrationMatches("invalid") {
		t.Fatal("a Store build must have only its expected public registration or none")
	}
	// This test process has no MSIX identity or adjacent packaged helper.
	e := a.Readiness()
	if !e.StoreBuild || e.StoreOrigin || e.Managed || e.Helper || e.Signature != "unsigned" {
		t.Fatal("a loose test executable cannot claim package origin or use a cached helper", e)
	}
	if _, err := os.Stat(filepath.Join(dir, "Timeline Downloader", "SignIn")); !os.IsNotExist(err) {
		t.Fatal("Store build wrote a portable sign-in helper")
	}
}

func TestReadinessOnlyUsesTemporaryData(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("LOCALAPPDATA", dir)
	a := &App{}
	e := a.Readiness()
	if !e.Storage || e.Connected || e.Details || e.Signature != "unsigned" {
		t.Fatal(e)
	}
	folder, err := library()
	if err != nil {
		t.Fatal(err)
	}
	files, err := os.ReadDir(folder)
	if err != nil || len(files) != 0 {
		t.Fatal(files, err)
	}
	f := filepath.Join(folder, "reserved")
	if err = os.WriteFile(f, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if storageReady(f) {
		t.Fatal("accepted an unwritable path")
	}
	a.client = &defender.Client{Details: true}
	if e = a.Readiness(); !e.Connected || !e.Details {
		t.Fatal(e)
	}
	if b, err := os.ReadFile(f); err != nil || string(b) != "keep" {
		t.Fatal("modified existing file")
	}
}
