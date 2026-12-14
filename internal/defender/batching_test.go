package defender

import (
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"testing/synctest"
	"time"
	"timeline-downloader/internal/worker"
)

func TestDisjointChildRanges(t *testing.T) {
	for _, length := range []int64{1, 2, 5, 566, 604800000} {
		for _, n := range []int{0, 5000, 5001, 8000, 65000, 3000000} {
			first := time.UnixMilli(100).UTC()
			w := worker.TimeChunk{From: first, To: first.Add(time.Duration(length) * time.Millisecond)}
			parts := sizedWindows(w, n)
			if len(parts) > 32 || (n <= maxBatch && len(parts) != 1) {
				t.Fatal(n, length, parts)
			}
			for _, part := range parts {
				if !part.From.Equal(first) || !part.From.Before(part.To) {
					t.Fatal("overlap or gap", part)
				}
				first = part.To
			}
			if !first.Equal(w.To) {
				t.Fatal("tail lost")
			}
		}
	}
}

// A seven-day mixed collection with service holds during counting and reading.
// A fresh client at each retry proves that the saved intervals drive recovery.
// Set TD_LARGE_RECOVERY=1 for the full load, without using a tenant or network.
func TestMixedWindowRecovery(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := scopeFor(chunk)
		s.Accounts = []string{"analyst@example.org"}
		s.Alerts = true
		session := &reviewSession{}
		c, _ := reviewFixture(t, session)
		db := workspace(t)
		plan, e := s.Validate(time.Now())
		if e != nil || len(plan.Tables) != 13 {
			t.Fatal(plan, e)
		}
		sizes := []int{140, 8200, 5250, 60, 87, 53, 250, 90, 0, 4, 76, 0, 0}
		if os.Getenv("TD_LARGE_RECOVERY") == "1" {
			sizes = []int{20000, 68000, 52000, 350, 7500, 5500, 25500, 230, 0, 20, 7900, 0, 0}
		}
		total := 0
		counts := map[string]int{}
		for i, name := range plan.Tables {
			counts[name] = sizes[i]
			total += sizes[i]
		}
		calls, holds := 0, 0
		until := time.Time{}
		seen := map[string]bool{}
		session.transport = func(req *http.Request) (*http.Response, error) {
			q, a, b := requestWindow(t, req)
			name := strings.Fields(q)[0]
			n, ok := counts[name]
			if !ok || time.Now().Before(until) {
				t.Fatal("unexpected or early request", name)
			}
			if strings.Contains(q, "Expected=count()") {
				return reply(req, fmt.Sprintf(`{"results":[{"Expected":%d}]}`, n))
			}
			calls++
			if n > maxBatch && b.Sub(a) >= chunk && (len(seen) != total || !strings.Contains(q, "Total=count()")) {
				t.Fatal("repeated oversized parent count", name)
			}
			if calls == 9 || calls == 14 || calls == 26 || calls == 51 {
				holds++
				until = time.Now().Add(120 * time.Second)
				return limitedResponse(req, "120")
			}
			d := s.To - s.From
			index := func(ms int64) int64 { return ((ms-s.From)*int64(n) + d - 1) / d }
			days := map[string]int{}
			var records []string
			for i := index(a.UnixMilli()); i < index(b.UnixMilli()); i++ {
				stamp := time.UnixMilli(s.From + i*d/int64(n)).UTC()
				if strings.Contains(q, "summarize") {
					days[iso(stamp.Truncate(24*time.Hour))]++
					continue
				}
				key := fmt.Sprintf("%s-%d", name, i)
				if seen[key] {
					t.Fatal("replayed verified event", key)
				}
				seen[key] = true
				records = append(records, fmt.Sprintf(`{"Timestamp":"%s","ReportId":%d,"ActionType":"Observed","DeviceName":"host.example.org"}`, iso(stamp), i))
			}
			for day, count := range days {
				records = append(records, fmt.Sprintf(`{"Total":%d,"Bucket":"%s"}`, count, day))
			}
			return reply(req, `{"results":[`+strings.Join(records, ",")+`]}`)
		}
		ctx := Queued(t.Context(), false)
		p, err := c.Preflight(ctx, s, nop)
		if err != nil {
			t.Fatal(err)
		}
		s.Boundary = p.Boundary
		if err = c.DownloadReviewed(ctx, s, db, nop, func(bool) error { return nil }); err != nil {
			t.Fatal(err)
		}
		for i := 0; db.Info.Paused && i < 8; i++ {
			at := time.UnixMilli(db.Work.Recovery.HuntingAt)
			if !at.Equal(until) || db.Info.Issues == 0 || db.Work.SourceMatches != total {
				t.Fatal("incorrect hold or lost plan", db.Work.Recovery, db.Work.SourceMatches)
			}
			c, _ = reviewFixture(t, session)
			time.Sleep(time.Until(at))
			runQueued(t, c, s, db, true)
		}
		if holds < 2 || db.Info.Issues != 0 || db.Info.Paused || len(seen) != total || db.Info.Rows != total || db.Work.SourceMatches != total || db.Info.CountIssue() || db.Info.Comparison.State != "Complete" {
			t.Fatal(holds, db.Info.Issues, len(seen), total, db.Info.Rows, db.Work.SourceMatches)
		}
		if _, _, err = comparisonParts(db); err != nil {
			t.Fatal("missing interval", err)
		}
		t.Logf("Verified %d unique synthetic records from %d tables after %d throttles, %d collection requests", total, len(counts), holds, calls)
	})
}
