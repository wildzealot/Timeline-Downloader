package defender

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSimulatedHistoryRoundTrip(t *testing.T) {
	for _, variant := range []string{"denied", "empty"} {
		t.Run(variant, func(t *testing.T) { testHistory(t, variant, 90) })
	}
	for _, days := range []int{3, 17, 30, 43, 60, 74, 89, 90, 122, 137, 175, 180} {
		t.Run(fmt.Sprintf("rolling-%d", days), func(t *testing.T) { testHistory(t, "rolling", days) })
	}
}

func testHistory(t *testing.T, variant string, days int) {
	// One observation per day. The clock moves between scope selection
	// and review, so an exact whole-day check can initially be rejected.
	m := &reviewSession{}
	c, scope := reviewFixture(t, m)
	end := time.Now().UTC().Truncate(time.Millisecond)
	scope.To = end.Add(-10 * time.Second).UnixMilli()
	scope.From = end.Add(-180*24*time.Hour - 10*time.Second).UnixMilli()
	limit := end.Add(-time.Duration(days) * 24 * time.Hour)
	path := filepath.Join(t.TempDir(), "synthetic.tdcase")
	phase := "check"
	start := time.UnixMilli(scope.From)
	cutoff := start.Add(90*24*time.Hour + 2*time.Minute)
	count := 0
	m.transport = func(req *http.Request) (*http.Response, error) {
		count++
		if req.URL.Host != "graph.microsoft.com" {
			t.Fatal("unexpected secondary service")
		}
		var body map[string]string
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		bounds := strings.Split(body["Timespan"], "/")
		from, e1 := time.Parse(time.RFC3339Nano, bounds[0])
		to, e2 := time.Parse(time.RFC3339Nano, bounds[1])
		if e1 != nil || e2 != nil || !from.Before(to) || from.Before(start) || to.After(time.UnixMilli(scope.To)) {
			t.Fatal(bounds)
		}
		historical := !to.After(cutoff)
		if variant == "rolling" && days < 180 && from.Before(limit) {
			switch phase {
			case "check":
				return &http.Response{StatusCode: 400, Request: req, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"error":{"message":"date range rejected"}}`))}, nil
			case "first":
				t.Fatal("requested an interval which failed review")
			}
		}
		if variant == "denied" && phase == "check" && historical {
			return counts(req, 403)
		}
		if variant == "denied" && phase == "first" && historical {
			t.Fatal("requested skipped historical data")
		}
		if variant == "denied" && phase == "retry" && !historical {
			t.Fatal("repeated successful period")
		}
		rows := make([]any, 0)
		first, last := "", ""
		for d := 0; d < 180; d++ {
			stamp := start.Add(time.Duration(24*d+12) * time.Hour)
			if !stamp.Before(from) && stamp.Before(to) && !(variant == "empty" && historical) {
				if first == "" {
					first = iso(stamp)
				}
				last = iso(stamp)
				if phase == "compare" {
					rows = append(rows, map[string]any{"Bucket": iso(stamp.UTC().Truncate(24 * time.Hour)), "Total": 1})
				} else {
					rows = append(rows, json.RawMessage(record(stamp)))
				}
			}
		}
		if phase != "compare" && strings.Contains(body["Query"], "| summarize") {
			rows = []any{map[string]any{"Expected": len(rows), "First": first, "Last": last}}
		}
		data, _ := json.Marshal(map[string]any{"results": rows})
		return &http.Response{StatusCode: 200, Header: http.Header{}, Request: req, Body: io.NopCloser(strings.NewReader(string(data)))}, nil
	}
	p, err := c.Preflight(t.Context(), scope, nop)
	if err != nil || len(p.Checks) < 3 || m.attempts != 0 {
		t.Fatal(p, err)
	}
	if variant != "rolling" {
		cutoff, err = time.Parse(time.RFC3339Nano, p.Checks[2].To)
		if err != nil || !cutoff.Before(start.Add(90*24*time.Hour+2*time.Minute)) {
			t.Fatal("invalid preflight boundary", err)
		}
	}
	scope.Boundary = p.Boundary
	phase = "first"
	db := workspace(t)
	save := func(force bool) error {
		if force {
			return db.Save(t.Context(), path)
		}
		return nil
	}
	if err = c.DownloadReviewed(t.Context(), scope, db, nop, save); err != nil {
		t.Fatal(err)
	}
	before := db.Info.Rows
	db = workspace(t)
	if err = db.Load(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	if before != days || db.Info.Rows != days || db.Info.Issues > 3 {
		t.Fatalf("expected %d events on first pass, got %d, reopened %d, gaps %d", days, before, db.Info.Rows, db.Info.Issues)
	}
	if variant != "empty" && days < 180 {
		if db.Info.Issues == 0 {
			t.Fatal("did not retain denied periods")
		}
		if err = json.Unmarshal(db.Work.Request, &scope); err != nil {
			t.Fatal(err)
		}
		phase = "retry"
		if err = c.Download(t.Context(), scope, db, nop, save); err != nil {
			t.Fatal(err)
		}
		db = workspace(t)
		if err = db.Load(t.Context(), path); err != nil {
			t.Fatal(err)
		}
	}
	want := 180
	if variant == "empty" {
		want = 90
	}
	if db.Info.Rows != want || db.Info.Duplicates != 0 || db.Info.Issues != 0 || len(db.Info.Unmatched) != 0 || m.attempts != 0 || db.Info.Paused {
		t.Fatal(db.Info.Rows, db.Info.Duplicates, db.Info.Issues)
	}
	if variant != "empty" {
		phase = "compare"
		comparison, err := c.Reconcile(t.Context(), db, nop)
		if err != nil || comparison.Different != 0 || comparison.Unavailable != 0 || comparison.Matched != 180 {
			t.Fatal("failed daily comparison", err)
		}
		db.Info.Comparison = comparison
		if err = save(true); err != nil {
			t.Fatal(err)
		}
		reopened := workspace(t)
		if err = reopened.Load(t.Context(), path); err != nil || reopened.Info.Comparison == nil || reopened.Info.Comparison.Matched != 180 {
			t.Fatal("comparison lost on reopen", err)
		}
	}
	t.Logf("Before recovery %d events. Reopened %d events across %d windows with %d scoped simulated requests and zero duplicates", before, db.Info.Rows, len(db.Info.Sources), count)
}
