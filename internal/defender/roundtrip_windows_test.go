package defender

import (
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSimulatedHistoryRoundTrip(t *testing.T) {
	for _, variant := range []string{"all", "denied", "empty"} {
		t.Run(variant, func(t *testing.T) {
			m := &reviewSession{}
			c, scope := reviewFixture(t, m)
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
				if e1 != nil || e2 != nil || !from.Before(to) {
					t.Fatal(bounds)
				}
				historical := !to.After(cutoff)
				if variant == "denied" && phase == "check" && historical {
					return counts(req, 403)
				}
				if variant == "denied" && phase == "first" && historical {
					t.Fatal("requested skipped historical data")
				}
				if phase == "retry" && !historical {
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
						rows = append(rows, json.RawMessage(record(stamp)))
					}
				}
				if strings.Contains(body["Query"], "| summarize") {
					rows = []any{map[string]any{"Expected": len(rows), "First": first, "Last": last}}
				}
				data, _ := json.Marshal(map[string]any{"results": rows})
				return &http.Response{StatusCode: 200, Header: http.Header{}, Request: req, Body: io.NopCloser(strings.NewReader(string(data)))}, nil
			}
			p, err := c.Preflight(t.Context(), scope, nop)
			if err != nil || len(p.Checks) != 3 || m.attempts != 0 {
				t.Fatal(p, err)
			}
			cutoff, err = time.Parse(time.RFC3339Nano, p.Checks[2].To)
			if err != nil || !cutoff.Before(start.Add(90*24*time.Hour+2*time.Minute)) {
				t.Fatal("invalid preflight boundary", err)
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
			if variant == "denied" {
				if db.Info.Rows != 90 || db.Info.Issues != 1 {
					t.Fatal(db.Info.Rows, db.Info.Issues)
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
			t.Logf("Before recovery %d events. Reopened %d events across %d windows with %d scoped simulated requests and zero duplicates", before, db.Info.Rows, len(db.Info.Sources), count)
		})
	}
}
