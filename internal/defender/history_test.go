package defender

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/runtime"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestFullHistoryAndRecovery(t *testing.T) {
	s := scopeFor(180 * 24 * time.Hour)
	s.Tables = []string{"DeviceEvents"}
	s.Archive = "logs"
	s.Workspace = "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"
	s.Extended = true
	s.Boundary = s.To - 30*86400000
	p, err := s.Validate(time.Now())
	if err != nil || p.Windows != 27 {
		t.Fatal(err, p)
	}
	store := workspace(t)
	calls, historical := 0, 0
	step := func(kind string) Reader {
		return fakeReader(func(_ context.Context, q string, a, b time.Time) ([][]byte, error) {
			if kind == logs {
				if b.UnixMilli() > s.Boundary || !strings.Contains(q, "TimeGenerated >=") {
					t.Fatalf("workspace interval %s", q)
				}
			} else if a.UnixMilli() < s.Boundary || !strings.Contains(q, "Timestamp >=") {
				t.Fatalf("hunting interval %s", q)
			}
			if strings.Contains(q, "summarize") {
				return [][]byte{[]byte(`{"Expected":1}`)}, nil
			}
			calls++
			if kind == logs {
				historical++
				return [][]byte{fmt.Appendf(nil, `{"TimeGenerated":"%s","DeviceName":"host.example.org"}`, iso(a))}, nil
			}
			return [][]byte{record(a)}, nil
		})
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	err = run(ctx, s, step(hunting), step(logs), store, nop, func(bool) error {
		if calls == 9 {
			cancel()
		}
		return nil
	})
	if !errors.Is(err, context.Canceled) || store.Info.Rows != 9 || !store.Info.Paused {
		t.Fatal(err, store.Info.Rows)
	}
	if err = run(t.Context(), s, step(hunting), step(logs), store, nop, nil); err != nil {
		t.Fatal(err)
	}
	if store.Info.Paused || calls != 27 || historical != 22 || store.Info.Rows != 27 || store.Info.Issues != 0 {
		t.Fatal(calls, historical, store.Info)
	}
	if err = store.Summarize(); err != nil || store.Info.Duplicates != 0 {
		t.Fatal(err, store.Info.Duplicates)
	}
	if err = run(t.Context(), s, step(hunting), step(logs), store, nop, nil); err != nil || calls != 27 {
		t.Fatal(calls, err)
	}
	s.Archive = ""
	spans := s.parts(s.Boundary)
	if len(spans) != 3 || spans[2].from.UnixMilli() != s.From || spans[1].from != spans[2].to || spans[0].from != spans[1].to || spans[0].to.UnixMilli() != s.To {
		t.Fatal(spans)
	}
	s.From--
	if _, err = s.Validate(time.Now()); err == nil {
		t.Fatal("accepted more than 180 days")
	}
	s.From++
	s.Tables = []string{"Unknown"}
	if _, err = s.Validate(time.Now()); err == nil {
		t.Fatal("unexpected table was accepted")
	}
}
func TestResumePartialSplit(t *testing.T) {
	s := scopeFor(time.Hour)
	s.Tables = []string{"DeviceEvents"}
	a, b := s.times()
	mid := a.Add(30 * time.Minute)
	db := workspace(t)
	if err := db.AddWindow(t.Context(), a, mid, "DeviceEvents", [][]byte{record(a)}); err != nil {
		t.Fatal(err)
	}
	db.Info.Sources[0].Provider = hunting
	gap(db, "DeviceEvents", mid, b, "gap", hunting)
	n := 0
	r := fakeReader(func(_ context.Context, q string, from, to time.Time) ([][]byte, error) {
		n++
		if !from.Equal(mid) || !to.Equal(b) {
			t.Fatal(from, to)
		}
		if strings.Contains(q, "summarize") {
			return [][]byte{[]byte(`{"Expected":1}`)}, nil
		}
		return [][]byte{record(from)}, nil
	})
	if err := Collect(t.Context(), s, r, db, nop); err != nil || n != 2 || db.Info.Issues != 0 || db.Info.Rows != 2 || len(db.Info.Sources) != 2 {
		t.Fatal(n, err, db.Info)
	}
}
func TestWorkspaceContract(t *testing.T) {
	tests := []struct {
		lake, ok bool
		body     string
	}{
		{false, true, `{"tables":[{"columns":[{"name":"Count"}],"rows":[[9876543210123456789]]}]}`},
		{true, true, `[{"FrameType":"DataTable","TableKind":"PrimaryResult","Columns":[{"ColumnName":"Count"}],"Rows":[[9876543210123456789]]},{"FrameType":"DataSetCompletion","HasErrors":false}]`},
		{true, false, `[{"TableKind":"PrimaryResult","Columns":[{"ColumnName":"Count"}],"Rows":[[1]]}]`},
		{true, false, `[{"FrameType":"DataSetCompletion","HasErrors":true}]`},
		{false, false, `{"tables":[{"columns":[{"name":"x"}],"rows":[[1]]}],"error":{"code":"PartialError"}}`},
		{false, false, `{"tables":[{"columns":[{"name":"x"}],"rows":[[1,2]]}]}`},
	}
	for _, tc := range tests {
		rows, err := decodeWorkspace(json.NewDecoder(strings.NewReader(tc.body)), tc.lake)
		if (err == nil) != tc.ok {
			t.Fatal(err, tc.body)
		}
		if tc.ok && (len(rows) != 1 || string(rows[0]) != `{"Count":9876543210123456789}`) {
			t.Fatal(rows)
		}
	}
}
func TestTargetedEvidenceEnrichment(t *testing.T) {
	s := scopeFor(time.Hour)
	s.Accounts = []string{"user@example.org"}
	s.Alerts = true
	predicate := s.predicate("AlertEvidence")
	if !strings.Contains(predicate, "DeviceName") || !strings.Contains(predicate, "AccountUpn") {
		t.Fatal(predicate)
	}
	db := workspace(t)
	a, b := s.times()
	var raw [][]byte
	for _, id := range []string{"a1", "a1", "a2"} {
		raw = append(raw, fmt.Appendf(nil, `{"Timestamp":"%s","AlertId":"%s","Title":"Sample","EvidenceRole":"Impacted","DeviceName":"host.example.org"}`, iso(a), id))
	}
	if err := db.AddWindow(t.Context(), a, b, "AlertEvidence", raw); err != nil {
		t.Fatal(err)
	}
	calls := 0
	tr := transport(func(req *http.Request) (*http.Response, error) {
		if req.Method != "GET" || req.URL.Host != "graph.microsoft.com" {
			t.Fatal(req.URL)
		}
		calls++
		answers := map[string]string{"/v1.0/security/alerts_v2/a1": `{"id":"a1","incidentId":"8","severity":"high","mitreTechniques":["T1078"],"evidence":[{"roles":["impacted"],"deviceDnsName":"host.example.org"}]}`, "/v1.0/security/alerts_v2/a2": `{"id":"a2","incidentId":"8"}`, "/v1.0/security/incidents/8": `{"id":"8","displayName":"Example incident","status":"active"}`}
		ans, ok := answers[req.URL.Path]
		if !ok {
			t.Fatal(req.URL.Path)
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Request: req, Body: io.NopCloser(strings.NewReader(ans))}, nil
	})
	c := Client{Details: true, pipe: runtime.NewPipeline("timeline-downloader", "v0.2.0", runtime.PipelineOptions{}, &policy.ClientOptions{Transport: tr})}
	if err := c.enrich(t.Context(), db, nop); err != nil {
		t.Fatal(err)
	}
	alerts, err := db.Alerts(t.Context())
	if err != nil || calls != 3 || len(alerts) != 2 || alerts[0].Incident != "Example incident" || len(alerts[0].Records) != 2 || len(alerts[0].Evidence) != 3 || alerts[0].Techniques[0] != "T1078" {
		t.Fatal(err, alerts, calls)
	}
	if _, err = PortalURL("alerts", "../foo"); err == nil {
		t.Fatal("invalid portal reference accepted")
	}
}

func TestPreflightRangesAndWorkspace(t *testing.T) {
	s := scopeFor(180 * 24 * time.Hour)
	s.Extended = true
	s.Tables = []string{"DeviceEvents"}
	s.Boundary = s.To - 30*86400000
	calls := 0
	mock := transport(func(req *http.Request) (*http.Response, error) {
		calls++
		var body map[string]string
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		data := ""
		switch req.URL.Host {
		case "graph.microsoft.com":
			if !strings.Contains(body["Query"], "First=min(Timestamp)") || !strings.Contains(body["Query"], "host.example.org") {
				t.Fatal(body)
			}
			data = `{"results":[{"Expected":0,"First":null,"Last":null}]}`
		case "api.loganalytics.azure.com":
			if req.URL.Path != "/v1/workspaces/"+s.Workspace+"/query" || !strings.Contains(body["query"], "First=min(TimeGenerated)") || body["timespan"] == "" {
				t.Fatal(req.URL, body)
			}
			data = `{"tables":[{"columns":[{"name":"Expected"},{"name":"First"},{"name":"Last"}],"rows":[[2,"2026-06-30T00:00:00Z","2026-07-01T00:00:00Z"]]}]}`
		case "api.securityplatform.microsoft.com":
			if req.URL.Path != "/lake/kql/v2/rest/query" || body["db"] != "sample-"+s.Workspace || !strings.Contains(body["csl"], "TimeGenerated") {
				t.Fatal(req.URL, body)
			}
			data = `[{"FrameType":"DataTable","TableKind":"PrimaryResult","Columns":[{"ColumnName":"Expected"}],"Rows":[[2]]},{"FrameType":"DataSetCompletion","HasErrors":false}]`
		default:
			t.Fatal(req.URL)
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Request: req, Body: io.NopCloser(strings.NewReader(data))}, nil
	})
	c := Client{pipe: runtime.NewPipeline("timeline-downloader", "v0.2.0", runtime.PipelineOptions{}, &policy.ClientOptions{Transport: mock})}
	plan, err := c.Preflight(t.Context(), s, nop)
	if err != nil || calls != 3 || len(plan.Checks) != 3 || plan.Checks[0].Rows != 0 || plan.Checks[2].Issue != "" {
		t.Fatal(err, plan, calls)
	}
	for _, provider := range []string{"logs", "lake"} {
		s.Archive = provider
		s.Workspace = "11111111-2222-3333-4444-555555555555"
		s.Lake = "sample"
		c.archive = &workspaceReader{pipe: c.pipe, kind: provider, id: s.Workspace, name: s.Lake}
		plan, err = c.Preflight(t.Context(), s, nop)
		if err != nil || len(plan.Checks) != 2 || plan.Checks[0].Provider != hunting || plan.Checks[1].Rows != 2 || plan.Checks[0].From != plan.Checks[1].To {
			t.Fatal(err, plan)
		}
	}
}
