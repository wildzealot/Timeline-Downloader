//go:build windows

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"timeline-downloader/internal/defender"
	"timeline-downloader/internal/timeline"
)

func TestRestartFromEncryptedInterval(t *testing.T) {
	dir, j, now := jobFixture(t)
	path := filepath.Join(dir, freshID()+".tdcase")
	db, _ := timeline.New("Microsoft Graph")
	if err := db.Load(t.Context(), j.name(dir)+".tdcase"); err != nil {
		t.Fatal(err)
	}
	db.Info.Paused = true
	write := db.Checkpointer(t.Context(), path)
	if err := write(true); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		a := now.Add(time.Duration(i-48) * time.Hour)
		raw := fmt.Appendf(nil, `{"Timestamp":"%s","DeviceName":"sample.invalid","ActionType":"Observed"}`, a.Format(time.RFC3339Nano))
		if err := db.AddWindow(t.Context(), a, a.Add(time.Hour), "DeviceEvents", [][]byte{raw}); err != nil {
			t.Fatal(err)
		}
		db.Info.Sources[i].Provider = "Graph hunting"
		if err := write(false); err != nil {
			t.Fatal(err)
		}
	}
	db.Work.Recovery.HuntingAt = now.Add(2 * time.Hour).UnixMilli()
	db.AddSource(timeline.Source{Name: "DeviceEvents", Provider: "Graph hunting", Issue: "service busy", Retryable: true})
	if err := write(false); err != nil {
		t.Fatal(err)
	}
	db.Close()
	// Simulate losing the process before a final save or a normal shutdown.
	parts, _ := filepath.Glob(path + ".*.interval")
	if len(parts) != 4 {
		t.Fatal(parts)
	}
	for _, file := range append(parts, path) {
		data, err := os.ReadFile(file)
		if err != nil || bytes.Contains(data, []byte("sample.invalid")) || bytes.Contains(data, []byte("service busy")) {
			t.Fatal("unprotected checkpoint", err)
		}
	}
	open := func() (*timeline.Store, error) {
		next, _ := timeline.New("reopen")
		t.Cleanup(func() { next.Close() })
		return next, next.LoadCheckpoint(t.Context(), path)
	}
	recovered, err := open()
	if err != nil || recovered.Info.Rows != 3 || recovered.Info.Issues != 1 || recovered.Work.Recovery.HuntingAt != now.Add(2*time.Hour).UnixMilli() || !recovered.Info.Paused {
		t.Fatal(err, recovered.Info)
	}
	data, _ := os.ReadFile(parts[0])
	data[len(data)/2] ^= 1
	if err = os.WriteFile(parts[0], data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = open(); err == nil {
		t.Fatal("accepted modified interval")
	}
	if err = recovered.Checkpointer(t.Context(), path)(true); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(parts[0], data, 0600); err != nil {
		t.Fatal(err)
	}
	if saved, e := open(); e != nil || saved.Info.Rows != 3 {
		t.Fatal("replayed a superseded generation", e)
	}
}

func TestStreamFolderIsolationAndGrowth(t *testing.T) {
	dir, folder := t.TempDir(), t.TempDir()
	root, err := os.OpenRoot(folder)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	w := &streamWatch{status: StreamStatus{ID: freshID(), Active: true}}
	snapshot := filepath.Join(dir, w.status.ID+".tdcase")
	event := `{"tenantId":"00000000-0000-0000-0000-000000000001","time":"2026-02-03T00:00:00Z","category":"AdvancedHunting-DeviceNetworkEvents","properties":{"Timestamp":"2026-01-02T10:12:13Z","DeviceName":"synthetic.example","RemoteIP":"192.0.2.12"}}`
	put := func(name, value string) {
		if err := os.WriteFile(filepath.Join(folder, name), []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
		w.scan(t.Context(), root, dir)
	}
	put("PT1H.json", event)
	if w.status.Rows != 1 {
		t.Fatal(w.status)
	}
	put("PT1H.json", event+"\n"+strings.Replace(event, ".12\"", ".13\"", 1))
	if w.status.Rows != 2 {
		t.Fatal(w.status)
	}
	put("events.jsonl", `{"records":[`+strings.Replace(event, "DeviceNetworkEvents", "DeviceFileEvents", 1)+","+strings.Replace(event, "DeviceNetworkEvents", "DeviceRegistryEvents", 1)+"]}")
	if w.status.Rows != 4 || w.status.Files != 2 {
		t.Fatal(w.status)
	}
	before, err := os.ReadFile(snapshot)
	if err != nil || bytes.Contains(before, []byte("synthetic.example")) {
		t.Fatal("unencrypted snapshot", err)
	}
	w.scan(t.Context(), root, dir)
	put("wrong.json", strings.Replace(event, "000000000001", "000000000002", 1))
	if !strings.Contains(w.status.Message, "mixed Microsoft directories") {
		t.Fatal(w.status)
	}
	put("wrong.json", "{")
	after, _ := os.ReadFile(snapshot)
	if !bytes.Equal(before, after) {
		t.Fatal("bad input overwrote the last good case")
	}
	s, _ := timeline.New("stream")
	defer s.Close()
	if err = s.Load(t.Context(), snapshot); err != nil || s.Info.CategoryCounts["Network"] != 2 || s.Info.CategoryCounts["File"] != 1 || s.Info.CategoryCounts["Registry"] != 1 {
		t.Fatal(err, s.Info)
	}
	if raw, e := s.Raw(1); e != nil || raw != event {
		t.Fatal("original envelope changed", e)
	}
	if s.Info.Start != time.Date(2026, 1, 2, 10, 12, 13, 0, time.UTC).UnixMilli() {
		t.Fatal("used receipt time", s.Info.Start)
	}
}

func TestScheduledRecoveryPinsInterval(t *testing.T) {
	dir, j, now := jobFixture(t)
	j.At = now.Add(12 * time.Hour).Format("15:04")
	if err := j.save(dir); err != nil {
		t.Fatal(err)
	}
	path := j.name(dir) + ".tdcase"
	original, _ := os.ReadFile(path)
	due := now.Add(2 * time.Hour)
	attempts := 0
	update := func(ctx context.Context, who defender.DailyIdentity, req defender.Scope, s *timeline.Store) error {
		attempts++
		if req.From != j.Through || req.To != now.Add(-ingestionDelay).UnixMilli() {
			t.Fatal("shifted interval", req)
		}
		start, end := time.UnixMilli(req.From).UTC(), time.UnixMilli(req.To).UTC()
		mid := start.Add(time.Hour)
		if attempts == 1 {
			s.Info.End = req.To
			s.Work.Request, _ = json.Marshal(req)
			raw := fmt.Appendf(nil, `{"Timestamp":"%s","DeviceName":"sample.invalid","ActionType":"Observed"}`, start.Format(time.RFC3339Nano))
			if err := s.AddWindow(ctx, start, mid, "DeviceEvents", [][]byte{raw}); err != nil {
				return err
			}
			s.Info.Paused = true
			s.Work.Recovery.HuntingAt = due.UnixMilli()
			return nil
		}
		if s.Info.Rows != 1 || s.Work.Recovery.HuntingAt != due.UnixMilli() {
			t.Fatal("lost partial work")
		}
		s.Info.Paused = false
		s.Work.Recovery = timeline.Recovery{}
		return s.AddWindow(ctx, mid, end, "DeviceEvents", nil)
	}
	if err := executeJob(dir, j.ID, now, update); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(path)
	pending, err := readJob(dir, j.ID)
	if err != nil || pending.State != "Waiting" || pending.Through != j.Through || pending.PendingRows != 1 || !bytes.Equal(original, after) {
		t.Fatal(err, pending.DailyStatus)
	}
	if err = executeJob(dir, j.ID, due.Add(-time.Millisecond), update); err != nil || attempts != 1 {
		t.Fatal("early retry", err)
	}
	if err = executeJob(dir, j.ID, due, update); err != nil {
		t.Fatal(err)
	}
	if err = executeJob(dir, j.ID, due.Add(15*time.Minute), update); err != nil {
		t.Fatal(err)
	}
	done, err := readJob(dir, j.ID)
	if err != nil || attempts != 2 || done.State != "Scheduled" || done.Added != 1 || done.Through != now.Add(-ingestionDelay).UnixMilli() {
		t.Fatal(err, attempts, done.DailyStatus)
	}
	if _, err = os.Stat(j.name(dir) + ".partial"); !os.IsNotExist(err) {
		t.Fatal("partial still present")
	}
}

func TestQueueIdentityPauseAndDeduplication(t *testing.T) {
	dir, j, now := jobFixture(t)
	queued := recoveryJob{RecoveryStatus: RecoveryStatus{ID: freshID(), State: "Waiting", Name: "sample.invalid", Due: now.Add(time.Hour).UnixMilli()}, Owner: j.Identity.Binding, Tenant: j.Identity.Tenant, From: 1, To: 2}
	if err := queued.save(dir); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(dir, queued.ID+".queue"))
	if strings.Contains(string(data), queued.Owner) || strings.Contains(string(data), queued.Name) {
		t.Fatal("plaintext queue")
	}
	a := &App{ctx: t.Context()}
	jobs, e := a.Recoveries()
	if e != nil || len(jobs) != 1 || jobs[0].State != "Reconnect" {
		t.Fatal(e, jobs)
	}
	if a.RecoveryAction("../x", "pause") == nil || a.RecoveryAction(queued.ID, "dismiss") == nil {
		t.Fatal("invalid queue control")
	}
	for _, action := range []string{"pause", "resume", "pause", "dismiss"} {
		if e = a.RecoveryAction(queued.ID, action); e != nil {
			t.Fatal(action, e)
		}
		jobs, e = a.Recoveries()
		if e != nil || action == "pause" && jobs[0].State != "Paused" || action == "dismiss" && len(jobs) != 0 {
			t.Fatal(e, jobs)
		}
	}
	s := defender.Scope{Devices: []string{"h1", "h2"}, Tables: []string{"DeviceEvents", "DeviceNetworkEvents"}}
	b := defender.Scope{Devices: []string{"H2", "H1"}, Details: true, Tables: []string{"DeviceNetworkEvents", "DeviceEvents"}}
	if collectionKey(s) != collectionKey(b) {
		t.Fatal("equivalent targets received different keys")
	}
	release, err := gateCollection(dir, "", nil, s)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if unlock, err := gateCollection(dir, "", nil, b); err == nil {
		unlock()
		t.Fatal("concurrent duplicate collection accepted")
	}
}
