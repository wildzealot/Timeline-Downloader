//go:build windows

package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"timeline-downloader/internal/defender"
	"timeline-downloader/internal/timeline"
)

func TestRecoveryRequiresMatchingFinalCounts(t *testing.T) {
	db, err := timeline.New("Microsoft Graph")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.Info.Comparison = &timeline.Reconciliation{Automatic: true, Passes: 1, Intervals: []timeline.ComparisonDay{{Table: "DeviceEvents", Saved: 2, Service: 1}}}
	check := db.Info.Comparison
	var job recoveryJob
	check.Summarize(false, "")
	job.update(db, defender.Scope{}, true)
	if job.State != "Review" || job.active() {
		t.Fatal(job)
	}
	db.Work.Recovery.HuntingAt = time.Now().Add(time.Hour).UnixMilli()
	check.Summarize(true, "")
	job.update(db, defender.Scope{}, true)
	if job.State != "Waiting" || !job.active() || job.FinalPasses != 1 {
		t.Fatal(job)
	}
	db.Work.Recovery.HuntingAt = 0
	check.Intervals[0].Service = 2
	check.Summarize(false, "")
	job.update(db, defender.Scope{}, true)
	if job.State != "Ready" {
		t.Fatal(job)
	}
}

func TestRecoverySkipsLockedAndRescheduledJobs(t *testing.T) {
	dir := t.TempDir()
	var jobs []recoveryJob
	for i := 0; i < 6; i++ {
		j := recoveryJob{RecoveryStatus: RecoveryStatus{ID: freshID(), State: "Waiting", Updated: int64(i)}, Owner: "synthetic", From: 1, To: 2}
		if err := j.save(dir); err != nil {
			t.Fatal(err)
		}
		jobs = append(jobs, j)
	}
	unlock, err := claim(filepath.Join(dir, jobs[0].ID+".busy"))
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	// The listing is stale. One job has a new due time and another changed
	// its account. Neither may run just because the first scan saw them.
	later, other := jobs[1], jobs[2]
	later.Due = time.Now().Add(time.Hour).UnixMilli()
	other.Owner = "other"
	if err = later.save(dir); err != nil {
		t.Fatal(err)
	}
	if err = other.save(dir); err != nil {
		t.Fatal(err)
	}
	var attempts []string
	visitAvailable(t.Context(), dir, jobs, func(j recoveryJob) bool { return j.Owner == "synthetic" }, func(j recoveryJob) bool {
		attempts = append(attempts, j.ID)
		// The fourth job's scope is busy in another instance.
		return j.ID != jobs[3].ID
	})
	if !slices.Equal(attempts, []string{jobs[3].ID, jobs[4].ID}) {
		t.Fatal("unfair or stale recovery selection", attempts)
	}
	for _, id := range attempts {
		release, e := claim(filepath.Join(dir, id+".busy"))
		if e != nil {
			t.Fatal("leaked job lock", e)
		}
		release()
	}
}

func TestCaseOutputDuringRecovery(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("LOCALAPPDATA", dir)
	a := &App{ctx: t.Context()}
	defer a.shutdown(t.Context())
	if _, err := a.Sample(); err != nil {
		t.Fatal(err)
	}
	if err := a.Note(1, "analyst work"); err != nil {
		t.Fatal(err)
	}
	background, stop, err := a.begin()
	if err != nil {
		t.Fatal(err)
	}
	if _, _, e := a.startOperation(true); e == nil {
		t.Fatal("output raced foreground collection")
	}
	a.recovering = freshID()
	save, finish, e := a.startOperation(true)
	if e != nil {
		t.Fatal(e)
	}
	if a.Note(1, "uncommitted edit") == nil || a.Mark(1, true) == nil {
		t.Fatal("edited during output")
	}
	path := filepath.Join(dir, "analyst.tdcase")
	if e := a.store.Save(save, path); e != nil {
		t.Fatal(e)
	}
	a.Cancel()
	if save.Err() == nil || background.Err() != nil {
		t.Fatal("cancelling output interrupted collection")
	}
	finish()
	export, finish, e := a.startOperation(true)
	if e != nil {
		t.Fatal(e)
	}
	// If the background job ends in the middle of an export, the open
	// store must still be protected until the foreground task finishes.
	a.recovering = ""
	stop()
	if export.Err() != nil {
		t.Fatal("background shutdown cancelled output")
	}
	if _, _, err = a.begin(); err == nil {
		t.Fatal("active output lost its lock")
	}
	if _, err = a.store.Export(export, filepath.Join(dir, "events.jsonl"), "jsonl", timeline.Filter{}); err != nil {
		t.Fatal(err)
	}
	finish()
	if err = a.Note(1, "later edit"); err != nil {
		t.Fatal(err)
	}
	db, e := timeline.New("verification")
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	if e = db.Load(t.Context(), path); e != nil {
		t.Fatal(e)
	}
	page, e := db.Query(t.Context(), timeline.Filter{ID: 1, Size: 1})
	if e != nil || len(page.Events) != 1 || page.Events[0].Note != "analyst work" {
		t.Fatal("wrong copy saved", e)
	}
	lib, err := library()
	if err != nil {
		t.Fatal(err)
	}
	name := strings.ToUpper(freshID() + ".tdcase")
	if checkCaseDestination(filepath.Join(lib, name)) == nil {
		t.Fatal("allowed overwrite of a managed snapshot")
	}
	if checkCaseDestination(filepath.Join(dir, name)) != nil || checkCaseDestination(filepath.Join(lib, "personal.tdcase")) != nil {
		t.Fatal("rejected a separate output")
	}
}

func TestAbruptWindowsCheckpointExit(t *testing.T) {
	const exitBeforeFinalSave = 71
	const signal = "TD_SYNTHETIC_CHECKPOINT_CHILD"
	if id := os.Getenv(signal); id != "" {
		if !validSchedule(id) {
			t.Fatal("invalid test id")
		}
		// Run in the parent's empty temporary directory. No normal cleanup,
		// final save, or unlocking takes place in this process.
		unlock, err := claim(id + ".busy")
		if err != nil {
			t.Fatal(err)
		}
		defer unlock()
		db, err := timeline.New("Microsoft Graph")
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		a := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)
		mid, end := a.Add(time.Hour), a.Add(2*time.Hour)
		scope := defender.Scope{From: a.UnixMilli(), To: end.UnixMilli(), Tables: []string{"DeviceEvents"}, Devices: []string{"synthetic.invalid"}}
		db.Info.Tenant = "00000000-0000-0000-0000-000000000001"
		db.Info.Start, db.Info.End, db.Info.Paused = scope.From, scope.To, true
		db.Work.OwnerBinding = strings.Repeat("A", 64)
		db.Work.Request, _ = json.Marshal(scope)
		path := filepath.Join(".", id+".tdcase")
		// Use an absolute path, as the application does.
		path, err = filepath.Abs(path)
		if err != nil {
			t.Fatal(err)
		}
		save := db.Checkpointer(t.Context(), path)
		if err = save(true); err != nil {
			t.Fatal(err)
		}
		j := recoveryJob{RecoveryStatus: RecoveryStatus{ID: id}}
		j.update(db, scope, false)
		if err = j.save("."); err != nil {
			t.Fatal(err)
		}
		raw := []byte(`{"Timestamp":"2026-01-02T12:01:00Z","DeviceName":"synthetic.invalid","ActionType":"Observed"}`)
		if err = db.AddWindow(t.Context(), a, mid, "DeviceEvents", [][]byte{raw}); err != nil {
			t.Fatal(err)
		}
		db.Info.Sources[0].Provider = "Graph hunting"
		if err = save(false); err != nil {
			t.Fatal(err)
		}
		db.Work.Recovery.HuntingAt = time.Now().Add(2 * time.Hour).UnixMilli()
		db.AddSource(timeline.Source{Name: "DeviceEvents", Provider: "Graph hunting", From: mid.Format(time.RFC3339), To: end.Format(time.RFC3339), Issue: "synthetic time limit", Retryable: true})
		if err = save(false); err != nil {
			t.Fatal(err)
		}
		// Simulate the specific point after the interval is durable but before
		// the separate queue index could be refreshed.
		os.Exit(exitBeforeFinalSave)
	}
	id, dir := freshID(), t.TempDir()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "-test.run=^TestAbruptWindowsCheckpointExit$", "-test.count=1")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), signal+"="+id, "LOCALAPPDATA="+dir)
	start := time.Now()
	out, err := cmd.CombinedOutput()
	var stopped *exec.ExitError
	if !errors.As(err, &stopped) || stopped.ExitCode() != exitBeforeFinalSave {
		t.Fatalf("checkpoint helper: %v %s", err, out)
	}
	release, err := claim(filepath.Join(dir, id+".busy"))
	if err != nil {
		t.Fatal("job stayed locked after process exit", err)
	}
	defer release()
	j, err := readRecovery(dir, id)
	if err != nil || j.Rows != 0 || j.Due != 0 {
		t.Fatal("expected the original stale index", err, j.Rows, j.Due)
	}
	db, err := timeline.New("reopen")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	path := filepath.Join(dir, id+".tdcase")
	if err = db.LoadCheckpoint(ctx, path); err != nil {
		t.Fatal(err)
	}
	if db.Info.Rows != 1 || db.Info.Issues != 1 || !db.Info.Paused || !db.Info.Sources[1].Retryable || db.Work.Recovery.HuntingAt < start.Add(2*time.Hour).UnixMilli() {
		t.Fatal("lost evidence, issue or service deadline on process exit", db.Info.Rows, db.Info.Issues, db.Work.Recovery)
	}
	var scope defender.Scope
	if json.Unmarshal(db.Work.Request, &scope) != nil || collectionKey(scope) != j.Key || db.Work.OwnerBinding != j.Owner {
		t.Fatal("recovered the wrong request")
	}
	if err = db.Checkpointer(ctx, path)(true); err != nil {
		t.Fatal(err)
	}
	verify, err := timeline.New("check final")
	if err != nil {
		t.Fatal(err)
	}
	defer verify.Close()
	if err = verify.LoadCheckpoint(ctx, path); err != nil || verify.Info.Rows != 1 || verify.Info.Issues != 1 {
		t.Fatal("replayed records after compaction", err, verify.Info.Rows)
	}
}
