package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"timeline-downloader/internal/timeline"
)

func TestReleaseVersionsAgree(t *testing.T) {
	var desktop struct {
		Info struct{ ProductVersion string }
	}
	var frontend struct{ Version string }
	for name, target := range map[string]any{"wails.json": &desktop, "frontend/package.json": &frontend} {
		data, err := os.ReadFile(name)
		if err != nil || json.Unmarshal(data, target) != nil {
			t.Fatal("cannot read package metadata", name, err)
		}
	}
	if desktop.Info.ProductVersion != timeline.ApplicationVersion || frontend.Version != timeline.ApplicationVersion {
		t.Fatal("application, desktop and UI versions disagree", timeline.ApplicationVersion, desktop.Info.ProductVersion, frontend.Version)
	}
}

func TestImportedDeviceDraft(t *testing.T) {
	ctx := t.Context()
	app := &App{ctx: ctx}
	defer app.shutdown(ctx)
	if _, err := app.ImportedDevices(); err == nil {
		t.Fatal("missing timeline")
	}
	large := make([]string, 101)
	for i := range large {
		large[i] = fmt.Sprintf("pc-%03d", i)
	}
	for _, tc := range []struct {
		names []string
		want  int
	}{
		{[]string{"pc-1", "PC-1", "pc-2", ""}, 2},
		{[]string{""}, 0},
		{[]string{"pc-1", "pc-2;pc-3"}, -1},
		{[]string{"pc-1", "pc-2,pc-3"}, -1},
		{large[:100], 100},
		{large, -1},
	} {
		path := filepath.Join(t.TempDir(), "devices.jsonl")
		var data strings.Builder
		for _, name := range tc.names {
			fmt.Fprintf(&data, `{"ActionType":"ProcessCreated","DeviceName":%q}`+"\n", name)
		}
		if err := os.WriteFile(path, []byte(data.String()), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := app.replace(ctx, "Imported files", func(s *timeline.Store) error {
			return s.Import(ctx, []string{path}, func(string, int, int, int) {})
		}); err != nil {
			t.Fatal(err)
		}
		got, err := app.ImportedDevices()
		if tc.want == -1 && (err == nil || len(got) != 0) || tc.want >= 0 && (err != nil || len(got) != tc.want) {
			t.Fatalf("want %d, got %v (%v)", tc.want, got, err)
		}
	}
	if _, err := app.Sample(); err != nil {
		t.Fatal(err)
	}
	if _, err := app.ImportedDevices(); err == nil {
		t.Fatal("sample targets must never be suggested")
	}
}

func TestRetainWorkspaceOnFailure(t *testing.T) {
	a := &App{ctx: t.Context()}
	defer a.shutdown(t.Context())
	report, err := a.Sample()
	if err != nil {
		t.Fatal(err)
	}
	ctx, finish, err := a.begin()
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = a.begin(); err == nil {
		t.Fatal("started two operations")
	}
	a.Cancel()
	if !errors.Is(ctx.Err(), context.Canceled) {
		t.Fatal("cancel ignored")
	}
	finish()
	for _, failure := range []error{nil, errors.New("unreadable")} {
		_, err = a.replace(ctx, "Microsoft Graph", func(*timeline.Store) error { return failure })
		if err == nil {
			t.Fatal("expected failure")
		}
		p, err := a.Query(timeline.Filter{Size: 1})
		if err != nil || p.Total != report.Rows {
			t.Fatal(err, p.Total)
		}
	}
}
