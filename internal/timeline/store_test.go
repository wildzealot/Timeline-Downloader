package timeline

import (
	"compress/gzip"
	"context"
	"encoding/csv"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func workspace(t *testing.T) *Store {
	t.Helper()
	s, err := New("Imported files")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func testFile(t *testing.T, dir, name, data string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func sink(string, int, int, int) {}

func TestImportInvestigateExport(t *testing.T) {
	ctx := t.Context()
	s := workspace(t)
	dir := t.TempDir()
	a := testFile(t, dir, "original.jsonl", "\ufeff"+`{"ActionTimeIsoString":"2026-03-03T05:00:00.0000001-05:00","ComputerDnsName":"First","ActionType":"ProcessCreated","FileName":"test.exe","ReportId":9007199254740993}
garbage
{"Timestamp":"2026-03-03T10:00:00.0000002Z","AccountUpn":"alex@example.com","ActionType":"LogonSuccess"}
{"Timestamp":"yesterday","ActionType":"RegistryValueSet"}
`)
	b := testFile(t, dir, "events.csv", "Timestamp,Device Name,Action type,Details\r\n\"Mar 3, 2026 12:00:01 PM\",PC-5,FileCreated,\"=x,y\"\r\n1,wrong\r\n")
	if err := s.Import(ctx, []string{a, b}, sink); err != nil {
		t.Fatal(err)
	}
	if s.Info.Rows != 4 || s.Info.Skipped != 2 || s.Info.Undated != 1 || s.Info.Issues != 0 {
		t.Fatalf("%+v", s.Info)
	}
	all := Filter{Size: 10}
	p, err := s.Query(ctx, all)
	if err != nil || p.Total != 4 || len(p.Events) != 4 {
		t.Fatal(p, err)
	}
	if p.Events[0].Device != "PC-5" || p.Events[1].Kind != "Sign-in" || p.Events[2].Device != "First" || p.Events[3].Time != "" {
		t.Fatal(p.Events)
	}
	plotted := 0
	for _, bin := range p.Bins {
		for _, count := range bin {
			plotted += count
		}
	}
	if plotted != 3 {
		t.Fatalf("plotted %d", plotted)
	}
	f := Filter{Search: "process created", Device: "fir", Kind: "Process", Size: 8}
	p, err = s.Query(ctx, f)
	if err != nil || p.Total != 1 {
		t.Fatal(p, err)
	}
	id := p.Events[0].ID
	if err = s.Mark(id, true); err != nil {
		t.Fatal(err)
	}
	r, err := s.Raw(id)
	if err != nil || !strings.Contains(r, "9007199254740993") {
		t.Fatal(r, err)
	}
	p, err = s.Query(ctx, Filter{Search: "%_", Size: 8})
	if err != nil || p.Total != 0 {
		t.Fatal("search must be literal", err)
	}
	p, err = s.Query(ctx, Filter{Account: "alex@", Size: 8})
	if err != nil || p.Total != 1 {
		t.Fatal(p, err)
	}
	for _, ext := range []string{"jsonl.gz", "jsonl"} {
		out := filepath.Join(dir, "selected."+ext)
		n, err := s.Export(ctx, out, ext, Filter{Marked: true})
		if err != nil || n != 1 {
			t.Fatal(n, err)
		}
		again := workspace(t)
		if err = again.Import(ctx, []string{out}, sink); err != nil {
			t.Fatal(err)
		}
		raw, err := again.Raw(1)
		if err != nil || r != raw {
			t.Fatal(raw, err)
		}
	}
	out := filepath.Join(dir, "all.csv")
	if n, err := s.Export(ctx, out, "csv", Filter{Size: 1, Page: 2}); err != nil || n != 4 {
		t.Fatal(n, err)
	}
	bytes, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	data, err := csv.NewReader(strings.NewReader(string(bytes))).ReadAll()
	if err != nil || len(data) != 5 || data[1][3] != "'=x,y" || data[3][7] != "true" {
		t.Fatal(data, err)
	}
	if _, err = s.Export(ctx, out, "json", all); err == nil {
		t.Fatal("wrong extension accepted")
	}
	out = filepath.Join(dir, "coverage.json")
	if _, err = s.Export(ctx, out, "json", all); err != nil {
		t.Fatal(err)
	}
	report, err := os.ReadFile(out)
	if err != nil || !json.Valid(report) || strings.Contains(string(report), "test.exe") {
		t.Fatal(err)
	}
}

func TestImportFailureIsolationAndCancellation(t *testing.T) {
	s := workspace(t)
	dir := t.TempDir()
	one := testFile(t, dir, "a.jsonl", `{"ActionType":"FileCreated","FileName":"q"}`)
	bad := testFile(t, dir, "b.jsonl.gz", "")
	f, _ := os.Create(bad)
	gz := gzip.NewWriter(f)
	gz.Write([]byte("{\"ActionType\":\"FileCreated\"}\n"))
	gz.Close()
	f.Close()
	info, _ := os.Stat(bad)
	os.Truncate(bad, info.Size()-3)
	if err := s.Import(t.Context(), []string{one, bad}, sink); err != nil {
		t.Fatal(err)
	}
	if s.Info.Rows != 1 || s.Info.Issues != 1 || s.Info.Sources[1].Rows != 0 || s.Info.CategoryCounts["File"] != 1 {
		t.Fatal(s.Info)
	}
	p, err := s.Query(t.Context(), Filter{})
	if err != nil || p.Total != 1 {
		t.Fatal(p, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err = s.Export(ctx, one, "jsonl", Filter{}); err == nil {
		t.Fatal("expected cancellation")
	}
	v, _ := os.ReadFile(one)
	if !strings.Contains(string(v), "FileName") {
		t.Fatal("overwrote original after cancellation")
	}
	if err = workspace(t).Import(t.Context(), []string{bad}, sink); err == nil {
		t.Fatal("accepted damaged file")
	}
}

func TestSampleBoundsAndPages(t *testing.T) {
	s := workspace(t)
	if err := s.Sample(t.Context()); err != nil {
		t.Fatal(err)
	}
	p, err := s.Query(t.Context(), Filter{Size: 8})
	if err != nil || p.Total != 2184 || p.Pages != 273 || len(p.Bins) != 96 || p.Events[0].Detail != "msedge.exe" {
		t.Fatal(p.Total, p.Pages, err)
	}
	end := p.End
	mid := p.Start + 12*time.Hour.Milliseconds()
	a, err := s.Query(t.Context(), Filter{To: mid, Size: 8, Ascending: true})
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.Query(t.Context(), Filter{From: mid, To: end, Size: 8})
	if err != nil || a.Total+b.Total != 2184 || a.Total == 0 || b.Total == 0 {
		t.Fatal(a.Total, b.Total, err)
	}
}
