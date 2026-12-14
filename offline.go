package main

import (
	"bytes"
	"compress/gzip"
	"context"
	_ "embed"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"

	"timeline-downloader/internal/timeline"
)

// The same eight synthetic records are available for an analyst's walkthrough.
//
//go:embed docs/sample/timeline.jsonl
var offlineSample string

// Only fixed outcomes cross the UI or command-line boundary. Never include
// paths, profile details, source records or error bodies in a check result.
type OfflineReport struct {
	Import, Investigation, Case, Export, Cleanup string
}

const (
	checkPassed  = "passed"
	checkFailed  = "failed"
	checkSkipped = "skipped"
)

func (r OfflineReport) passed() bool {
	return r.Import == checkPassed && r.Investigation == checkPassed && r.Case == checkPassed &&
		r.Export == checkPassed && r.Cleanup == checkPassed
}

func offlineChecks() OfflineReport {
	dir, err := library()
	if err != nil {
		dir = ""
	}
	return checkWorkspace(context.Background(), dir, offlineSample)
}

func offlineExit(out io.Writer) int {
	report := offlineChecks()
	if json.NewEncoder(out).Encode(report) != nil || !report.passed() {
		return 1
	}
	return 0
}

// Use a separate in-memory store. No app session, network, schedule, live
// collection or analyst case is needed, even when run from Readiness.
func checkWorkspace(ctx context.Context, dir, fixture string) (report OfflineReport) {
	report = OfflineReport{checkFailed, checkSkipped, checkSkipped, checkSkipped, checkSkipped}
	if dir == "" || ctx.Err() != nil {
		return
	}
	temp, err := os.MkdirTemp(dir, ".check-")
	if err != nil {
		return
	}
	defer func() {
		report.Cleanup = outcome(os.RemoveAll(temp) == nil)
	}()
	path := filepath.Join(temp, "timeline.jsonl")
	if os.WriteFile(path, []byte(fixture), 0600) != nil {
		return
	}
	s, err := timeline.New("Imported files")
	if err != nil {
		return
	}
	defer s.Close()
	if s.Import(ctx, []string{path}, func(string, int, int, int) {}) != nil || s.Summarize() != nil ||
		s.Info.Rows != 8 || s.Info.Issues != 0 || s.Info.Skipped != 0 || s.Info.Undated != 0 {
		return
	}
	for _, kind := range []string{"Process", "Network", "File", "Sign-in", "Registry", "Other", "Alert"} {
		if s.Info.CategoryCounts[kind] == 0 {
			return
		}
	}
	lines := strings.Split(strings.TrimSpace(fixture), "\n")
	if len(lines) != s.Info.Rows {
		return
	}
	for i, line := range lines {
		if raw, err := s.Raw(int64(i + 1)); err != nil || raw != strings.TrimSpace(line) {
			return
		}
	}
	report.Import = checkPassed
	report.Investigation = outcome(checkLinks(ctx, s))
	raw := strings.TrimSpace(lines[1])
	report.Case = outcome(checkReopen(ctx, s, filepath.Join(temp, "sample.tdcase"), raw))
	report.Export = outcome(checkExport(ctx, s, filepath.Join(temp, "network.jsonl.gz"), raw))
	return
}

func outcome(ok bool) string {
	if ok {
		return checkPassed
	}
	return checkFailed
}

func checkLinks(ctx context.Context, s *timeline.Store) bool {
	if s.AnalyzeHunts(ctx) != nil || s.Hunts(timeline.HuntQuery{Tab: "network"}).Count != 1 {
		return false
	}
	net, err := s.Inspect(2)
	if err != nil || net.RelatedID != 1 {
		return false
	}
	task, err := s.Inspect(4)
	if err != nil || task.Task == nil || task.Task.Name != "Daily report" ||
		len(task.Task.Actions) != 1 || task.Task.Actions[0].Command != "summary.exe" {
		return false
	}
	alerts, err := s.Alerts(ctx)
	return err == nil && len(alerts) == 1 && alerts[0].ID == "demo-01"
}

func checkReopen(ctx context.Context, s *timeline.Store, path, raw string) bool {
	const note = "Synthetic connection"
	if s.Mark(2, true) != nil || s.Note(2, note) != nil || s.Save(ctx, path) != nil {
		return false
	}
	reopened, err := timeline.New("Offline check")
	if err != nil {
		return false
	}
	defer reopened.Close()
	if reopened.Load(ctx, path) != nil || reopened.Info.Rows != 8 {
		return false
	}
	p, err := reopened.Query(ctx, timeline.Filter{Marked: true, Noted: true, Size: 10})
	if err != nil || p.Total != 1 || len(p.Events) != 1 || p.Events[0].ID != 2 || p.Events[0].Note != note {
		return false
	}
	event, err := reopened.Raw(2)
	return err == nil && event == raw
}

func checkExport(ctx context.Context, s *timeline.Store, path, raw string) bool {
	n, err := s.Export(ctx, path, "jsonl.gz", timeline.Filter{Kind: "Network"})
	if err != nil || n != 1 {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	r, err := gzip.NewReader(f)
	if err != nil {
		return false
	}
	defer r.Close()
	data, err := io.ReadAll(io.LimitReader(r, int64(len(raw)+3)))
	return err == nil && bytes.Equal(data, []byte(raw+"\n"))
}
