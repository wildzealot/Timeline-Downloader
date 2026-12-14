package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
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
	if !e.Offline.passed() || !e.Storage || e.Connected || e.Details || e.Signature != "unsigned" {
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
	if checkWorkspace(t.Context(), f, offlineSample).passed() {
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

func TestOfflineCheckIsolation(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	a := &App{ctx: t.Context()}
	if _, err := a.Sample(); err != nil {
		t.Fatal(err)
	}
	defer a.store.Close()
	if err := a.Note(2184, "private case"); err != nil {
		t.Fatal(err)
	}
	store := a.store
	if !a.Readiness().Offline.passed() || a.store != store || !a.changed {
		t.Fatal("readiness changed the active case")
	}
	var output bytes.Buffer
	if code := offlineExit(&output); code != 0 {
		t.Fatal(code, output.String())
	}
	var fields map[string]string
	if err := json.Unmarshal(output.Bytes(), &fields); err != nil || len(fields) != 5 {
		t.Fatal("unexpected check output", err, output.String())
	}
	for _, name := range []string{"Import", "Investigation", "Case", "Export", "Cleanup"} {
		if fields[name] != checkPassed {
			t.Fatal(name, fields)
		}
	}
	dir, err := library()
	if err != nil {
		t.Fatal(err)
	}
	incomplete := checkWorkspace(t.Context(), dir, "invalid")
	if incomplete.Import != checkFailed || incomplete.Case != checkSkipped || incomplete.Cleanup != checkPassed || incomplete.passed() {
		t.Fatal("missing data passed the check", incomplete)
	}
	changed := checkWorkspace(t.Context(), dir, strings.ReplaceAll(offlineSample, "Daily report", "Changed name"))
	if changed.Investigation != checkFailed || changed.Case != checkPassed || changed.Export != checkPassed || changed.passed() {
		t.Fatal("failed evidence check affected independent results", changed)
	}
	incomplete = checkWorkspace(t.Context(), dir, strings.ReplaceAll(offlineSample, "LogonSuccess", "ProcessCreated"))
	if incomplete.Import != checkFailed || incomplete.Cleanup != checkPassed {
		t.Fatal("eight rows with a missing category passed", incomplete)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatal("left sample data behind", err, entries)
	}
	t.Setenv("LOCALAPPDATA", "")
	output.Reset()
	if offlineExit(&output) == 0 || strings.Contains(output.String(), dir) {
		t.Fatal("failed storage returned success or a local path", output.String())
	}
}

func TestDialogStartFolder(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "sample.jsonl")
	if err := os.WriteFile(file, []byte(offlineSample), 0600); err != nil {
		t.Fatal(err)
	}
	if existingFolder(dir) != dir {
		t.Fatal("lost the chosen directory")
	}
	for _, path := range []string{"", ".", "Downloads", file, filepath.Join(dir, "missing")} {
		if existingFolder(path) != "" {
			t.Fatal("an invalid starting folder would prevent the native dialog from opening")
		}
	}
}
