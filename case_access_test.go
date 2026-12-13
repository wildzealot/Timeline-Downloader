package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"timeline-downloader/internal/defender"
	"timeline-downloader/internal/timeline"
)

func TestNotebookCaseAccess(t *testing.T) {
	base := t.TempDir()
	t.Setenv("LOCALAPPDATA", base)
	db, err := timeline.New("Microsoft Graph")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.Info.Tenant = "directory"
	db.Work.Request, _ = json.Marshal(defender.Scope{Devices: []string{"example.invalid"}})
	a := &App{ctx: t.Context(), store: db}
	for _, method := range []string{"windows", "browser"} {
		db.Work.OwnerBinding = strings.Repeat("A", 64)
		if method == "browser" {
			db.Work.OwnerBinding = "browser:" + db.Work.OwnerBinding
		}
		a.client = nil
		offline, err := a.Notebook()
		if err != nil || offline.CaseMethod != method || offline.LiveIssue != "" || !offline.CanResume || offline.Schedulable {
			t.Fatal("offline case must explain how to reconnect", err)
		}
		a.client = &defender.Client{Tenant: db.Info.Tenant}
		other, err := a.Notebook()
		if err != nil || !strings.Contains(other.LiveIssue, "Sign-in mismatch") || other.Schedulable {
			t.Fatal("wrong analyst was not warned", err)
		}
		exposed, _ := json.Marshal(other)
		if strings.Contains(string(exposed), db.Work.OwnerBinding) {
			t.Fatal("sent the owner fingerprint to the view")
		}
		if _, err := a.Resume(false); err == nil || err.Error() != other.LiveIssue {
			t.Fatal("resume did not enforce the displayed guidance", err)
		}
		if _, err := os.Stat(filepath.Join(base, "Timeline Downloader", "Collections")); !os.IsNotExist(err) {
			t.Fatal("created recovery storage for another analyst", err)
		}
	}
	db.Work.OwnerBinding = ""
	legacy, err := a.Notebook()
	if err != nil || legacy.CaseMethod != "" || legacy.Schedulable || legacy.LiveIssue != "" {
		t.Fatal("legacy access changed", err)
	}
}
