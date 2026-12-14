package defender

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestSimulatedHistoryRoundTrip(t *testing.T) {
	for _, variant := range []string{"denied", "empty"} {
		t.Run(variant, func(t *testing.T) { testHistory(t, variant, 90) })
	}
	for days := 1; days <= 180; days++ {
		if testing.Short() && days != 1 && days != 30 && days != 90 && days != 180 {
			continue
		}
		for _, variant := range []string{"rolling", "moving"} {
			t.Run(fmt.Sprintf("%s-%d", variant, days), func(t *testing.T) { testHistory(t, variant, days) })
		}
	}
}

func testHistory(t *testing.T, variant string, days int) {
	// Each simulated customer has an independent clock. Advance through
	// paced requests without real-world waits for 362 history scenarios.
	synctest.Test(t, func(t *testing.T) { checkHistory(t, variant, days) })
}

func checkHistory(t *testing.T, variant string, days int) {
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
	start := time.UnixMilli(scope.From).UTC()
	rolling := variant == "rolling" || variant == "moving"
	// Shift the available range between review, transfer and comparison.
	// The delay differs across limits and sometimes crosses an event.
	transferLimit := limit.Add(time.Duration((days*179)%1320+2) * time.Minute)
	compareLimit := transferLimit.Add(87 * time.Minute)
	observations := func(edge time.Time) int {
		total := 0
		for i := 0; i < 180; i++ {
			if !start.Add(time.Duration(24*i+12) * time.Hour).Before(edge) {
				total++
			}
		}
		return total
	}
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
		if rolling {
			if phase == "first" && from.Before(limit) {
				t.Fatal("requested an interval which failed review")
			}
			if (phase == "check" && from.Before(limit)) ||
				(variant == "moving" && phase == "first" && from.Before(transferLimit)) ||
				(variant == "moving" && phase == "compare" && from.Before(compareLimit)) {
				return &http.Response{StatusCode: 400, Request: req, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"error":{"message":"date range rejected"}}`))}, nil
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
		if strings.Contains(body["Query"], "| summarize Expected=count()") {
			rows = []any{map[string]any{"Expected": len(rows), "First": first, "Last": last}}
		}
		data, _ := json.Marshal(map[string]any{"results": rows})
		return &http.Response{StatusCode: 200, Header: http.Header{}, Request: req, Body: io.NopCloser(strings.NewReader(string(data)))}, nil
	}
	p, err := c.Preflight(t.Context(), scope, nop)
	if err != nil || len(p.Checks) < 3 || m.attempts != 0 {
		t.Fatal(p, err)
	}
	if !rolling {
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
	expected, maxGaps := days, 3
	if variant == "moving" {
		expected, maxGaps = observations(transferLimit), 5
	}
	if before != expected || db.Info.Rows != expected || db.Info.Issues > maxGaps {
		t.Fatalf("expected %d events on first pass, got %d, reopened %d, gaps %d", expected, before, db.Info.Rows, db.Info.Issues)
	}
	if variant != "empty" {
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
		matched := 180
		if variant == "moving" {
			matched = observations(compareLimit)
		}
		if err != nil || comparison.Different != 0 || (comparison.Unavailable > 0) != (variant == "moving") || comparison.Matched != matched {
			t.Fatal("failed daily comparison", err)
		}
		cursor, total, unavailable := start, 0, 0
		for _, interval := range comparison.Intervals {
			if interval.From != iso(cursor) {
				t.Fatal("discontinuous daily comparison", interval.From, cursor)
			}
			cursor, err = time.Parse(time.RFC3339Nano, interval.To)
			if err != nil {
				t.Fatal(err)
			}
			total += interval.Saved
			if interval.Issue != "" {
				unavailable += interval.Saved
			}
		}
		if total != 180 || unavailable+matched != 180 || cursor.UnixMilli() != scope.To {
			t.Fatal("unaccounted observations", total, unavailable, matched)
		}
		db.Info.Comparison = comparison
		if err = save(true); err != nil {
			t.Fatal(err)
		}
		reopened := workspace(t)
		if err = reopened.Load(t.Context(), path); err != nil || reopened.Info.Comparison == nil ||
			reopened.Info.Comparison.Matched != matched || reopened.Info.Comparison.Unavailable != comparison.Unavailable {
			t.Fatal("comparison lost on reopen", err)
		}
	}
	t.Logf("Before recovery %d events. Reopened %d events across %d windows with %d scoped simulated requests and zero duplicates", before, db.Info.Rows, len(db.Info.Sources), count)
}
