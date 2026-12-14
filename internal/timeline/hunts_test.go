package timeline

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

func huntCase(t *testing.T, lines ...string) *Store {
	t.Helper()
	s := workspace(t)
	path := testFile(t, t.TempDir(), "case.jsonl", strings.Join(lines, "\n")+"\n")
	if err := s.Import(t.Context(), []string{path}, sink); err != nil {
		t.Fatal(err)
	}
	if err := s.AnalyzeHunts(t.Context()); err != nil {
		t.Fatal(err)
	}
	return s
}
func TestWholeCaseHuntsAndDecisions(t *testing.T) {
	s := workspace(t)
	ctx := t.Context()
	if err := s.Sample(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.AnalyzeHunts(ctx); err != nil {
		t.Fatal(err)
	}
	p := s.Hunts(HuntQuery{Tab: "findings"})
	if p.Active < 6 || p.Findings[0].Priority != "High" {
		t.Fatalf("ranking %d %#v", p.Active, p.Findings)
	}
	found := map[string]*Finding{}
	for i, f := range p.Findings {
		found[f.Rule] = &p.Findings[i]
	}
	for _, rule := range []string{"SIGNIN-01 v1", "TASK-01 v1", "PARENT-01 v1", "ALERT-01 v1"} {
		f := found[rule]
		if f == nil || f.Check == "" || len(f.Evidence) == 0 || len(f.Factors) == 0 || f.Confidence == "" {
			t.Fatalf("missing evidence for %s", rule)
		}
		if rule == "ALERT-01 v1" && !strings.Contains(f.Mapping, "Microsoft") || rule == "TASK-01 v1" && !strings.Contains(f.Mapping, "T1053.005") {
			t.Fatal("mapping attribution", f)
		}
	}
	if _, err := s.Query(ctx, Filter{Kind: "File", Size: 8}); err != nil {
		t.Fatal(err)
	}
	net := s.Hunts(HuntQuery{Tab: "network", Anchor: 807})
	if net.Count != 1 || net.Rows[0].ID != 808 || net.Rows[0].Parent != 807 {
		t.Fatalf("unexpected process pivot %+v", net.Rows)
	}
	for _, book := range p.Books {
		if book.Count == 0 || book.First == "" || book.Devices == 0 {
			t.Fatal(book)
		}
	}
	if err := s.Disposition(found["TASK-01 v1"].Key, "Expected"); err != nil {
		t.Fatal(err)
	}
	s.Work.Indicators = []Indicator{{Original: "portal.example.test", Value: "portal.example.test", Kind: "Host", Source: "Local list", Assessment: "unknown"}}
	if err := s.SelectHunts([]string{"Indicators"}); err != nil {
		t.Fatal(err)
	}
	if err := s.AnalyzeHunts(ctx); err != nil {
		t.Fatal(err)
	}
	if len(s.HuntKeys()) != 1 || s.Hunts(HuntQuery{}).Expected != 1 {
		t.Fatal("selection or disposition lost")
	}
	before := s.Hunts(HuntQuery{Tab: "findings"})
	canceled, stop := context.WithCancel(ctx)
	stop()
	if err := s.AnalyzeHunts(canceled); err == nil || !reflect.DeepEqual(before, s.Hunts(HuntQuery{Tab: "findings"})) {
		t.Fatal("canceled scan replaced results")
	}
	if runtime.GOOS != "windows" {
		return
	}
	name := filepath.Join(t.TempDir(), "analysis.tdcase")
	if err := s.Save(ctx, name); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(name)
	if strings.Contains(string(raw), "portal.example.test") {
		t.Fatal("plaintext case")
	}
	other := workspace(t)
	if err := other.Load(ctx, name); err != nil {
		t.Fatal(err)
	}
	if err := other.AnalyzeHunts(ctx); err != nil {
		t.Fatal(err)
	}
	after := other.Hunts(HuntQuery{Tab: "findings"})
	if !reflect.DeepEqual(before.Findings, after.Findings) || after.Expected != 1 || after.Matches != 1 || len(other.HuntKeys()) != 1 {
		t.Fatal("reloaded analysis changed")
	}
	if err := other.Disposition(found["TASK-01 v1"].Key, "Open"); err != nil || other.Hunts(HuntQuery{}).Expected != 0 {
		t.Fatal("restore", err)
	}
}

func TestTypedMatchesAndFeedProvenance(t *testing.T) {
	raw := `{"ActionType":"ConnectionSuccess","DeviceName":"test","RemoteIP":"192.0.2.1","RemoteUrl":"https://EXAMPLE.test/Case","SHA256":"` + strings.Repeat("a", 64) + `","Timestamp":"2026-01-01T12:00:00Z"}`
	s := huntCase(t, raw, raw, `{"ActionType":"ConnectionSuccess","RemoteIP":"192.0.2.10","RemoteUrl":"https://sub.example.test/Case","Description":"192.0.2.1","Timestamp":"2026-01-01T12:00:01Z"}`)
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte(raw)))
	feed, result, err := ParseIndicators(nil, "Indicator,Source,Date,Assessment\nEXAMPLE.test.,=feed,2026-01-01,malicious\nexample.test,=feed,2026-01-01,malicious\nexample.test,other,2026-01-02,benign\nunknown,feed,,\n192.0.2.1,test,,\nhttps://example.test:443/Case,test,,\nhttps://example.test/case,test,,\n"+digest+",test,,\n"+strings.Repeat("A", 64)+",test,,\nexample.net,test,2099-01-01,unknown\n", "feed.csv", time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC))
	if err != nil || result.Added != 7 || result.Duplicates != 1 || result.Rejected != 2 {
		t.Fatal(result, err)
	}
	s.Work.Indicators = feed
	if err := s.AnalyzeHunts(t.Context()); err != nil {
		t.Fatal(err)
	}
	p := s.Hunts(HuntQuery{Tab: "matches"})
	if p.Count != 4 || p.Conflicts != 1 || p.Active != 4 {
		t.Fatalf("%+v", p)
	}
	for _, r := range p.Rows {
		if r.ID != 1 || r.Indicator == digest || strings.HasSuffix(r.Indicator, "/case") {
			t.Fatal("incorrect match", r)
		}
	}
	dest := filepath.Join(t.TempDir(), "matches.csv")
	n, err := s.Export(t.Context(), dest, "matches", Filter{Kind: "File"})
	b, _ := os.ReadFile(dest)
	if err != nil || n != 5 || !strings.Contains(string(b), "'=feed") || strings.Contains(string(b), digest) {
		t.Fatal(err, n, string(b))
	}
	for _, v := range []string{"https://a.example:99999/", "https://user@a.example/", "192.0.2.999", "*.example.test", "bad name"} {
		if _, value, _ := normalizeIndicator(v); value != "" {
			t.Fatal("accepted invalid indicator", v)
		}
	}
	if k, v, _ := normalizeIndicator("2001:0db8::1"); k != "IP" || v != "2001:db8::1" {
		t.Fatal(k, v)
	}
}

func TestHuntsMissingDataAndChainIsolation(t *testing.T) {
	parent := `{"Timestamp":"2026-02-01T10:00:00Z","ActionType":"ProcessCreated","DeviceName":"host","ProcessId":10,"ProcessUniqueId":"stable","FileName":"app.exe"}`
	s := huntCase(t, parent)
	if p := s.Hunts(HuntQuery{Tab: "network"}); p.Count != 0 || p.Books[3].Count != 0 || !strings.Contains(p.Baseline, "unavailable") || p.Active != 0 {
		t.Fatal("missing inputs", p)
	}
	records := []string{parent,
		`{"Timestamp":"2026-02-01T10:00:01Z","ActionType":"ConnectionSuccess","DeviceName":"host","InitiatingProcessId":10,"RemoteIP":"192.0.2.1"}`,
		`{"Timestamp":"2026-02-01T10:00:02Z","ActionType":"ConnectionSuccess","DeviceName":"another","InitiatingProcessUniqueId":"stable"}`,
		`{"Timestamp":"2026-02-01T10:00:03Z","ActionType":"ConnectionSuccess","DeviceName":"host","InitiatingProcessUniqueId":"stable","InitiatingProcessId":11}`,
		`{"Timestamp":"2026-02-01T10:00:04Z","ActionType":"ConnectionSuccess","DeviceName":"host","InitiatingProcessUniqueId":"stable","InitiatingProcessId":10}`,
		`{"Timestamp":"2026-02-01T09:30:00Z","ActionType":"ConnectionSuccess","DeviceName":"host","InitiatingProcessUniqueId":"stable"}`}
	s = huntCase(t, records...)
	p := s.Hunts(HuntQuery{Tab: "chain", Anchor: 1})
	if len(p.Rows) != 4 || !strings.HasPrefix(p.Rows[1].Relation, "Time only") || p.Rows[3].Parent != 1 || p.Rows[2].Parent != 0 {
		t.Fatal(p.Rows)
	}
	s = huntCase(t, append(records, strings.Replace(parent, "10:00:00", "09:59:00", 1))...)
	if s.Hunts(HuntQuery{Tab: "network", Anchor: 1}).Count != 0 {
		t.Fatal("linked ambiguous ID")
	}
}

func TestComparableNetworkDays(t *testing.T) {
	s := workspace(t)
	s.Info.Mode = "Microsoft Graph"
	start := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	for day := 0; day < 8; day++ {
		a := start.AddDate(0, 0, day)
		n, target := 5, "192.0.2.3"
		if day == 7 {
			n, target = 13, "192.0.2.4"
		}
		var rows [][]byte
		for i := 0; i < n; i++ {
			rows = append(rows, fmt.Appendf(nil, `{"Timestamp":"%s","DeviceName":"one","ActionType":"ConnectionSuccess","RemoteIP":"%s"}`, a.Add(time.Duration(i)*time.Minute).Format(time.RFC3339), target))
		}
		if err := s.AddWindow(t.Context(), a, a.AddDate(0, 0, 1), "DeviceNetworkEvents", rows); err != nil {
			t.Fatal(err)
		}
	}
	s.Info.End = start.AddDate(0, 0, 8).UnixMilli()
	if err := s.AnalyzeHunts(t.Context()); err != nil {
		t.Fatal(err)
	}
	p := s.Hunts(HuntQuery{Tab: "findings"})
	if p.Count != 1 || !strings.Contains(p.Findings[0].Reason, "192.0.2.4") {
		t.Fatal(p)
	}
	s.Info.Sources[1].Issue = "unavailable"
	if err := s.AnalyzeHunts(t.Context()); err != nil || s.Hunts(HuntQuery{}).Active != 0 {
		t.Fatal("accepted gapped baseline", err)
	}
}

func TestSignInCorroborationAndBenignControls(t *testing.T) {
	signin := func(second int, account, action string) string {
		return fmt.Sprintf(`{"Timestamp":"2026-03-01T12:00:%02dZ","DeviceName":"desk","AccountName":"%s","ActionType":"%s"}`, second, account, action)
	}
	failures := []string{signin(0, "user", "LogonFailed"), signin(1, "user", "LogonFailed"), signin(2, "user", "LogonFailed")}
	// A different user, duplicate failures and an expired window cannot establish a match.
	for _, seq := range [][]string{
		append(failures, signin(3, "another", "LogonSuccess")),
		{failures[0], failures[0], failures[0], signin(3, "user", "LogonSuccess")},
		append(failures, strings.Replace(signin(3, "user", "LogonSuccess"), "12:00", "12:12", 1)),
	} {
		if s := huntCase(t, seq...); s.Hunts(HuntQuery{}).Active != 0 {
			t.Fatal("unrelated events produced a finding")
		}
	}
	s := workspace(t)
	files := []string{testFile(t, t.TempDir(), "failures.jsonl", strings.Join(failures, "\n")), testFile(t, t.TempDir(), "success.jsonl", signin(3, "user", "LogonSuccess"))}
	if err := s.Import(t.Context(), files, sink); err != nil {
		t.Fatal(err)
	}
	if err := s.AnalyzeHunts(t.Context()); err != nil {
		t.Fatal(err)
	}
	p := s.Hunts(HuntQuery{Tab: "findings"})
	if p.Count != 1 || p.Findings[0].Score != 65 || len(p.Findings[0].Factors) != 2 {
		t.Fatal("source corroboration", p.Findings)
	}
}

func TestHuntPagingAndUnselectedSources(t *testing.T) {
	s := workspace(t)
	s.Info.Mode = "Microsoft Graph"
	from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	var rows [][]byte
	for i := 0; i < 31; i++ {
		rows = append(rows, fmt.Appendf(nil, `{"Timestamp":"%s","DeviceName":"desk","ActionType":"ProcessCreated","FileName":"sample.exe"}`, from.Add(time.Duration(i)*time.Second).Format(time.RFC3339)))
	}
	if err := s.AddWindow(t.Context(), from, from.Add(time.Hour), "DeviceProcessEvents", rows); err != nil {
		t.Fatal(err)
	}
	if err := s.AnalyzeHunts(t.Context()); err != nil {
		t.Fatal(err)
	}
	p := s.Hunts(HuntQuery{Tab: "process", Page: 1})
	if p.Count != 31 || len(p.Rows) != 6 || p.Books[1].Coverage != "Source not collected" || p.Books[3].Coverage != "Missing a required table" {
		t.Fatal(p.Count, p.Books)
	}
}
