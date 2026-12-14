package defender

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"timeline-downloader/internal/timeline"
)

func TestDailyComparisonFindsBalancedDifferences(t *testing.T) {
	start := time.Now().UTC().Truncate(24 * time.Hour).Add(-96 * time.Hour)
	end := start.Add(72 * time.Hour)
	s := scopeFor(72 * time.Hour)
	s.Tables = []string{"DeviceEvents"}
	s.From, s.To = start.UnixMilli(), end.UnixMilli()
	db := workspace(t)
	db.Info.Start, db.Info.End, db.Info.Tenant = s.From, s.To, "directory"
	db.Work.Request, _ = json.Marshal(s)
	for i := 0; i < 3; i++ {
		a := start.Add(time.Duration(i) * 24 * time.Hour)
		var rows [][]byte
		if i < 2 {
			rows = [][]byte{record(a)}
		}
		if err := db.AddWindow(t.Context(), a, a.Add(24*time.Hour), "DeviceEvents", rows); err != nil {
			t.Fatal(err)
		}
		db.Info.Sources[i].Provider = hunting
	}
	// The comparison reads SQLite rather than trusting manifest counts.
	db.Info.Sources[0].Rows = 42
	scope, parts, err := comparisonParts(db)
	if err != nil || len(parts) != 1 {
		t.Fatal(parts, err)
	}
	reader := fakeReader(func(ctx context.Context, q string, a, b time.Time) ([][]byte, error) {
		if !a.Equal(start) || !b.Equal(end) || !strings.Contains(q, "by Bucket=bin(Timestamp, 1d)") || !strings.Contains(q, "host.example.org") {
			t.Fatal(q, a, b)
		}
		return [][]byte{fmt.Appendf(nil, `{"Bucket":"%s","Total":2}`, iso(start))}, nil
	})
	result, err := compareCounts(t.Context(), scope, db, parts, reader, nil, nop)
	if err != nil || result.Different != 2 || result.Empty != 1 || result.Matched != 0 || result.Unavailable != 0 || result.Intervals[0].Saved != 1 || result.Intervals[1].Service != 0 {
		t.Fatal(result, err)
	}
	rejected := fakeReader(func(context.Context, string, time.Time, time.Time) ([][]byte, error) {
		return nil, denied("Graph hunting", 403)
	})
	failed, err := compareCounts(t.Context(), scope, db, parts, rejected, nil, nop)
	if err != nil || failed.Unavailable != 3 || failed.Different != 0 || failed.Empty != 0 {
		t.Fatal(failed, err)
	}
	client := Client{Tenant: "other"}
	if _, err = client.Reconcile(t.Context(), db, nop); err == nil {
		t.Fatal("did not require original directory")
	}
	bad := append([]timeline.Source{}, db.Info.Sources...)
	db.Info.Sources = bad[1:]
	if _, _, err = comparisonParts(db); err == nil {
		t.Fatal("accepted unrecorded gap")
	}
	db.Info.Sources = bad
	db.Info.Sources[0].Name = "OtherTable"
	if _, _, err = comparisonParts(db); err == nil {
		t.Fatal("unapproved table accepted")
	}
}

func TestCheckDailySummary(t *testing.T) {
	a := time.Now().UTC().Truncate(24 * time.Hour).Add(-72 * time.Hour)
	part := comparisonPart{"DeviceEvents", span{logs, a.Add(12 * time.Hour), a.Add(28 * time.Hour)}}
	s := scopeFor(time.Hour)
	good := fmt.Appendf(nil, `{"Bucket":"%s","Total":"1"}`, iso(a))
	for i, set := range [][][]byte{{good}, {good, good}, {[]byte(`{"Total":4}`)}, {fmt.Appendf(nil, `{"Bucket":"%s","Total":-3}`, iso(a))}, {fmt.Appendf(nil, `{"Bucket":"%s","Total":2}`, iso(a.Add(-24*time.Hour)))}} {
		r := fakeReader(func(_ context.Context, q string, from, to time.Time) ([][]byte, error) {
			if !strings.Contains(q, "Bucket=bin(TimeGenerated, 1d)") || !from.Equal(part.from) || !to.Equal(part.to) {
				t.Fatal("changed boundaries")
			}
			return set, nil
		})
		_, err := serviceCounts(t.Context(), r, s, part)
		if (i == 0) != (err == nil) {
			t.Fatal(i, err)
		}
	}
}

func TestVariableHistoryProbe(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Millisecond)
	s := scopeFor(180 * 24 * time.Hour)
	s.Extended = true
	s.Archive = "logs"
	s.ArchiveAfter = 43
	s.Workspace = "00000000-0000-0000-0000-000000000002"
	p, err := s.Validate(now)
	if err != nil || p.Boundary != now.Add(-43*24*time.Hour).UnixMilli() {
		t.Fatal(p, err)
	}
	for _, limit := range []int{3, 17, 30, 43, 60, 74, 89, 90, 122, 137, 175, 180} {
		cutoff := now.AddDate(0, 0, -limit)
		for _, bounds := range [][2]int{{30, 0}, {90, 30}, {180, 90}} {
			a, b := now.AddDate(0, 0, -bounds[0]), now.AddDate(0, 0, -bounds[1])
			calls := 0
			r := fakeReader(func(_ context.Context, q string, from, to time.Time) ([][]byte, error) {
				calls++
				if from.Before(a) || to.After(b) || !from.Before(to) {
					t.Fatal("expanded range")
				}
				if from.Before(cutoff) {
					return nil, errDateRange
				}
				return [][]byte{[]byte(`{"Expected":0}`)}, nil
			})
			budget := maxProbeSplits
			var stop error
			checks := probe(t.Context(), r, s, "DeviceEvents", span{hunting, a, b}, &stop, &budget)
			if calls > 2*maxProbeSplits+2 || !b.After(cutoff) && calls > 2 {
				t.Fatal("too many fallback calls")
			}
			cursor := b
			for _, v := range checks {
				if v.To != iso(cursor) {
					t.Fatal("gap in dates")
				}
				cursor, err = time.Parse(time.RFC3339Nano, v.From)
				if err != nil || (v.Issue == "" && cursor.Before(cutoff)) {
					t.Fatal("claimed unavailable history", v)
				}
				if v.Issue != "" && cursor.After(cutoff.Add(2*time.Minute)) {
					t.Fatal("abandoned usable range", limit, v)
				}
			}
			if !cursor.Equal(a) {
				t.Fatal("did not cover entire period")
			}
		}
	}
	for _, reason := range []error{errAccess, errTableAccess, errThrottled, errors.New("invalid table")} {
		calls := 0
		r := fakeReader(func(context.Context, string, time.Time, time.Time) ([][]byte, error) { calls++; return nil, reason })
		var stop error
		budget := maxProbeSplits
		checks := probe(t.Context(), r, s, "DeviceEvents", span{hunting, now.AddDate(0, 0, -90), now}, &stop, &budget)
		if calls != 1 || len(checks) != 1 || checks[0].Issue == "" {
			t.Fatal("multiplied denied calls")
		}
	}
}

// Negative entries represent table access denials. Zero is an empty result.
// The server clock is slightly ahead, and the request was selected five
// minutes before the analyst ran the check.
func TestDifferentHuntingAccessByTable(t *testing.T) {
	// Exercise real request pacing without sleeping through every synthetic
	// date probe. The server and client share the virtual clock.
	synctest.Test(t, checkDifferentHuntingAccessByTable)
}

func checkDifferentHuntingAccessByTable(t *testing.T) {
	for _, days := range [][]int{{3, -1, 17, 0, 122, 180}, {90, 62, 0, 43, -1, 15}} {
		session := &reviewSession{}
		client, s := reviewFixture(t, session)
		s.Tables = devices[:6]
		selected := time.Now().UTC().Add(-5 * time.Minute)
		s.To = selected.UnixMilli()
		s.From = selected.Add(-180 * 24 * time.Hour).UnixMilli()
		now := time.Now().UTC().Add(10 * time.Second)
		bounds := map[string]int{}
		for i, n := range days {
			bounds[s.Tables[i]] = n
		}
		session.transport = func(r *http.Request) (*http.Response, error) {
			var req map[string]string
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Fatal(err)
			}
			tbl := strings.Fields(req["Query"])[0]
			limit := bounds[tbl]
			if len(req["Timespan"]) == 0 || !strings.Contains(req["Query"], "summarize") {
				t.Fatal("expected only a summary")
			}
			if limit < 0 {
				return counts(r, 403)
			}
			if limit == 0 {
				return counts(r, 200)
			}
			rng := strings.Split(req["Timespan"], "/")
			from, e1 := time.Parse(time.RFC3339Nano, rng[0])
			to, e2 := time.Parse(time.RFC3339Nano, rng[1])
			if e1 != nil || e2 != nil || !from.Before(to) {
				t.Fatal("invalid interval")
			}
			if from.Before(now.Add(-time.Duration(limit) * 24 * time.Hour)) {
				return &http.Response{StatusCode: 400, Request: r, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"error":{"message":"date range rejected"}}`))}, nil
			}
			n := 0
			for i := 0; i < 180; i++ {
				point := now.Add(-time.Duration(24*i+12) * time.Hour)
				if !point.Before(from) && point.Before(to) {
					n++
				}
			}
			b, _ := json.Marshal(map[string]any{"results": []map[string]int{{"Expected": n}}})
			return &http.Response{StatusCode: 200, Request: r, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(string(b)))}, nil
		}
		p, err := client.Preflight(t.Context(), s, nop)
		if err != nil {
			t.Fatal(err)
		}
		totals := map[string]int{}
		gaps := map[string]int{}
		for _, v := range p.Checks {
			totals[v.Table] += v.Rows
			if v.Issue != "" {
				gaps[v.Table]++
			}
		}
		for k, want := range bounds {
			if totals[k] != max(0, want) || want < 0 && gaps[k] != 3 || want == 0 && gaps[k] != 0 {
				t.Fatal(k, totals, gaps)
			}
		}
		t.Log("independently checked six tables for synthetic account", days, totals)
	}
}

func TestSimulatedGraphNoResult(t *testing.T) {
	session := &reviewSession{}
	client, s := reviewFixture(t, session)
	session.transport = func(req *http.Request) (*http.Response, error) { return counts(req, 200) }
	p, err := client.Preflight(t.Context(), s, nop)
	if err != nil || len(p.Checks) != 3 {
		t.Fatal(p, err)
	}
	for _, check := range p.Checks {
		if check.Issue != "" || check.Rows != 0 {
			t.Fatal(check)
		}
	}
}
