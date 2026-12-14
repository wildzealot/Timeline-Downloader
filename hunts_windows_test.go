package main

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"
	"timeline-downloader/internal/defender"
	"timeline-downloader/internal/timeline"
)

func TestScheduleHuntNotifications(t *testing.T) {
	dir, j, now := jobFixture(t)
	attempts := 0
	update := func(ctx context.Context, _ defender.DailyIdentity, req defender.Scope, s *timeline.Store) error {
		attempts++
		a, z := time.UnixMilli(req.From), time.UnixMilli(req.To)
		s.Info.End = req.To
		s.Work.Request, _ = json.Marshal(req)
		row := fmt.Appendf(nil, `{"Timestamp":"%s","DeviceName":"sample.invalid","ActionType":"AlertEvidence","Severity":"Medium","AlertId":"same-alert"}`, a.UTC().Format(time.RFC3339Nano))
		return s.AddWindow(ctx, a, z, "AlertEvidence", [][]byte{row})
	}
	for _, day := range []int{0, 0, 1} {
		if err := executeJob(dir, j.ID, now.AddDate(0, 0, day), update); err != nil {
			t.Fatal(err)
		}
		job, err := readJob(dir, j.ID)
		if err != nil || job.NewFindings != 1-day || job.TotalFindings != 1 || attempts != day+1 {
			t.Fatal(err, job.NewFindings, attempts)
		}
	}
}
func TestHuntActions(t *testing.T) {
	a := App{ctx: t.Context()}
	if _, err := a.Sample(); err != nil {
		t.Fatal(err)
	}
	defer a.store.Close()
	if r, err := a.Indicators("portal.example.test", "paste"); err != nil || r.Added != 1 || !a.changed {
		t.Fatal(r, err)
	}
	if r, err := a.Indicators("bad value", "paste"); err != nil || r.Rejected != 1 {
		t.Fatal(r, err)
	}
	p, err := a.Hunts(timeline.HuntQuery{Tab: "findings"})
	if err != nil || p.Matches != 1 {
		t.Fatal("invalid upload replaced list", err)
	}
	if err = a.ReviewFinding(p.Findings[0].Key, "Expected"); err != nil {
		t.Fatal(err)
	}
	if _, err = a.Indicators("", "clear"); err != nil {
		t.Fatal(err)
	}
	if p, err = a.Hunts(timeline.HuntQuery{Tab: "findings"}); err != nil || p.Expected != 1 || p.Matches != 0 {
		t.Fatal(err, p.Expected, p.Matches)
	}
	if _, err := a.PreviewQuery("DeviceEvents", 1, 2); err == nil {
		t.Fatal("accepted offline case")
	}
}
