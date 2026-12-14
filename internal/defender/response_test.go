package defender

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestInterruptedGraphBodyRequeuesMissingInterval(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		session := &reviewSession{}
		c, _ := reviewFixture(t, session)
		s := scopeFor(time.Hour)
		s.Tables = []string{"DeviceProcessEvents", "DeviceNetworkEvents"}
		db := workspace(t)
		var calls []string
		session.transport = func(req *http.Request) (*http.Response, error) {
			q, a, _ := requestWindow(t, req)
			table := strings.Fields(q)[0]
			calls = append(calls, table)
			if len(calls) == 4 {
				return reply(req, `{"results":[{"Timestamp":`)
			}
			return oneRecord(req, q, a)
		}
		runQueued(t, c, s, db, false)
		due := db.Work.Recovery.Due()
		if due <= time.Now().UnixMilli() || !db.Info.Paused || db.Info.Rows != 1 || db.Info.Issues != 1 || !db.Info.Sources[1].Retryable {
			t.Fatalf("interrupted transfer not queued: deadline %d, saved %d, gaps %d", due, db.Info.Rows, db.Info.Issues)
		}
		time.Sleep(time.Until(time.UnixMilli(due)))
		runQueued(t, c, s, db, true)
		if len(calls) != 6+2 || calls[4] != s.Tables[1] || calls[5] != s.Tables[1] || calls[6] != s.Tables[0] || calls[7] != s.Tables[1] || db.Info.Rows != 2 || db.Info.Paused || db.Info.Issues != 0 || db.Info.CountIssue() {
			t.Fatal(calls, db.Info.Rows, db.Info.Issues)
		}
	})
}

func TestResponseMustEndCleanly(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		lake       bool
	}{
		{"graph", `{"results":[]}`, false},
		{"logs", `{"tables":[{"columns":[{"name":"Total"}],"rows":[]}]}`, false},
		{"lake", `[{"TableKind":"PrimaryResult","Columns":[{"ColumnName":"Total"}],"Rows":[]},{"FrameType":"DataSetCompletion"}]`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			parse := func(data string) error {
				if tc.name == "graph" {
					request, _ := http.NewRequest(http.MethodPost, endpoint, nil)
					resp, _ := reply(request, data)
					_, e := decode(resp)
					return e
				}
				_, e := decodeWorkspace(json.NewDecoder(strings.NewReader(data)), tc.lake)
				return e
			}
			if e := parse(tc.body + " \n"); e != nil {
				t.Fatal(e)
			}
			if e := parse(tc.body[:len(tc.body)-1]); !transient(e) {
				t.Errorf("cut-off response did not schedule a retry: %v", e)
			}
			for _, suffix := range []string{`{"error":{}}`, "\ntrailing garbage"} {
				if e := parse(tc.body + suffix); e == nil {
					t.Error("trailing data accepted as a verified result")
				}
			}
		})
	}
}

func TestServiceRetryAdviceSurvivesSourceReview(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		session := &reviewSession{}
		c, _ := reviewFixture(t, session)
		db := workspace(t)
		s := scopeFor(time.Hour)
		s.Tables = []string{"DeviceEvents"}
		calls := 0
		session.transport = func(req *http.Request) (*http.Response, error) {
			calls++
			res, err := counts(req, 503)
			res.Header.Set("Retry-After", "7200")
			return res, err
		}
		ctx := Queued(t.Context(), false)
		before := time.Now()
		p, err := c.Preflight(ctx, s, nop)
		if err != nil || !p.CanQueue {
			t.Fatal(p, err)
		}
		s.Boundary = p.Boundary
		if err = c.DownloadReviewed(ctx, s, db, nop, func(bool) error { return nil }); err != nil {
			t.Fatal(err)
		}
		if calls != 1 || db.Work.Recovery.HuntingAt != before.Add(2*time.Hour).UnixMilli() || !time.Now().Equal(before) {
			t.Fatalf("lost server deadline after review: %d calls, elapsed %s, remaining %s", calls, time.Since(before), time.Until(time.UnixMilli(db.Work.Recovery.HuntingAt)))
		}
	})
}

func TestLocalRetryDoesNotThrottleHealthyCase(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		session := &reviewSession{}
		c, _ := reviewFixture(t, session)
		s := scopeFor(time.Hour)
		s.Tables = []string{"DeviceNetworkEvents"}
		interrupted := workspace(t)
		calls := 0
		session.transport = func(req *http.Request) (*http.Response, error) {
			calls++
			if calls == 1 {
				return reply(req, `{"results":[`)
			}
			return reply(req, `{"results":[]}`)
		}
		runQueued(t, c, s, interrupted, false)
		deadline := interrupted.Work.Recovery.Due()
		attempts := interrupted.Work.Recovery.Failures
		if deadline == 0 || attempts != 1 {
			t.Fatal("expected local retry", deadline, attempts)
		}
		// A detail-only wake or early retry should not change the waiting
		// provider's reason, deadline, or failure count.
		reason := interrupted.Info.Sources[0].Issue
		runQueued(t, c, s, interrupted, true)
		if calls != 1 || interrupted.Work.Recovery.Due() != deadline || interrupted.Work.Recovery.Failures != attempts || interrupted.Info.Sources[0].Issue != reason {
			t.Errorf("unrelated wake changed pending transfer: %d calls, %d failures, reason %q", calls, interrupted.Work.Recovery.Failures, interrupted.Info.Sources[0].Issue)
		}
		next, _ := reviewFixture(t, session)
		next.RestorePace(interrupted.Work.Recovery)
		s.Devices = []string{"second.example.test"}
		other := workspace(t)
		runQueued(t, next, s, other, false)
		if calls != 3 || other.Info.Issues != 0 || other.Info.Paused || other.Info.CountIssue() {
			t.Fatal("one interrupted response blocked another target")
		}
	})
}

func TestElapsedReviewDelayDoesNotRestartWait(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		session := &reviewSession{}
		c, _ := reviewFixture(t, session)
		s := scopeFor(time.Hour)
		s.Tables = []string{"DeviceEvents"}
		calls := 0
		session.transport = func(req *http.Request) (*http.Response, error) {
			calls++
			if calls == 1 {
				return limitedResponse(req, "60")
			}
			return reply(req, `{"results":[]}`)
		}
		ctx := Queued(t.Context(), false)
		p, err := c.Preflight(ctx, s, nop)
		if err != nil || !p.CanQueue {
			t.Fatal(p, err)
		}
		s.Boundary = p.Boundary
		time.Sleep(2 * time.Minute)
		db := workspace(t)
		if err = c.DownloadReviewed(ctx, s, db, nop, func(bool) error { return nil }); err != nil {
			t.Fatal(err)
		}
		if calls != 3 || db.Info.Paused || db.Info.Issues != 0 || db.Info.CountIssue() {
			t.Fatal("expired deadline restarted", calls, db.Work.Recovery)
		}
	})
}

func TestFullHistoryAcrossConsecutiveServiceHolds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		session := &reviewSession{}
		c, _ := reviewFixture(t, session)
		scope := scopeFor(180 * 24 * time.Hour)
		scope.Accounts = []string{"analyst@example.test"}
		scope.Alerts, scope.Extended = true, true
		db := workspace(t)
		done := map[string]bool{}
		var deadline time.Time
		waits := []time.Duration{15 * time.Minute, 2 * time.Hour, 24 * time.Hour}
		pauses := 0
		expected := 0
		session.transport = func(req *http.Request) (*http.Response, error) {
			if time.Now().Before(deadline) {
				t.Fatal("request before server deadline", deadline)
			}
			q, a, b := requestWindow(t, req)
			if strings.Contains(q, "First=min(") {
				return counts(req, 200)
			}
			key := strings.Fields(q)[0] + " " + iso(a) + " " + iso(b)
			if len(done) == expected && expected > 0 {
				return recountFixture(t, req, q, a, b, done)
			}
			if done[key] {
				t.Fatal("completed interval repeated", key)
			}
			if pauses < len(waits) && len(done) == []int{0, expected / 2, expected - 1}[pauses] {
				deadline = time.Now().Add(waits[pauses])
				pauses++
				return limitedResponse(req, deadline.UTC().Format(http.TimeFormat))
			}
			if !strings.Contains(q, "summarize") {
				done[key] = true
			}
			return oneRecord(req, q, a)
		}
		ctx := Queued(t.Context(), false)
		p, err := c.Preflight(ctx, scope, nop)
		if err != nil || len(p.Tables) != 13 || p.Windows < 300 {
			t.Fatal(err, len(p.Tables), p.Windows)
		}
		expected = p.Windows
		scope.Boundary = p.Boundary
		if err = c.DownloadReviewed(ctx, scope, db, nop, func(bool) error { return nil }); err != nil {
			t.Fatal(err)
		}
		for i := range waits {
			if pauses != i+1 || !db.Info.Paused || db.Work.Recovery.Due() != deadline.UnixMilli() {
				t.Fatal("incorrect suspension", pauses, db.Work.Recovery)
			}
			time.Sleep(time.Until(deadline))
			c, _ = reviewFixture(t, session)
			runQueued(t, c, scope, db, true)
		}
		if db.Info.Issues != 0 || db.Info.Paused || db.Work.Recovery.Due() != 0 || db.Info.Rows != expected || len(done) != expected || db.Info.Start != scope.From || db.Info.End != scope.To || db.Info.CountIssue() || db.Info.Comparison.Matched != expected {
			t.Fatal("incomplete recovery", db.Info.Issues, db.Info.Rows, expected, len(done))
		}
		if _, _, err = comparisonParts(db); err != nil {
			t.Fatal("coverage is not contiguous", err)
		}
		t.Logf("180 days, %d tables, %d distinct windows, %d service holds", len(p.Tables), len(done), pauses)
	})
}
