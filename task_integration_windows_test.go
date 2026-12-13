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

// Only the Go test binary accepts this synthetic update. It has no path to
// the Microsoft client or the analyst's actual Collections directory.
func TestMain(m *testing.M) {
	if len(os.Args) == 3 && os.Args[1] == "--daily" {
		id := os.Args[2]
		if !validSchedule(id) || runFixtureTask(id) != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func fixtureFolder(id string) string {
	return filepath.Join(os.TempDir(), "timeline-scheduler-test-"+id)
}

func fixtureIdentity() defender.DailyIdentity {
	return defender.DailyIdentity{Tenant: "bbbb2222-2222-2222-2222-222222222222", App: "aaaa1111-1111-1111-1111-111111111111", Binding: strings.Repeat("A", 64)}
}

func runFixtureTask(id string) error {
	dir := fixtureFolder(id)
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return errSchedule
	}
	return executeJob(dir, id, time.Now(), func(ctx context.Context, who defender.DailyIdentity, scope defender.Scope, db *timeline.Store) error {
		if who != fixtureIdentity() || len(scope.Devices) != 1 || scope.Devices[0] != "scheduler.invalid" ||
			scope.From != db.Info.End || scope.Boundary != scope.From || db.Info.Rows != 1 {
			return errSchedule
		}
		from, to := time.UnixMilli(scope.From).UTC(), time.UnixMilli(scope.To).UTC()
		event := []byte(`{"DeviceName":"scheduler.invalid","Timestamp":"` + from.Format(time.RFC3339Nano) + `","ActionType":"ScheduledExample"}`)
		if err := db.AddWindow(ctx, from, to, "DeviceEvents", [][]byte{event}); err != nil {
			return err
		}
		db.Info.Sources[1].Provider = "Graph hunting"
		db.Info.End = scope.To
		db.Work.Request, err = json.Marshal(scope)
		return err
	})
}

func fixtureTaskExists(id string) (bool, error) {
	found := false
	err := scheduler(func(_ *ole.IDispatch, folder *ole.IDispatch) error {
		task, err := oleutil.CallMethod(folder, "GetTask", taskName(id))
		if err == nil {
			task.Clear()
			found = true
			return nil
		}
		if taskNotFound(err) {
			return nil
		}
		return err
	})
	return found, err
}

func TestTaskRemovalErrors(t *testing.T) {
	for _, err := range []error{nil, ole.NewError(0x80070005), ole.NewError(0x80020009), errors.New("access denied")} {
		if taskNotFound(err) {
			t.Fatalf("incorrectly treated %v as a missing task", err)
		}
	}
	if !taskNotFound(ole.NewError(0x80070002)) {
		t.Fatal("missing task was not recognized")
	}
}

// Opt in on an interactive Windows workstation. This is the normal task
// definition with one permitted occurrence and automatic expiration. The
// application itself is closed while a new process handles the update.
func TestWindowsTaskRoundTrip(t *testing.T) {
	if os.Getenv("TD_TEST_SCHEDULE") != "1" {
		t.Skip("set TD_TEST_SCHEDULE=1 to run a temporary Windows task")
	}
	ctx := t.Context()
	id := freshID()
	dir := fixtureFolder(id)
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, ext := range []string{".schedule", ".tdcase", ".stop"} {
			if err := os.Remove(filepath.Join(dir, id+ext)); err != nil && !os.IsNotExist(err) {
				t.Error(err)
			}
		}
		if err := os.Remove(dir); err != nil {
			t.Error(err)
		}
	})
	db, err := timeline.New("Microsoft Graph")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Now().Truncate(time.Second)
	from, to := now.UTC().Add(-48*time.Hour), now.UTC().Add(-24*time.Hour)
	scope := defender.Scope{Devices: []string{"scheduler.invalid"}, Tables: []string{"DeviceEvents"}, From: from.UnixMilli(), To: to.UnixMilli(), Extended: true}
	who := fixtureIdentity()
	db.Work.Request, _ = json.Marshal(scope)
	db.Work.OwnerBinding = who.Binding
	db.Info.Start, db.Info.End, db.Info.Tenant = scope.From, scope.To, who.Tenant
	event := []byte(`{"DeviceName":"scheduler.invalid","Timestamp":"` + from.Format(time.RFC3339Nano) + `","ActionType":"FirstExample"}`)
	if err := db.AddWindow(ctx, from, to, "DeviceEvents", [][]byte{event}); err != nil {
		t.Fatal(err)
	}
	db.Info.Sources[0].Provider = "Graph hunting"
	db.Work.Findings = "Synthetic evidence only"
	first := now.Add(12 * time.Second)
	j := dailyJob{DailyStatus: DailyStatus{ID: id, Name: "Temporary offline test", At: first.Format("15:04"), State: "Scheduled", Through: scope.To}, Identity: who, Scope: scopeHash(scope)}
	j.Executable, err = os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	register := func(id string, at time.Time) error {
		def, err := taskDefinition(id, at)
		if err != nil {
			return err
		}
		end := at.Add(2 * time.Minute).Format("2006-01-02T15:04:05")
		def = strings.Replace(def, "</StartBoundary>", "</StartBoundary><EndBoundary>"+end+"</EndBoundary>", 1)
		def = strings.Replace(def, "<Hidden>", "<DeleteExpiredTaskAfter>PT1M</DeleteExpiredTaskAfter><Hidden>", 1)
		def = strings.Replace(def, "PT3H", "PT1M", 1)
		if !strings.Contains(def, "<EndBoundary>") || !strings.Contains(def, "<DeleteExpiredTaskAfter>") {
			return errors.New("missing fixture expiration")
		}
		return registerDailyTask(id, def)
	}
	if err := installJob(ctx, dir, j, first, db.Save, register); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := removeSchedule(id); err != nil {
			t.Errorf("remove temporary task %s: %v", taskName(id), err)
		}
		if exists, err := fixtureTaskExists(id); err != nil || exists {
			t.Errorf("could not confirm temporary task removal: %v", err)
		} else {
			t.Log("Verified Windows task removal")
		}
	})
	if exists, err := fixtureTaskExists(id); !exists || err != nil {
		t.Fatal("registration not confirmed", err)
	}
	t.Log("Temporary Windows task registered, waiting for the clock trigger")
	for deadline := first.Add(time.Minute); ; time.Sleep(300 * time.Millisecond) {
		latest, err := readJob(dir, id)
		if err != nil || latest.State != "Scheduled" {
			t.Fatal("scheduled update failed", err, latest.Message)
		}
		if latest.Last > 0 {
			if latest.Through <= j.Through || latest.Added != 1 || latest.Through != latest.Last-30*60*1000 {
				t.Fatal("unexpected update interval or count")
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("Windows did not complete the synthetic update in time")
		}
	}
	if err := stopJob(dir, id); err != nil {
		t.Fatal("could not stop schedule", err)
	}
	for _, ext := range []string{".stop", ".schedule"} {
		if _, err := os.Lstat(j.name(dir) + ext); !os.IsNotExist(err) {
			t.Fatal("schedule metadata was not removed", ext, err)
		}
	}
	if exists, err := fixtureTaskExists(id); err != nil || exists {
		t.Fatal("stop did not remove task", err)
	}
	reopened, err := timeline.New("Verification")
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if err := reopened.Load(ctx, j.name(dir)+".tdcase"); err != nil || reopened.Info.Rows != 2 ||
		reopened.Work.Findings != db.Work.Findings || reopened.Info.Duplicates != 0 || db.Info.Rows != 1 || db.Info.End != scope.To {
		t.Fatal("encrypted copy or original case mismatch", err)
	}
	t.Log("Separate Windows process advanced the encrypted copy by one event and preserved the original")
}
