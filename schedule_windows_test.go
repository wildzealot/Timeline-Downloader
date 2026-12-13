package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
	"timeline-downloader/internal/defender"
	"timeline-downloader/internal/timeline"
)

func TestWindowsScheduleDefinition(t *testing.T) {
	now := time.Date(2026, 4, 2, 22, 10, 0, 0, time.UTC)
	next, err := firstDaily(now, "06:30")
	if err != nil || next.Sub(now) != 8*time.Hour+20*time.Minute {
		t.Fatal(next, err)
	}
	if _, err = firstDaily(now, "25:02"); err == nil {
		t.Fatal("invalid time")
	}
	if _, err = taskDefinition("../bad", now); err == nil {
		t.Fatal("invalid id")
	}
	id := freshID()
	def, err := taskDefinition(id, next)
	if err != nil || !strings.Contains(def, "InteractiveToken") || !strings.Contains(def, "LeastPrivilege") || !strings.Contains(def, "--daily "+id) || strings.Contains(def, "Password") || strings.Contains(def, "<Hidden>true") {
		t.Fatal("invalid principal, visibility or command", err)
	}
	if os.Getenv("TD_VALIDATE_TASK") != "1" {
		return
	}
	// TASK_VALIDATE_ONLY checks the scheduler's schema without creating a task.
	if err = scheduler(func(_ *ole.IDispatch, folder *ole.IDispatch) error {
		v, e := oleutil.CallMethod(folder, "RegisterTask", taskName(id), def, 1, nil, nil, 3, nil)
		if e == nil && v != nil {
			v.Clear()
		}
		return e
	}); err != nil {
		t.Fatal("Windows rejected definition", err)
	}
}

func jobFixture(t *testing.T) (string, dailyJob, time.Time) {
	t.Helper()
	t.Setenv("LOCALAPPDATA", t.TempDir())
	dir, err := library()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Millisecond)
	s, err := timeline.New("Microsoft Graph")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	req := defender.Scope{Devices: []string{"sample.invalid"}, Tables: []string{"DeviceEvents"}, Extended: true, From: now.Add(-48 * time.Hour).UnixMilli(), To: now.Add(-24 * time.Hour).UnixMilli()}
	who := defender.DailyIdentity{App: "aaaa1111-1111-1111-1111-111111111111", Tenant: "bbbb2222-2222-2222-2222-222222222222", Binding: strings.Repeat("A", 64)}
	s.Work.Request, _ = json.Marshal(req)
	s.Work.OwnerBinding = who.Binding
	s.Info.Start, s.Info.End, s.Info.Tenant = req.From, req.To, who.Tenant
	j := dailyJob{DailyStatus: DailyStatus{ID: freshID(), Name: "Test only", At: "08:00", State: "Scheduled", Through: req.To}, Identity: who, Scope: scopeHash(req)}
	j.Executable, _ = os.Executable()
	if err = installJob(t.Context(), dir, j, now, s.Save, func(string, time.Time) error { return errors.New("policy") }); err == nil {
		t.Fatal("failed enrollment succeeded")
	}
	if entries, _ := os.ReadDir(dir); len(entries) > 0 {
		t.Fatal("incomplete enrollment left files", entries)
	}
	if err = installJob(t.Context(), dir, j, now, s.Save, func(string, time.Time) error { return nil }); err != nil {
		t.Fatal(err)
	}
	wrong := who
	wrong.Binding = strings.Repeat("B", 64)
	if _, err = scheduleScope(s, wrong, now); err == nil {
		t.Fatal("account changed")
	}
	if _, err = scheduleScope(s, who, now.Add(31*24*time.Hour)); err == nil {
		t.Fatal("stale source")
	}
	if _, err = scheduleScope(s, who, now); err != nil {
		t.Fatal(err)
	}
	return dir, j, now
}
func TestClosedCaseDailyUpdate(t *testing.T) {
	dir, j, now := jobFixture(t)
	path := j.name(dir) + ".tdcase"
	for _, ext := range []string{".tdcase", ".schedule"} {
		b, err := os.ReadFile(j.name(dir) + ext)
		if err != nil || strings.Contains(string(b), "sample.invalid") || strings.Contains(string(b), j.Identity.Binding) {
			t.Fatal("unprotected schedule")
		}
	}
	attempts := 0
	update := func(ctx context.Context, who defender.DailyIdentity, req defender.Scope, db *timeline.Store) error {
		attempts++
		if who != j.Identity || req.From != j.Through || req.To != now.Add(-30*time.Minute).UnixMilli() {
			t.Fatal("time or identity drift")
		}
		if _, err := claim(j.name(dir) + ".run"); err == nil {
			t.Fatal("concurrent update allowed")
		}
		db.Info.End = req.To
		db.Work.Request, _ = json.Marshal(req)
		return db.AddWindow(ctx, time.UnixMilli(req.From), time.UnixMilli(req.To), "DeviceEvents", [][]byte{[]byte(`{"Timestamp":"` + time.UnixMilli(req.From).UTC().Format(time.RFC3339Nano) + `","DeviceName":"sample.invalid","ActionType":"FileCreated"}`)})
	}
	if err := executeJob(dir, j.ID, now, update); err != nil {
		t.Fatal(err)
	}
	if err := executeJob(dir, j.ID, now, update); err != nil || attempts != 1 {
		t.Fatal("repeated interval", err)
	}
	updated, err := readJob(dir, j.ID)
	if err != nil || updated.Added != 1 || updated.Through != now.Add(-30*time.Minute).UnixMilli() {
		t.Fatal(updated, err)
	}
	// Simulate losing power after the encrypted case was replaced but
	// before its matching schedule metadata made it to disk.
	if err := j.save(dir); err != nil {
		t.Fatal(err)
	}
	if err := executeJob(dir, j.ID, now, update); err != nil || attempts != 1 {
		t.Fatal("replayed a committed interval", err)
	}
	recovered, err := readJob(dir, j.ID)
	if err != nil || recovered.DailyStatus != updated.DailyStatus {
		t.Fatal("did not recover the committed status", err)
	}
	db, _ := timeline.New("reopen")
	defer db.Close()
	if err = db.Load(t.Context(), path); err != nil || db.Info.Rows != 1 {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(path)
	if err = executeJob(dir, j.ID, now.Add(24*time.Hour), func(_ context.Context, _ defender.DailyIdentity, _ defender.Scope, db *timeline.Store) error {
		db.Info.Issues = 1
		return nil
	}); err == nil {
		t.Fatal("saved an incomplete update")
	}
	after, _ := os.ReadFile(path)
	if string(before) != string(after) {
		t.Fatal("failed update replaced previous snapshot")
	}
	if err = executeJob(dir, j.ID, now.Add(2*24*time.Hour), update); err != nil || attempts != 1 {
		t.Fatal("failed to pause")
	}
	a := &App{ctx: t.Context()}
	statuses, err := a.Schedules()
	if err != nil || len(statuses) != 1 || statuses[0].State != "Paused" {
		t.Fatal(statuses, err)
	}
	if a.RemoveLocal(filepath.Base(path)) == nil {
		t.Fatal("deleted scheduled snapshot")
	}
}

func TestChangedUpdateDoesNotReplaceCase(t *testing.T) {
	dir, j, now := jobFixture(t)
	path := j.name(dir) + ".tdcase"
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	err = executeJob(dir, j.ID, now, func(_ context.Context, _ defender.DailyIdentity, req defender.Scope, db *timeline.Store) error {
		req.Devices = []string{"changed.invalid"}
		db.Info.End = req.To
		db.Work.Request, _ = json.Marshal(req)
		return nil
	})
	after, readErr := os.ReadFile(path)
	if err == nil || readErr != nil || string(before) != string(after) {
		t.Fatal("saved an update with an unexpected scope", err, readErr)
	}
}
func TestJobPauseAndIdentity(t *testing.T) {
	dir, j, now := jobFixture(t)
	other := j.Identity
	other.Tenant = "another"
	if err := pauseAccount(other); err != nil || j.paused(dir) {
		t.Fatal("cross-tenant pause", err)
	}
	if err := pauseAccount(j.Identity); err != nil || !j.paused(dir) {
		t.Fatal("disconnect did not pause", err)
	}
	if err := executeJob(dir, j.ID, now, nil); err != nil {
		t.Fatal(err)
	}
	if err := executeJob(dir, "..", now, nil); err == nil {
		t.Fatal("accepted invalid reference")
	}
	if err := os.Remove(j.name(dir) + ".stop"); err != nil {
		t.Fatal(err)
	}
	j.Scope = [32]byte{}
	if err := j.save(dir); err != nil {
		t.Fatal(err)
	}
	if err := executeJob(dir, j.ID, now, nil); err == nil {
		t.Fatal("accepted altered scope")
	}
}
