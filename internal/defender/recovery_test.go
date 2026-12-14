package defender

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"
	"timeline-downloader/internal/timeline"
)

func reply(req *http.Request, data string) (*http.Response, error) {
	res, err := counts(req, 200)
	res.Body = io.NopCloser(strings.NewReader(data))
	return res, err
}
func requestWindow(t *testing.T, req *http.Request) (string, time.Time, time.Time) {
	t.Helper()
	var data struct{ Query, Timespan string }
	if json.NewDecoder(req.Body).Decode(&data) != nil {
		t.Fatal("invalid body")
	}
	start, end, ok := strings.Cut(data.Timespan, "/")
	a, e1 := time.Parse(time.RFC3339Nano, start)
	b, e2 := time.Parse(time.RFC3339Nano, end)
	if !ok || e1 != nil || e2 != nil || !a.Before(b) {
		t.Fatal(data)
	}
	return data.Query, a, b
}
func oneRecord(req *http.Request, q string, a time.Time) (*http.Response, error) {
	if strings.Contains(q, "summarize") {
		return reply(req, fmt.Sprintf(`{"results":[{"Total":1,"Bucket":"%s"}]}`, iso(a.Truncate(24*time.Hour))))
	}
	return reply(req, fmt.Sprintf(`{"results":[{"Timestamp":"%s","DeviceName":"host.example.org","ActionType":"Observed","AlertId":"a1"}]}`, iso(a)))
}

func runQueued(t *testing.T, c *Client, s Scope, db *timeline.Store, auto bool) int {
	t.Helper()
	writes := 0
	err := c.Download(Queued(t.Context(), auto), s, db, nop, func(bool) error { writes++; return nil })
	if err != nil {
		t.Fatal(err)
	}
	return writes
}

func TestPersistentGraphDeadlines(t *testing.T) {
	for _, seconds := range []int{900, 7200, 86400} {
		t.Run(strconv.Itoa(seconds), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				transport := &reviewSession{}
				c, _ := reviewFixture(t, transport)
				s := scopeFor(time.Hour)
				db := workspace(t)
				start := time.Now()
				calls := 0
				transport.transport = func(req *http.Request) (*http.Response, error) {
					calls++
					if calls == 1 {
						return limitedResponse(req, strconv.Itoa(seconds))
					}
					q, a, _ := requestWindow(t, req)
					return oneRecord(req, q, a)
				}
				writes := runQueued(t, c, s, db, false)
				until := start.Add(time.Duration(seconds) * time.Second)
				if calls != 1 || !time.Now().Equal(start) || writes < 3 || db.Info.Rows != 0 || db.Info.Issues != 7 || db.Work.Recovery.Due() != until.UnixMilli() || !db.Info.Paused {
					t.Fatal(calls, writes, db.Work.Recovery, db.Info.Issues)
				}
				// A new session must honor the persisted deadline even on manual retry.
				c, _ = reviewFixture(t, transport)
				time.Sleep(time.Until(until) - time.Millisecond)
				runQueued(t, c, s, db, true)
				if calls != 1 {
					t.Fatal("early retry", calls)
				}
				time.Sleep(time.Millisecond)
				runQueued(t, c, s, db, true)
				if db.Info.Paused || db.Info.Issues != 0 || db.Info.Rows != 7 || calls != 15+7 || db.Work.Recovery.Due() != 0 || db.Info.CountIssue() {
					t.Fatal(calls, db.Info, db.Work.Recovery)
				}
			})
		})
	}
}

func TestLimitAtSourceReviewQueuesOnlyAfterApproval(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		session := &reviewSession{}
		c, _ := reviewFixture(t, session)
		s := scopeFor(time.Hour)
		calls := 0
		session.transport = func(req *http.Request) (*http.Response, error) {
			calls++
			if calls == 1 {
				return limitedResponse(req, "7200")
			}
			return reply(req, `{"results":[]}`)
		}
		ctx := Queued(t.Context(), false)
		p, err := c.Preflight(ctx, s, nop)
		if err != nil || !p.CanQueue || calls != 1 {
			t.Fatal(err, p.CanQueue, calls)
		}
		s.Boundary = p.Boundary
		db := workspace(t)
		if err = c.DownloadReviewed(ctx, s, db, nop, func(bool) error { return nil }); err != nil {
			t.Fatal(err)
		}
		if db.Info.Issues != 7 || calls != 1 || db.Work.Recovery.Due() != time.Now().Add(2*time.Hour).UnixMilli() {
			t.Fatal(db.Info.Issues, calls, db.Work.Recovery)
		}
		time.Sleep(2 * time.Hour)
		runQueued(t, c, s, db, true)
		if calls != 8+7 || db.Info.Issues != 0 || db.Info.CountIssue() {
			t.Fatal(calls, db.Info)
		}
	})
}

func TestLastIntervalSurvivesRestart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		transport := &reviewSession{}
		c, _ := reviewFixture(t, transport)
		s := scopeFor(105 * 24 * time.Hour)
		s.Extended = true
		p, _ := s.Validate(time.Now())
		if p.Windows < 100 {
			t.Fatal("fixture too short")
		}
		db := workspace(t)
		done := map[string]bool{}
		limited := false
		var first []string
		var starts []int64
		transport.transport = func(req *http.Request) (*http.Response, error) {
			q, a, b := requestWindow(t, req)
			key := strings.Fields(q)[0] + " " + iso(a) + " " + iso(b)
			if len(done) == p.Windows {
				return recountFixture(t, req, q, a, b, done)
			}
			if done[key] {
				t.Fatal("requested a committed interval", key)
			}
			if len(done) == p.Windows-1 && !limited {
				limited = true
				return limitedResponse(req, "7200")
			}
			if strings.Contains(q, "summarize") {
				first = append(first, strings.Fields(q)[0])
				starts = append(starts, a.UnixMilli())
			} else {
				done[key] = true
			}
			return oneRecord(req, q, a)
		}
		writes := runQueued(t, c, s, db, false)
		if !limited || len(done) != p.Windows-1 || db.Info.Issues != 1 || writes < p.Windows+2 || starts[0] != s.From || starts[7] <= starts[0] {
			t.Fatal(len(done), writes, db.Info.Issues, starts)
		}
		for i, table := range devices {
			if first[i] != table {
				t.Fatal(first[:7])
			}
		}
		if err := db.Note(1, "keep me"); err != nil {
			t.Fatal(err)
		}
		if err := db.Mark(1, true); err != nil {
			t.Fatal(err)
		}
		time.Sleep(2 * time.Hour)
		c, _ = reviewFixture(t, transport)
		runQueued(t, c, s, db, true)
		if db.Info.Rows != p.Windows || db.Info.Issues != 0 || len(done) != p.Windows || db.Info.Paused || db.Info.CountIssue() {
			t.Fatal(db.Info.Rows, len(done), db.Info.Issues)
		}
		page, err := db.Query(t.Context(), timeline.Filter{ID: 1, Size: 5})
		if err != nil || len(page.Events) != 1 || page.Events[0].Note != "keep me" || !page.Events[0].Bookmarked {
			t.Fatal(err, page)
		}
	})
}

func TestGrowingBackoffAndSourceFairness(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		session := &reviewSession{}
		c, _ := reviewFixture(t, session)
		s := scopeFor(4 * time.Hour)
		s.Tables = []string{"DeviceProcessEvents", "DeviceNetworkEvents", "DeviceFileEvents"}
		db := workspace(t)
		var order []string
		calls := 0
		session.transport = func(req *http.Request) (*http.Response, error) {
			calls++
			if calls < 3 {
				return limitedResponse(req, "")
			}
			q, a, b := requestWindow(t, req)
			table := strings.Fields(q)[0]
			order = append(order, table)
			if len(order) == 1 && table == s.Tables[0] && b.Sub(a) >= 4*time.Hour {
				return reply(req, fmt.Sprintf(`{"results":[{"Total":8000,"Bucket":"%s"}]}`, iso(a.Truncate(24*time.Hour))))
			}
			return reply(req, `{"results":[]}`)
		}
		for i, delay := range []time.Duration{30 * time.Second, time.Minute} {
			start := time.Now()
			runQueued(t, c, s, db, i > 0)
			if db.Work.Recovery.HuntingAt != start.Add(delay).UnixMilli() || db.Work.Recovery.Slowdown <= i*4 {
				t.Fatal(db.Work.Recovery)
			}
			time.Sleep(delay)
		}
		peak := db.Work.Recovery.Slowdown
		runQueued(t, c, s, db, true)
		if len(order) != 5+3 || order[1] != s.Tables[1] || order[2] != s.Tables[2] || db.Work.Recovery.Slowdown >= peak || db.Info.Issues != 0 || db.Info.CountIssue() {
			t.Fatal(order, db.Work.Recovery)
		}
	})
}

func TestAutomaticDailyReconciliation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		session := &reviewSession{}
		c, _ := reviewFixture(t, session)
		s := scopeFor(48 * time.Hour)
		s.Tables = []string{"DeviceFileEvents"}
		db := workspace(t)
		num := 0
		session.transport = func(req *http.Request) (*http.Response, error) {
			num++
			q, a, _ := requestWindow(t, req)
			if num == 2 {
				a = a.Add(24 * time.Hour)
			}
			return oneRecord(req, q, a)
		}
		runQueued(t, c, s, db, false)
		if db.Info.Rows != 0 || db.Info.Issues != 1 || db.Work.Recovery.Due() == 0 {
			t.Fatal("accepted count on wrong UTC day")
		}
		time.Sleep(time.Minute)
		runQueued(t, c, s, db, true)
		if db.Info.Rows != 1 || db.Info.Issues != 0 || num != 5 || db.Info.CountIssue() {
			t.Fatal(num, db.Info.Rows)
		}
	})
}

func TestSeparateIncidentRetry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		session := &reviewSession{}
		c, _ := reviewFixture(t, session)
		c.Details = true
		s := scopeFor(time.Hour)
		s.Tables = []string{"DeviceEvents"}
		s.Alerts, s.Details = true, true
		db := workspace(t)
		hunts, alerts, incidents := 0, 0, 0
		session.transport = func(req *http.Request) (*http.Response, error) {
			switch {
			case strings.Contains(req.URL.Path, "alerts_v2"):
				alerts++
				return reply(req, `{"id":"a1","incidentId":"i1"}`)
			case strings.Contains(req.URL.Path, "incidents"):
				incidents++
				if incidents == 1 {
					return limitedResponse(req, "900")
				}
				return reply(req, `{"id":"i1"}`)
			}
			hunts++
			q, a, _ := requestWindow(t, req)
			return oneRecord(req, q, a)
		}
		runQueued(t, c, s, db, false)
		if db.Info.Paused || db.Info.Rows != 2 || db.Work.Recovery.DetailsAt == 0 || alerts != 1 || incidents != 1 {
			t.Fatal(db.Work.Recovery, db.Info.Rows, alerts, incidents)
		}
		time.Sleep(15 * time.Minute)
		runQueued(t, c, s, db, true)
		if hunts != 4+2 || alerts != 1 || incidents != 2 || db.Work.Enrichment["a1"].Incident == nil || db.Work.Recovery.Due() != 0 {
			t.Fatal(hunts, alerts, incidents, db.Work.Recovery)
		}
	})
}

func TestReconnectAndTemporaryNetworkLoss(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		session := &reviewSession{}
		c, _ := reviewFixture(t, session)
		s := scopeFor(time.Hour)
		db := workspace(t)
		session.transport = func(req *http.Request) (*http.Response, error) { return counts(req, 401) }
		runQueued(t, c, s, db, false)
		if !db.Work.Recovery.Reconnect || db.Work.Recovery.Due() != 0 || db.Info.Issues != 7 {
			t.Fatal(db.Work.Recovery)
		}
		c, _ = reviewFixture(t, session)
		session.transport = func(req *http.Request) (*http.Response, error) { return nil, context.DeadlineExceeded }
		runQueued(t, c, s, db, true)
		if db.Work.Recovery.Reconnect || db.Work.Recovery.Due() == 0 || db.Info.Issues != 7 {
			t.Fatal(db.Work.Recovery)
		}
		time.Sleep(time.Minute)
		session.transport = func(req *http.Request) (*http.Response, error) { return reply(req, `{"results":[]}`) }
		runQueued(t, c, s, db, true)
		if db.Info.Paused || db.Info.Issues != 0 || len(db.Info.Sources) != 7 {
			t.Fatal(db.Info)
		}
	})
}
