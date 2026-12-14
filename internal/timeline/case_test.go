package timeline

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func caseStore(t *testing.T) *Store {
	t.Helper()
	db, err := New("Imported files")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

const rawSample = `{"Timestamp":"2026-05-01T00:00:00.001Z", "ActionType":"ProcessCreated","FileName":"application.exe","DeviceName":"Example","ReportId":9876543210123456789}`

func importRepeated(t *testing.T) *Store {
	db := caseStore(t)
	path := filepath.Join(t.TempDir(), "trace.jsonl")
	content := []byte(rawSample + "\n" + rawSample + "\n")
	if err := os.WriteFile(path, content, 0600); err != nil {
		t.Fatal(err)
	}
	if err := db.Import(t.Context(), []string{path}, func(string, int, int, int) {}); err != nil {
		t.Fatal(err)
	}
	if err := db.Summarize(); err != nil || db.Info.Duplicates != 1 || db.Info.Sources[0].SHA256 != fmt.Sprintf("%x", sha256.Sum256(content)) {
		t.Fatal(db.Info, err)
	}
	if err := db.Note(2, "keep <case>"); err != nil {
		t.Fatal(err)
	}
	if err := db.Mark(2, true); err != nil {
		t.Fatal(err)
	}
	db.Work.Name = "Case <script>"
	db.Work.Findings = "Observed #2"
	db.Work.Searches["Review"] = Filter{Noted: true}
	return db
}
func TestCasePreservesSourceAndDetectsTampering(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("requires DPAPI")
	}
	db := importRepeated(t)
	path := filepath.Join(t.TempDir(), "example.tdcase")
	if err := db.Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil || bytes.Contains(b, []byte("application.exe")) || bytes.Contains(b, []byte("keep <case>")) {
		t.Fatal("unprotected data", err)
	}
	fresh := caseStore(t)
	if err = fresh.Load(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	page, err := fresh.Query(t.Context(), fresh.Work.Searches["Review"])
	if err != nil || fresh.Work.Name != "Case <script>" || page.Total != 1 || page.Events[0].ID != 2 || !page.Events[0].Duplicate || !page.Events[0].Bookmarked || page.Events[0].Note != "keep <case>" {
		t.Fatal(page, err)
	}
	raw, err := fresh.Raw(2)
	if err != nil || raw != rawSample || page.Events[0].SHA256 != fmt.Sprintf("%x", sha256.Sum256([]byte(raw))) {
		t.Fatal(err, raw)
	}
	page, err = fresh.Query(t.Context(), Filter{Unique: true})
	if err != nil || page.Total != 1 || page.Events[0].ID != 1 {
		t.Fatal(err, page)
	}
	modified := bytes.Clone(b)
	modified[len(modified)-46] ^= 0x80
	for _, bad := range [][]byte{b[:len(b)-1], b[:len(b)-32], modified, append(b, 1)} {
		if err = os.WriteFile(path, bad, 0600); err != nil {
			t.Fatal(err)
		}
		if err = caseStore(t).Load(t.Context(), path); err == nil {
			t.Fatal("damaged case accepted")
		}
	}
}
func TestEvidenceBundleAndReports(t *testing.T) {
	db := importRepeated(t)
	folder := t.TempDir()
	path := filepath.Join(folder, "evidence.zip")
	if err := db.ReportFile(t.Context(), path, "evidence"); err != nil {
		t.Fatal(err)
	}
	f, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	files := map[string]string{}
	for _, z := range f.File {
		r, err := z.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			t.Fatal(err)
		}
		files[z.Name] = string(b)
	}
	if len(files) != 7 {
		t.Fatal("missing package entries")
	}
	var manifest struct{ Version, ApplicationVersion string }
	if err := json.Unmarshal([]byte(files["manifest.json"]), &manifest); err != nil ||
		manifest.Version != "0.2.0" || manifest.ApplicationVersion != ApplicationVersion {
		t.Fatal("missing format or application version", manifest, err)
	}
	for k, v := range files {
		if k != "SHA256SUMS.txt" && !strings.Contains(files["SHA256SUMS.txt"], fmt.Sprintf("%x  %s\n", sha256.Sum256([]byte(v)), k)) {
			t.Fatal("digest mismatch", k)
		}
	}
	if strings.Contains(files["records.jsonl"], "keep") || !strings.Contains(files["annotations.jsonl"], "keep") || strings.Contains(files["technical.html"], "<script>") || !strings.Contains(files["technical.html"], "&lt;case&gt;") {
		t.Fatal("incorrect annotations or escaping")
	}
	var r struct{ Raw, SHA256 string }
	if err = json.Unmarshal([]byte(strings.Split(files["records.jsonl"], "\n")[0]), &r); err != nil || r.Raw != rawSample || r.SHA256 != fmt.Sprintf("%x", sha256.Sum256([]byte(rawSample))) {
		t.Fatal(err, r)
	}
	path = filepath.Join(folder, "executive.html")
	if err = db.ReportFile(t.Context(), path, "executive"); err != nil {
		t.Fatal(err)
	}
	html, _ := os.ReadFile(path)
	if !bytes.Contains(html, []byte("Observed #2")) || bytes.Contains(html, []byte("application.exe")) {
		t.Fatal("executive report scope")
	}
}

func TestCanceledBatchLeavesPreviousRowsAvailable(t *testing.T) {
	db := importRepeated(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	err := db.Batch(ctx, func(add Insert) error {
		row, err := Parse([]byte(rawSample), "trace.jsonl")
		if err != nil {
			return err
		}
		if err = add(row); err != nil {
			return err
		}
		cancel()
		return ctx.Err()
	})
	if err == nil {
		t.Fatal("expected cancellation")
	}
	p, err := db.Query(t.Context(), Filter{})
	if err != nil || p.Total != 2 {
		t.Fatal("lost committed evidence", err, p.Total)
	}
}
