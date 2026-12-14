package timeline

import (
	"fmt"
	"maps"
	"path/filepath"
	"runtime"
	"testing"
)

var testCategories = []string{"Process", "Network", "File", "Sign-in", "Registry", "Other", "Alert"}

func checkCategoryRows(t *testing.T, s *Store, each int) {
	t.Helper()
	for _, kind := range testCategories {
		p, err := s.Query(t.Context(), Filter{Kind: kind, Size: 10})
		if p.CategoryCounts[kind] != each || s.Info.CategoryCounts[kind] != each {
			t.Errorf("missing %s counts on page or in report: %v / %v", kind, p.CategoryCounts, s.Info.CategoryCounts)
		}
		if err != nil || p.Total != each || len(p.Events) != each {
			t.Errorf("%s: got %d events, want %d (error %v)", kind, p.Total, each, err)
		}
		for _, e := range p.Events {
			if e.Kind != kind {
				t.Errorf("wrong category %q in %s", e.Kind, kind)
			}
		}
	}
}

func TestCategoryImportAndReopen(t *testing.T) {
	dir := t.TempDir()
	// The spreadsheet includes a category even when the description alone
	// is ambiguous, or the original alert ID has been left out.
	data := "Timestamp,ActionType,Category,Details,DeviceName,AccountName,Source,Bookmarked\r\n"
	for _, kind := range testCategories {
		data += fmt.Sprintf("2026-05-01T10:00:00Z,Process activity,%s,Example,HOST,A,events.jsonl,false\r\n", kind)
	}
	s := workspace(t)
	if err := s.Import(t.Context(), []string{testFile(t, dir, "summary.csv", data)}, sink); err != nil {
		t.Fatal(err)
	}
	checkCategoryRows(t, s, 1)
	for _, format := range []string{"csv", "jsonl.gz"} {
		path := filepath.Join(dir, "again."+format)
		if n, err := s.Export(t.Context(), path, format, Filter{}); err != nil || n != len(testCategories) {
			t.Fatal(n, err)
		}
		again := workspace(t)
		if err := again.Import(t.Context(), []string{path}, sink); err != nil {
			t.Fatal(err)
		}
		checkCategoryRows(t, again, 1)
	}
	if runtime.GOOS == "windows" {
		path := filepath.Join(dir, "mixed.tdcase")
		// Simulate the header of a case written before category counts.
		s.Info.CategoryCounts = nil
		if err := s.Save(t.Context(), path); err != nil {
			t.Fatal(err)
		}
		reopened := workspace(t)
		if err := reopened.Load(t.Context(), path); err != nil {
			t.Fatal(err)
		}
		checkCategoryRows(t, reopened, 1)
	}
}

func TestCategorySourceHints(t *testing.T) {
	for _, tc := range []struct{ source, raw, want string }{
		{"mixed.jsonl", `{"ActionType":"Process activity","$table":"DeviceNetworkEvents"}`, "Network"},
		{"mixed.jsonl", `{"ActionType":"Read","TableName":"DeviceFileEvents","InitiatingProcessFileName":"app.exe"}`, "File"},
		{"mixed.jsonl", `{"ActionType":"Success","Source":"DeviceLogonEvents"}`, "Sign-in"},
		{"mixed.jsonl", `{"ActionType":"ValueSet","Type":"DeviceRegistryEvents"}`, "Registry"},
		{"mixed.jsonl", `{"ActionType":"PowerShellCommand","Category":"File","ScriptBlockText":"example"}`, "File"},
		{"mixed.jsonl", `{"ActionType":"PowerShellCommand","Category":"Other","ScriptBlockText":"example"}`, "Other"},
		{"mixed.jsonl", `{"ActionType":"ProcessCreated","Category":"Alert","Details":"Medium"}`, "Alert"},
		{"mixed.jsonl", `{"ActionType":"FileCreated","Category":"Unexpected"}`, "File"},
		{"mixed.jsonl", `{"ActionType":"ConnectionSuccess","Category":"Execution","AlertId":"123"}`, "Alert"},
		{"DeviceNetworkEvents.csv.gz", `{"ActionType":"Inbound"}`, "Network"},
		{"DeviceProcessEvents.csv", `{"ActionType":"FileCreated"}`, "File"},
		{"my-process-file.csv", `{"ActionType":"ScheduledTaskCreated","InitiatingProcessFileName":"app.exe"}`, "Other"},
		{"DeviceFileEvents", `{"ActionType":"FileCreated","Category":"Process"}`, "File"},
	} {
		r, err := Parse([]byte(tc.raw), tc.source)
		if err != nil || r.Kind != tc.want || r.Raw != tc.raw || r.Source != tc.source {
			t.Errorf("%s %s: got %q, want %q (error %v)", tc.source, tc.raw, r.Kind, tc.want, err)
		}
		if tc.want == "Alert" && r.Detail == "Medium" && r.AlertID != "" {
			t.Error("a spreadsheet category must never create an alert ID")
		}
	}
}

func TestCategoryCountsFollowFiltersButPreserveCoverage(t *testing.T) {
	dir := t.TempDir()
	data := `{"Timestamp":"2026-04-03T05:00:00Z","DeviceName":"PC-1","ActionType":"ProcessCreated"}
{"Timestamp":"2026-04-03T05:01:00Z","DeviceName":"PC-1","ActionType":"ConnectionSuccess"}
{"DeviceName":"PC-1","ActionType":"ConnectionSuccess"}
{"Timestamp":"2026-04-03T05:03:00Z","DeviceName":"PC-2","ActionType":"FileCreated"}
`
	s := workspace(t)
	if err := s.Import(t.Context(), []string{testFile(t, dir, "mixed.jsonl", data)}, sink); err != nil {
		t.Fatal(err)
	}
	all := map[string]int{"Process": 1, "Network": 2, "File": 1}
	for _, tc := range []struct {
		filter         Filter
		counts         map[string]int
		total, plotted int
	}{
		{Filter{}, all, 4, 3},
		{Filter{Kind: "Process"}, all, 1, 1},
		{Filter{Kind: "Network", Page: 2}, all, 2, 1},
		{Filter{Kind: "Alert"}, all, 0, 0},
		{Filter{}, all, 4, 3},
		{Filter{Kind: "File", Device: "PC-1"}, map[string]int{"Process": 1, "Network": 2}, 0, 0},
		{Filter{Kind: "Network", From: s.Info.Start}, map[string]int{"Process": 1, "Network": 1, "File": 1}, 1, 1},
		{Filter{Search: "Process", Kind: "Network"}, map[string]int{"Process": 1}, 0, 0},
		{Filter{ID: 1}, map[string]int{"Process": 1}, 1, 1},
	} {
		p, err := s.Query(t.Context(), tc.filter)
		if err != nil || p.Total != tc.total || !maps.Equal(p.CategoryCounts, tc.counts) || !maps.Equal(s.Info.CategoryCounts, all) {
			t.Fatalf("%+v: got %d, %v, %v, %v", tc.filter, p.Total, p.CategoryCounts, s.Info.CategoryCounts, err)
		}
		n := 0
		for _, bin := range p.Bins {
			for k, v := range bin {
				if tc.filter.Kind != "" && k != tc.filter.Kind {
					t.Fatalf("unexpected %s in %s chart", k, tc.filter.Kind)
				}
				n += v
			}
		}
		if n != tc.plotted {
			t.Errorf("%+v: plotted %d, want %d", tc.filter, n, tc.plotted)
		}
	}
	partial := filepath.Join(dir, "filtered.csv")
	if n, err := s.Export(t.Context(), partial, "csv", Filter{Kind: "Process"}); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	again := workspace(t)
	if err := again.Import(t.Context(), []string{partial}, sink); err != nil || !maps.Equal(again.Info.CategoryCounts, map[string]int{"Process": 1}) {
		t.Fatalf("filtered export invented events: %v, %v", again.Info.CategoryCounts, err)
	}
}
