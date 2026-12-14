//go:build windows

package main

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"timeline-downloader/internal/timeline"
)

func TestFollowRecoveredSnapshot(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	dir, err := library()
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	a := &App{ctx: ctx}
	defer a.shutdown(ctx)
	id := freshID()
	path := filepath.Join(dir, id+".tdcase")
	job := recoveryJob{Owner: "test-binding", Tenant: "test-directory", From: 1, To: 2,
		RecoveryStatus: RecoveryStatus{ID: id, State: "Waiting", Updated: 10, Rows: 1, Due: time.Now().Add(time.Minute).UnixMilli()}}
	write := func(n int, action string) {
		t.Helper()
		s, e := timeline.New("Microsoft Graph")
		if e != nil {
			t.Fatal(e)
		}
		defer s.Close()
		s.Work.OwnerBinding = job.Owner
		s.Work.Request = []byte(`{"Devices":["host.example.org"],"From":1,"To":2}`)
		s.Info.Tenant = job.Tenant
		s.Work.SourceMatches = 3
		start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
		s.Info.Start, s.Info.End = start.UnixMilli(), start.Add(3*time.Hour).UnixMilli()
		for i := 0; i < n; i++ {
			begin := start.Add(time.Duration(i) * time.Hour)
			raw := fmt.Appendf(nil, `{"ActionType":"%s","DeviceName":"host.example.org","Timestamp":"%s"}`, action, begin.Format(time.RFC3339))
			if err := s.AddWindow(ctx, begin, begin.Add(time.Hour), "DeviceProcessEvents", [][]byte{raw}); err != nil {
				t.Fatal(err)
			}
		}
		if e = s.Checkpointer(ctx, path)(true); e != nil {
			t.Fatal(e)
		}
		job.Rows = n
		job.Updated++
		if e = job.save(dir); e != nil {
			t.Fatal(e)
		}
	}
	write(1, "ProcessCreated")
	if r, e := a.OpenCase(id + ".tdcase"); e != nil || r.RecoveryID != id {
		t.Fatal(r, e)
	}
	if a.Note(1, "work in progress") != nil || a.Mark(1, true) != nil || a.Assess("example", "findings") != nil ||
		a.Search("saved", timeline.Filter{Marked: true}, false) != nil {
		t.Fatal("failed to edit original")
	}
	unchanged := func() {
		t.Helper()
		p, e := a.store.Query(ctx, timeline.Filter{ID: 1})
		if e != nil || len(p.Events) != 1 || !p.Events[0].Bookmarked || p.Events[0].Note != "work in progress" ||
			!a.changed || a.store.Work.Findings != "findings" || !a.store.Work.Searches["saved"].Marked {
			t.Fatal("lost current work", e, p.Events)
		}
	}
	write(2, "ProcessCreated")
	if r, e := a.SyncRecovery(freshID()); r != nil || e != nil {
		t.Fatal("wrong case was accepted")
	}
	_, finish, e := a.startOperation(true)
	if e != nil {
		t.Fatal(e)
	}
	if r, e := a.SyncRecovery(id); r != nil || e != nil {
		t.Fatal("replaced during output")
	}
	finish()
	if r, e := a.SyncRecovery(id); r == nil || r.RecoveryID != id || r.Rows != 2 || e != nil {
		t.Fatal("waiting update", r, e)
	}
	unchanged()
	if r, e := a.SyncRecovery(id); r != nil || e != nil {
		t.Fatal("applied same revision twice")
	}
	write(3, "FileCreated")
	if r, e := a.SyncRecovery(id); r != nil || e == nil || a.store.Info.Rows != 2 {
		t.Fatal("replaced changed evidence")
	}
	unchanged()
	job.State = "Ready"
	write(3, "ProcessCreated")
	jobs, err := a.Recoveries()
	if err != nil || len(jobs) != 1 || !jobs[0].UpdateAvailable {
		t.Fatal("missing refresh signal", err, jobs)
	}
	if r, e := a.SyncRecovery(id); r == nil || r.RecoveryID != "" || r.Rows != 3 || e != nil {
		t.Fatal("final update", r, e)
	}
	unchanged()
	if r, e := a.SyncRecovery(id); r != nil || e != nil {
		t.Fatal("detached timeline accepted another change")
	}
}
