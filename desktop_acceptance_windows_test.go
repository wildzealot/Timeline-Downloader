package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"timeline-downloader/internal/defender"
	"timeline-downloader/internal/timeline"
)

// Exercise the same path as Investigations, with all files confined to this test.
func TestInvestigationLibraryRoundTrip(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	a := &App{ctx: t.Context()}
	if _, err := a.Sample(); err != nil {
		t.Fatal(err)
	}
	defer func() { a.store.Close() }()
	raw, err := a.Raw(2184)
	if err != nil || raw == "" {
		t.Fatal("sample missing", err)
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(a.Mark(2184, true))
	must(a.Note(2184, "verify this event"))
	must(a.Assess("Training", "Check observations"))
	must(a.Search("Find marked", timeline.Filter{Marked: true, Page: 12}, false))
	if a.Search("Find marked", timeline.Filter{}, false) == nil {
		t.Fatal("duplicate view overwrote saved search")
	}
	must(a.SelectHunts([]string{"Behavior", "Indicators"}))
	a.store.Work.Expert = &timeline.ExpertRun{Input: "DeviceEvents", Query: "saved query", Rows: []string{`{"Role":"example"}`}}
	dir, err := library()
	must(err)
	const name = "20260618-120000-0000000000000001.tdcase"
	const broken = "20260618-120001-0000000000000002.tdcase"
	must(a.store.Save(t.Context(), filepath.Join(dir, name)))
	must(os.WriteFile(filepath.Join(dir, "unrelated.txt"), []byte("excluded"), 0600))
	list, err := a.Library()
	if err != nil || len(list) != 1 || list[0].ID != name || list[0].Bytes == 0 {
		t.Fatal(err, list)
	}
	must(a.Note(2184, "unsaved change"))
	must(os.WriteFile(filepath.Join(dir, broken), []byte("incomplete"), 0600))
	if _, err = a.OpenCase(broken); err == nil {
		t.Fatal("incomplete snapshot replaced case")
	}
	p, err := a.Query(timeline.Filter{Marked: true})
	if err != nil || p.Total != 1 || p.Events[0].Note != "unsaved change" || !a.changed {
		t.Fatal("failed open lost edits", err)
	}
	report, err := a.OpenCase(name)
	if err != nil || report.Rows != 2184 || a.changed {
		t.Fatal("open from library", err)
	}
	p, err = a.Query(timeline.Filter{Marked: true, Noted: true})
	if err != nil || p.Total != 1 || p.Events[0].Note != "verify this event" {
		t.Fatal("saved annotation missing", err)
	}
	if reopened, err := a.Raw(2184); err != nil || reopened != raw {
		t.Fatal("raw event changed", err)
	}
	if record, err := a.Inspect(2184); err != nil || record.RelatedID != 2179 {
		t.Fatal("process link missing", err)
	}
	if details, err := a.Alerts(); err != nil || len(details) != 3 {
		t.Fatal("alert groups missing", err)
	}
	if result, err := a.Analyze("Devices", "", 0); err != nil || len(result.Entities) == 0 {
		t.Fatal("device view empty", err)
	}
	if book, err := a.Notebook(); err != nil || book.Name != "Training" || book.Findings != "Check observations" || !book.Searches["Find marked"].Marked || book.Searches["Find marked"].Page != 1 {
		t.Fatal("saved view missing", err)
	}
	if hunt, err := a.Hunts(timeline.HuntQuery{Tab: "expert"}); err != nil || hunt.Expert == nil || hunt.Expert.Query != "saved query" || len(hunt.Expert.Rows) != 1 || len(hunt.Selection) != 2 {
		t.Fatal("saved hunt state missing", err)
	}
	schedule := filepath.Join(dir, strings.TrimSuffix(name, ".tdcase")+".schedule")
	must(os.WriteFile(schedule, []byte("test marker"), 0600))
	if err := a.RemoveLocal(name); err == nil {
		t.Fatal("removed an active schedule's only snapshot")
	}
	must(os.Remove(schedule))
	must(a.RemoveLocal(name))
	must(a.RemoveLocal(broken))
	if list, err := a.Library(); err != nil || len(list) != 0 {
		t.Fatal(err, list)
	}
	if _, err := os.Stat(filepath.Join(dir, "unrelated.txt")); err != nil {
		t.Fatal("unrelated file lost", err)
	}
}

func TestOfflineCaseGuidanceAndReview(t *testing.T) {
	s, err := timeline.New("Microsoft Graph")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	to := time.Now().UTC().Add(-time.Hour).UnixMilli()
	from := to - time.Hour.Milliseconds()
	scope := defender.Scope{Devices: []string{"lab.example.invalid"}, From: from, To: to}
	s.Info.Start, s.Info.End = from, to
	s.Work.Request, err = json.Marshal(scope)
	if err != nil {
		t.Fatal(err)
	}
	a := &App{ctx: t.Context(), store: s}
	if _, err := a.Plan(scope); err == nil || !strings.Contains(err.Error(), "sign in") {
		t.Fatal("offline plan guidance", err)
	}
	if _, err := a.Collect(scope, false); err == nil || !strings.Contains(err.Error(), "sign in") {
		t.Fatal("offline collection guidance", err)
	}
	if _, err := a.Refresh(); err == nil {
		t.Fatal("refresh succeeded offline")
	}
	const q = "DeviceEvents | summarize count()"
	plan, err := a.PreviewQuery(q, from, to)
	if err != nil || !strings.Contains(plan.Query, scope.Devices[0]) {
		t.Fatal("scope review", err)
	}
	if _, err = a.RunQuery(q, from, to-1, plan.Query); err == nil || !strings.Contains(err.Error(), "Review") {
		t.Fatal("used a stale review", err)
	}
	if _, err = a.RunQuery(q, from, to, plan.Query); err == nil || !strings.Contains(err.Error(), "connect") {
		t.Fatal("missing connection guidance", err)
	}
	if err = a.Disconnect(); err != nil || s.Work.Expert != nil || a.changed {
		t.Fatal("offline operations changed the case", err)
	}
}
