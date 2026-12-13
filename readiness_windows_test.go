package main

import (
	"os"
	"path/filepath"
	"testing"
	"timeline-downloader/internal/defender"
)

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
