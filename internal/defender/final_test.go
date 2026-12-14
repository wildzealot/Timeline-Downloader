package defender

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"timeline-downloader/internal/timeline"
)

// The long-history fixtures emit exactly one event at the start of each
// disjoint window. Their independent final summaries can span many windows.
func recountFixture(t *testing.T, req *http.Request, q string, a, b time.Time, done map[string]bool) (*http.Response, error) {
	t.Helper()
	if !strings.Contains(q, "Total=count()") {
		t.Fatal("unexpected event replay", q)
	}
	days := map[string]int{}
	for key := range done {
		fields := strings.Fields(key)
		if fields[0] != strings.Fields(q)[0] {
			continue
		}
		stamp, err := time.Parse(time.RFC3339Nano, fields[1])
		if err != nil {
			t.Fatal(err)
		}
		if !stamp.Before(a) && stamp.Before(b) {
			days[iso(stamp.Truncate(24*time.Hour))]++
		}
	}
	var rows []string
	for day, n := range days {
		rows = append(rows, fmt.Sprintf(`{"Total":%d,"Bucket":"%s"}`, n, day))
	}
	return reply(req, `{"results":[`+strings.Join(rows, ",")+`]}`)
}

func finalReply(req *http.Request, q string, a time.Time, ids ...int) (*http.Response, error) {
	var rows []string
	if strings.Contains(q, "summarize") {
		if len(ids) > 0 {
			rows = append(rows, fmt.Sprintf(`{"Total":%d,"Bucket":"%s"}`, len(ids), iso(a.Truncate(24*time.Hour))))
		}
	} else {
		for _, id := range ids {
			rows = append(rows, fmt.Sprintf(`{"Timestamp":"%s","DeviceName":"host.example.org","ReportId":%d}`, iso(a), id))
		}
	}
	return reply(req, `{"results":[`+strings.Join(rows, ",")+`]}`)
}

func TestFinalPassSeparatesProvidersAndKeepsDeniedIntervals(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := scopeFor(6 * time.Hour)
		s.Tables = []string{"DeviceEvents", "DeviceFileEvents"}
		s.Archive = "logs"
		s.Workspace = "00000000-0000-0000-0000-000000000002"
		s.Boundary = s.From + 3*time.Hour.Milliseconds()
		c, _ := reviewFixture(t, &reviewSession{})
		db := workspace(t)
		db.Work.Request, _ = json.Marshal(s)
		db.Info.Start, db.Info.End = s.From, s.To
		db.Info.Comparison = newCheck(s)
		for _, part := range s.parts(s.Boundary) {
			for _, table := range s.Tables {
				src := timeline.Source{Name: table, Provider: part.provider, From: iso(part.from), To: iso(part.to)}
				if table == "DeviceFileEvents" && part.provider == logs {
					src.Issue = "HTTP 403"
				}
				db.AddSource(src)
			}
		}
		archiveCalls, graphCalls := 0, 0
		archive := fakeReader(func(ctx context.Context, q string, a, b time.Time) ([][]byte, error) {
			archiveCalls++
			if a.UnixMilli() != s.From || b.UnixMilli() != s.Boundary || !strings.Contains(q, "bin(TimeGenerated, 1d)") || !strings.Contains(q, "DeviceEvents") {
				t.Fatal(q)
			}
			return nil, nil
		})
		graph := fakeReader(func(ctx context.Context, q string, a, b time.Time) ([][]byte, error) {
			graphCalls++
			if a.UnixMilli() != s.Boundary || b.UnixMilli() != s.To || !strings.Contains(q, "bin(Timestamp, 1d)") {
				t.Fatal(q)
			}
			return nil, nil
		})
		if err := c.finalPass(Queued(t.Context(), false), db, graph, archive, nop); err != nil {
			t.Fatal(err)
		}
		check := db.Info.Comparison
		if check.State != timeline.Incomplete || check.Unavailable != 1 || check.Empty != 3 || graphCalls != 2 || archiveCalls != 1 || db.Work.Recovery.Due() != 0 {
			t.Fatal(graphCalls, archiveCalls, check)
		}
	})
}

func TestFinalPassRepairsLateRowsAndRestartsAtRecount(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		session := &reviewSession{}
		c, _ := reviewFixture(t, session)
		s := scopeFor(time.Hour)
		s.Tables = []string{"DeviceEvents"}
		db := workspace(t)
		var steps []string
		calls := 0
		session.transport = func(req *http.Request) (*http.Response, error) {
			calls++
			q, a, _ := requestWindow(t, req)
			if calls <= 2 {
				return finalReply(req, q, a, 1, 1)
			}
			if calls == 3 {
				if err := db.Mark(1, true); err != nil {
					t.Fatal(err)
				}
				if err := db.Note(1, "analyst"); err != nil {
					t.Fatal(err)
				}
			}
			if calls == 5 || calls == 6 {
				return limitedResponse(req, "120")
			}
			if calls > 6 && !strings.Contains(q, "summarize") {
				t.Fatal("replayed repaired rows")
			}
			return finalReply(req, q, a, 2, 1, 1, 1)
		}
		var full bool
		err := c.Download(Queued(t.Context(), false), s, db, func(step string, _, _, _ int) { steps = append(steps, step) }, func(v bool) error { full = v; return nil })
		if err != nil || !full || calls != 5 || db.Info.Rows != 4 || !db.Info.Sources[1].Supplement || db.Info.Comparison.Recovered != 2 || !db.Info.Paused || db.Info.Comparison.State != timeline.Recovering {
			t.Fatal(err, calls, db.Info.Rows, db.Info.Comparison, db.Work.Recovery)
		}
		for _, step := range []string{"Final check", "Recovering", "Rechecking", "automatic retry"} {
			if !strings.Contains(strings.Join(steps, " "), step) {
				t.Fatal(steps)
			}
		}
		for i := 0; i < 2; i++ {
			at := time.UnixMilli(db.Work.Recovery.Due())
			if time.Until(at) < 119*time.Second {
				t.Fatal("early deadline", at)
			}
			c, _ = reviewFixture(t, session)
			runQueued(t, c, s, db, true)
			if calls != 5+i {
				t.Fatal("early service call", calls)
			}
			time.Sleep(time.Until(at))
			runQueued(t, c, s, db, true)
		}
		out := db.Info.Comparison
		if out.State != timeline.Complete || out.Passes != 3 || out.Recovered != 2 || db.Info.Rows != 4 || out.Matched != 1 || db.Info.CountIssue() || db.Info.Paused || db.Work.Recovery.Due() != 0 {
			t.Fatal(out, db.Info.Rows, db.Work.Recovery)
		}
		page, err := db.Query(t.Context(), timeline.Filter{ID: 1, Size: 2})
		if err != nil || len(page.Events) != 1 || !page.Events[0].Bookmarked || page.Events[0].Note != "analyst" {
			t.Fatal(err, page)
		}
		if _, _, err := comparisonParts(db); err != nil {
			t.Fatal(err)
		}
		if history := db.Info.GraphRecovery; len(history) != 1 || history[0].Phase != finalPhase || history[0].Limited != 2 || history[0].Retries != 2 || history[0].State != "Verified" || history[0].Saved != 4 {
			t.Fatal(history)
		}
	})
}

func TestGraphHistoryTracksDeferredAndRepeatedThrottleGaps(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		session := &reviewSession{}
		c, _ := reviewFixture(t, session)
		s := scopeFor(time.Hour)
		s.Tables = []string{"DeviceProcessEvents", "DeviceNetworkEvents", "DeviceFileEvents"}
		db := workspace(t)
		requests := map[string]int{}
		reads := map[string]int{}
		session.transport = func(req *http.Request) (*http.Response, error) {
			q, a, _ := requestWindow(t, req)
			table := strings.Fields(q)[0]
			requests[table]++
			if table == s.Tables[1] && requests[table] <= 3 {
				return limitedResponse(req, "120")
			}
			if !strings.Contains(q, "summarize") {
				reads[table]++
			}
			return oneRecord(req, q, a)
		}
		runQueued(t, c, s, db, false)
		for pass := 1; pass <= 3; pass++ {
			h := db.Info.GraphRecovery
			if db.Info.CollectionPasses != pass || len(h) != 2 || h[0].Table != s.Tables[1] || h[0].Limited != pass || h[0].Retries != pass-1 || h[1].Table != s.Tables[2] || h[1].Deferred != pass || h[1].Retries != 0 || h[1].Limited != 0 || h[0].State != "Waiting" || h[0].From != iso(time.UnixMilli(s.From)) || h[0].To != iso(time.UnixMilli(s.To)) || db.Info.Rows != 1 || db.Info.Issues != 2 || db.Info.Comparison.Passes != 0 {
				t.Fatal(pass, db.Info.CollectionPasses, h, db.Info.Comparison)
			}
			until := time.UnixMilli(db.Work.Recovery.Due())
			if time.Until(until) < 119*time.Second {
				t.Fatal(until)
			}
			c, _ = reviewFixture(t, session)
			time.Sleep(time.Until(until))
			runQueued(t, c, s, db, true)
		}
		if db.Info.CollectionPasses != 4 || db.Info.Comparison.Passes != 1 || db.Info.Comparison.Matched != 3 || db.Info.CountIssue() || db.Info.Issues != 0 || db.Info.Rows != 3 {
			t.Fatal(db.Info, db.Info.Comparison)
		}
		for i, w := range db.Info.GraphRecovery {
			if w.State != "Verified" || w.Saved != 1 || w.Retries != []int{3, 1}[i] {
				t.Fatal(w)
			}
		}
		for _, table := range s.Tables {
			if reads[table] != 1 {
				t.Fatal(reads)
			}
		}
	})
}

func TestFinalPassBoundedDrift(t *testing.T) {
	for _, mode := range []string{"fewer", "replaced", "changing", "invalid", "denied"} {
		t.Run(mode, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				session := &reviewSession{}
				c, _ := reviewFixture(t, session)
				s := scopeFor(time.Hour)
				s.Tables = []string{"DeviceEvents"}
				db := workspace(t)
				calls := 0
				session.transport = func(req *http.Request) (*http.Response, error) {
					calls++
					q, a, _ := requestWindow(t, req)
					if calls <= 2 {
						return finalReply(req, q, a, 1, 1)
					}
					switch mode {
					case "fewer":
						return finalReply(req, q, a, 1)
					case "replaced":
						return finalReply(req, q, a, 1, 2, 2)
					case "invalid":
						return reply(req, `{"results":[{"Total":2}]}`)
					case "denied":
						return counts(req, 403)
					default:
						if !strings.Contains(q, "summarize") {
							return finalReply(req, q, a, 1, 1)
						}
						return finalReply(req, q, a, 1, 1, 2)
					}
				}
				runQueued(t, c, s, db, false)
				want := maxFinalAttempts
				if mode == "denied" {
					want = 1
				}
				for i := 1; i < want; i++ {
					if db.Info.Comparison.State != timeline.Recovering || !db.Info.Paused || db.Work.Recovery.Due() <= time.Now().UnixMilli() {
						t.Fatal(db.Info.Comparison)
					}
					time.Sleep(time.Until(time.UnixMilli(db.Work.Recovery.Due())))
					runQueued(t, c, s, db, true)
				}
				out := db.Info.Comparison
				if out.State != timeline.Incomplete || out.Passes != want || !db.Info.CountIssue() || db.Info.Rows != 2 || len(db.Info.Sources) != 1 || db.Work.Recovery.Due() != 0 || out.Unavailable+out.Different != 1 {
					t.Fatal(out, db.Work.Recovery)
				}
			})
		})
	}
}

func TestFinalPassKeepsCompletedTablesAndLimitsExtension(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		session := &reviewSession{}
		c, _ := reviewFixture(t, session)
		s := scopeFor(2 * time.Hour)
		s.Tables = []string{"DeviceEvents", "DeviceFileEvents"}
		db := workspace(t)
		var calls []string
		session.transport = func(req *http.Request) (*http.Response, error) {
			q, a, b := requestWindow(t, req)
			if a.UnixMilli() != s.From || b.UnixMilli() != s.To {
				t.Fatal("outside approved scope", a, b)
			}
			calls = append(calls, strings.Fields(q)[0])
			if len(calls) == 4 {
				return limitedResponse(req, "3600")
			}
			return finalReply(req, q, a)
		}
		runQueued(t, c, s, db, false)
		if db.Info.Comparison.Empty != 1 || db.Info.Comparison.Unavailable != 1 || db.Info.Comparison.State != timeline.Recovering {
			t.Fatal(db.Info.Comparison)
		}
		time.Sleep(time.Until(time.UnixMilli(db.Work.Recovery.Due())))
		runQueued(t, c, s, db, true)
		if len(calls) != 5 || calls[4] != s.Tables[1] || db.Info.Comparison.Empty != 2 || db.Info.CountIssue() {
			t.Fatal(calls, db.Info.Comparison)
		}
		s.From, s.To = s.To, time.Now().UnixMilli()
		runQueued(t, c, s, db, true)
		if len(calls) != 9 || db.Info.Comparison.Passes != 1 || db.Info.Comparison.From != iso(time.UnixMilli(s.From)) || db.Info.CountIssue() {
			t.Fatal(calls, db.Info.Comparison)
		}
	})
}
