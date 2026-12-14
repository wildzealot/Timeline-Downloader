package timeline

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
)

func TestDocumentedImportFormats(t *testing.T) {
	const header = "ActionTime,ActionType,DeviceName,FileName\r\n"
	const row = "2026-06-01T00:00:00Z,FileCreated,LAB-01,résumé-資料.txt\r\n"
	for _, ext := range []string{"csv", "tsv", "csv.gz", "tsv.gz", "ndjson", "ndjson.gz", "jsonl", "jsonl.gz"} {
		for _, encoding := range []string{"utf8", "utf16le", "utf16be"} {
			t.Run(ext+"/"+encoding, func(t *testing.T) {
				v := header + row
				if strings.HasPrefix(ext, "tsv") {
					v = strings.ReplaceAll(v, ",", "\t")
				}
				if strings.Contains(ext, "json") {
					v = `{"ActionTime":"2026-06-01T00:00:00Z","ActionType":"FileCreated","DeviceName":"LAB-01","FileName":"résumé-資料.txt"}` + "\n"
				}
				data := []byte(v)
				if encoding != "utf8" {
					var buf bytes.Buffer
					var order binary.ByteOrder = binary.LittleEndian
					if encoding == "utf16be" {
						order = binary.BigEndian
					}
					if err := binary.Write(&buf, order, utf16.Encode([]rune("\ufeff"+v))); err != nil {
						t.Fatal(err)
					}
					data = buf.Bytes()
				}
				if strings.HasSuffix(ext, ".gz") {
					var buf bytes.Buffer
					z := gzip.NewWriter(&buf)
					if _, err := z.Write(data); err != nil {
						t.Fatal(err)
					}
					if err := z.Close(); err != nil {
						t.Fatal(err)
					}
					data = buf.Bytes()
				}
				name := testFile(t, t.TempDir(), "input."+ext, string(data))
				s := workspace(t)
				if err := s.Import(t.Context(), []string{name}, sink); err != nil {
					t.Fatal(err)
				}
				p, err := s.Query(t.Context(), Filter{Size: 10})
				if err != nil || p.Total != 1 || p.Events[0].Detail != "résumé-資料.txt" || s.Info.Undated != 0 || s.Info.Skipped != 0 || s.Info.Issues != 0 {
					t.Fatal(err, p.Events, s.Info)
				}
			})
		}
	}
}

func TestSpreadsheetSummaryRoundTrip(t *testing.T) {
	s := huntCase(t,
		`{"Timestamp":"2026-06-01T12:00:00Z","ActionType":"PowerShellCommand","Process":{"CommandLine":"Write-Output example"}}`,
		`{"Timestamp":"2026-06-01T12:01:00Z","ActionType":"ScheduledTaskCreated","TaskName":"Report","TaskCommand":"sample.exe","TaskArguments":"--daily"}`,
		`{"Timestamp":"2026-06-01T12:02:00Z","ActionType":"OneCyber","CyberActionType":{"TypeName":"ConnectionSuccess"},"TypedDetails":{"RemoteIP":"192.0.2.9"}}`)
	p, err := s.Query(t.Context(), Filter{Size: 10})
	if err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(t.TempDir(), "summary.csv")
	if n, err := s.Export(t.Context(), dest, "csv", Filter{}); err != nil || n != 3 {
		t.Fatal(n, err)
	}
	reopened := workspace(t)
	if err := reopened.Import(t.Context(), []string{dest}, sink); err != nil {
		t.Fatal(err)
	}
	q, err := reopened.Query(t.Context(), Filter{Size: 10})
	if err != nil || len(q.Events) != len(p.Events) {
		t.Fatal(err, q.Events)
	}
	for i, e := range q.Events {
		orig := p.Events[i]
		if e.Kind != orig.Kind || e.Detail != orig.Detail || e.Time != orig.Time {
			t.Errorf("summary changed %q → %q", orig.Detail, e.Detail)
		}
		raw, err := reopened.Inspect(e.ID)
		if err != nil || raw.Task != nil {
			t.Fatal("unexpected task from summary", err, raw.Task)
		}
		if len(fieldList(raw.Fields).value("processcommandline", "scriptblocktext", "taskcommand")) != 0 {
			t.Error("summary was promoted to full evidence")
		}
	}
}

func TestPartialAlertEnrichmentPreservesLocalFacts(t *testing.T) {
	s := huntCase(t,
		`{"Timestamp":"2026-04-01T00:01:00Z","DeviceName":"LAB","ActionType":"AlertEvidence","AlertId":"one","Title":"Original","Severity":"High","Status":"Active","IncidentId":"420","Description":"Source description","AttackTechniques":"T1078"}`)
	s.Work.Enrichment["one"] = Detail{Alert: json.RawMessage(`{"title":"Updated title"}`), Incident: json.RawMessage(`{"displayName":"Example case"}`)}
	alerts, err := s.Alerts(t.Context())
	if err != nil || len(alerts) != 1 {
		t.Fatal(err, alerts)
	}
	a := alerts[0]
	if a.Title != "Updated title" || a.Severity != "High" || a.IncidentID != "420" || a.Status != "Active" || a.Description != "Source description" || a.Incident != "Example case" {
		t.Fatal("partial refresh erased evidence", a)
	}
	if err := s.AnalyzeHunts(t.Context()); err != nil {
		t.Fatal(err)
	}
	p := s.Hunts(HuntQuery{Tab: "findings"})
	if p.Count != 1 || p.Findings[0].Priority != "High" || !strings.Contains(p.Findings[0].Mapping, "T1078") {
		t.Fatal(p.Findings)
	}
}

func TestMultipleAlertRowsRetainDetailsAndRespectNewerIncident(t *testing.T) {
	s := huntCase(t,
		`{"Timestamp":"2026-04-01T00:01:00Z","ActionType":"AlertEvidence","AlertId":"one","Title":"Example","Severity":"High","Status":"Active","IncidentId":"100","IncidentTitle":"Previous","AttackTechniques":"T1078"}`,
		`{"Timestamp":"2026-04-01T00:02:00Z","ActionType":"AlertEvidence","AlertId":"one","Status":"Resolved","IncidentId":"200"}`)
	s.Work.Enrichment["one"] = Detail{Alert: json.RawMessage(`{"severity":"medium","incidentId":"300"}`), Incident: json.RawMessage(`{"id":"100","displayName":"Previous","status":"active"}`)}
	for _, id := range []string{"300", "200"} {
		alerts, err := s.Alerts(t.Context())
		if err != nil || len(alerts) != 1 {
			t.Fatal(err, alerts)
		}
		a := alerts[0]
		if a.Title != "Example" || a.IncidentID != id || a.Incident != "" || a.IncidentStatus != "" || a.Status != "Resolved" || len(a.Records) != 2 || len(a.Techniques) != 1 || a.Techniques[0] != "T1078" || (id == "300" && a.Severity != "medium") || (id == "200" && a.Severity != "High") {
			t.Fatal("alert records mixed or lost", a)
		}
		delete(s.Work.Enrichment, "one")
	}
}

func TestHuntReportSeparationAndIndicatorTypes(t *testing.T) {
	ctx := t.Context()
	values := []string{"2001:db8::1", "test.example", "https://test.example/Case", "192.0.2.8", strings.Repeat("1", 32), strings.Repeat("2", 40), strings.Repeat("3", 64)}
	s := huntCase(t, `{"ActionTime":"2026-04-01T00:01:00Z","ActionType":"ConnectionSuccess","DeviceName":"LAB","RemoteIP":"2001:0db8::1","LocalIP":"192.0.2.8","RemoteUrl":"https://TEST.example:443/Case","InitiatingProcess":{"ImageFile":{"MD5":"`+values[4]+`","SHA1":"`+values[5]+`","SHA256":"`+values[6]+`"}}}`)
	list, stats, err := ParseIndicators(nil, strings.Join(values, "\n"), "local-feed-test", time.Now())
	if err != nil || stats.Added != 7 {
		t.Fatal(err, stats)
	}
	s.Work.Indicators = list
	s.Work.Expert = &ExpertRun{Query: "only-in-encrypted-case", Schema: []ExpertColumn{{Name: "Time", Type: "DateTime"}}, Rows: []string{`{"Time":"unreleased-result"}`}}
	if err := s.AnalyzeHunts(ctx); err != nil {
		t.Fatal(err)
	}
	m := s.Hunts(HuntQuery{Tab: "matches"})
	if m.Count != 7 || m.Expert != nil || s.Info.Rows != 1 || s.Hunts(HuntQuery{Tab: "expert"}).Expert.Query != s.Work.Expert.Query {
		t.Fatal(m)
	}
	path := filepath.Join(t.TempDir(), "coverage.json")
	if _, err := s.Export(ctx, path, "json", Filter{}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || bytes.Contains(data, []byte("local-feed-test")) || bytes.Contains(data, []byte("only-in-encrypted-case")) || bytes.Contains(data, []byte("unreleased-result")) {
		t.Fatal("unrelated private case fields in coverage", err)
	}
}
