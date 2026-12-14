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

func limitedResponse(req *http.Request, after string) (*http.Response, error) {
	resp, err := counts(req, 429)
	if after != "" {
		resp.Header.Set("Retry-After", after)
	}
	return resp, err
}

func TestHuntingThrottleWaitsAndRepeatsExactRequest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		session := &reviewSession{}
		c, _ := reviewFixture(t, session)
		a, b := scopeFor(time.Hour).times()
		start := time.Now()
		var waits []string
		calls := 0
		h := huntingSession{client: c, notify: func(name string, done, total, rows int) {
			if strings.Contains(name, "automatic retry") {
				if done != 1 || total != 13 || rows != 200 || !strings.Contains(name, "DeviceNetworkEvents") {
					t.Fatal("lost progress", name, done, total, rows)
				}
				waits = append(waits, name)
			}
		}}
		h.progress("DeviceNetworkEvents", 1, 13, 200)
		session.transport = func(req *http.Request) (*http.Response, error) {
			var body map[string]string
			if json.NewDecoder(req.Body).Decode(&body) != nil || body["Query"] != "DeviceNetworkEvents" || body["Timespan"] != iso(a)+"/"+iso(b) {
				t.Fatal("changed request during rate limit", body)
			}
			calls++
			switch calls {
			case 1:
				return limitedResponse(req, "183")
			case 2:
				if time.Since(start) < 183*time.Second {
					t.Fatal("ignored long Retry-After")
				}
				return limitedResponse(req, time.Now().Add(time.Minute).UTC().Format(http.TimeFormat))
			case 3:
				if time.Since(start) < 243*time.Second {
					t.Fatal("ignored HTTP date")
				}
				return limitedResponse(req, "")
			case 4:
				return counts(req, 200)
			default:
				t.Fatal("retried a successful request")
				return nil, nil
			}
		}
		_, err := h.Query(t.Context(), "DeviceNetworkEvents", a, b)
		if err != nil || calls != 4 || len(waits) != 3 || time.Since(start) != 363*time.Second {
			t.Fatal(err, calls, waits, time.Since(start))
		}
	})
}

func TestHuntingThrottleCancellationAndLimit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		session := &reviewSession{}
		c, _ := reviewFixture(t, session)
		a, b := scopeFor(time.Hour).times()
		calls := 0
		session.transport = func(req *http.Request) (*http.Response, error) {
			calls++
			return limitedResponse(req, "invalid")
		}
		start := time.Now()
		h := huntingSession{client: c, notify: nop}
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		if _, err := h.Query(ctx, "example", a, b); !errors.Is(err, context.DeadlineExceeded) || calls != 1 || time.Since(start) != time.Second {
			t.Fatal("wait was not canceled promptly", err, calls, time.Since(start))
		}
		// A second run on this connection still owes the rest of the wait.
		again := huntingSession{client: c, notify: nop}
		if _, err := again.Query(t.Context(), "example", a, b); !errors.Is(err, errThrottled) || calls != 2+maxHuntingRetries || time.Since(start) > maxHuntingWait+time.Second {
			t.Fatal("unbounded throttling", err, calls, time.Since(start))
		}
		before := time.Now()
		if _, err := again.Query(t.Context(), "example", a, b); !errors.Is(err, errThrottled) || calls != 2+maxHuntingRetries || !time.Now().Equal(before) {
			t.Fatal("bypassed pending cooldown", err, calls)
		}
	})
}

func TestHuntingRetryGapsFromProcessOnlyCase(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		session := &reviewSession{}
		c, _ := reviewFixture(t, session)
		s := scopeFor(7 * 24 * time.Hour)
		s.Accounts, s.Alerts = []string{"user@example.org"}, true
		a, b := s.times()
		db := workspace(t)
		// Model a prior release that committed only Process and recorded
		// two network gaps and eleven unattempted tables.
		db.Info.Tenant = c.Tenant
		db.Work.Request, _ = json.Marshal(s)
		if err := db.AddWindow(t.Context(), a, b, "DeviceProcessEvents", [][]byte{record(a)}); err != nil {
			t.Fatal(err)
		}
		db.Info.Sources[0].Provider = hunting
		if err := db.Note(1, "analyst note"); err != nil {
			t.Fatal(err)
		}
		plan, err := s.Validate(time.Now())
		if err != nil {
			t.Fatal(err)
		}
		for _, table := range plan.Tables[1:] {
			if table == "DeviceNetworkEvents" {
				gap(db, table, a, a.Add(time.Hour), errThrottled.Error(), hunting)
				gap(db, table, a.Add(time.Hour), b, errThrottled.Error(), hunting)
			} else {
				gap(db, table, a, b, "Not run · "+errThrottled.Error(), hunting)
			}
		}
		if db.Info.Issues != 13 {
			t.Fatal(db.Info.Issues)
		}
		if err := db.AnalyzeHunts(t.Context()); err != nil {
			t.Fatal(err)
		}
		initial := db.Hunts(timeline.HuntQuery{Tab: "network"})
		if initial.Count != 0 || initial.Books[3].Issues != 2 {
			t.Fatal("missing hunt gaps", initial.Books)
		}
		sent := map[string]int{}
		session.transport = func(req *http.Request) (*http.Response, error) {
			var body map[string]string
			if json.NewDecoder(req.Body).Decode(&body) != nil {
				t.Fatal("invalid request")
			}
			q := body["Query"]
			table := strings.Fields(q)[0]
			if table == "DeviceProcessEvents" {
				t.Fatal("recollected verified events")
			}
			sent[table]++
			if table == "DeviceNetworkEvents" && sent[table] == 2 {
				return limitedResponse(req, "180")
			}
			resp, err := counts(req, 200)
			data := `{"results":[{"Expected":1}]}`
			if !strings.Contains(q, "summarize") {
				data = fmt.Sprintf(`{"results":[{"Timestamp":"%s","DeviceName":"host.example.org","AccountUpn":"user@example.org","ActionType":"Observed"}]}`, iso(a))
			}
			resp.Body = io.NopCloser(strings.NewReader(data))
			return resp, err
		}
		if err := c.Download(t.Context(), s, db, nop, func(bool) error { return nil }); err != nil {
			t.Fatal(err)
		}
		if db.Info.Issues != 0 || db.Info.Rows != 13 || len(sent) != 12 || sent["DeviceNetworkEvents"] != 3 || db.Info.Paused || len(db.Info.CategoryCounts) != 7 {
			t.Fatal(sent, db.Info)
		}
		if err := db.AnalyzeHunts(t.Context()); err != nil {
			t.Fatal(err)
		}
		recovered := db.Hunts(timeline.HuntQuery{Tab: "network"})
		if recovered.Count != 1 || recovered.Books[3].Issues != 0 || recovered.Books[2].Count == 0 {
			t.Fatal("hunt lost recovered tables", recovered.Books)
		}
		p, err := db.Query(t.Context(), timeline.Filter{Kind: "Process", Size: 2})
		if err != nil || p.Total != 1 || p.Events[0].Note != "analyst note" {
			t.Fatal(err, p.Events)
		}
	})
}

func TestHuntingPreflightAndSmallTablesFirst(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		session := &reviewSession{}
		c, _ := reviewFixture(t, session)
		s := scopeFor(time.Hour)
		s.Tables = []string{"DeviceProcessEvents", "DeviceNetworkEvents", "DeviceFileEvents"}
		var order []string
		calls := 0
		start := time.Now()
		session.transport = func(req *http.Request) (*http.Response, error) {
			var body map[string]string
			if json.NewDecoder(req.Body).Decode(&body) != nil {
				t.Fatal("invalid request")
			}
			table := strings.Fields(body["Query"])[0]
			calls++
			if calls == 1 {
				return limitedResponse(req, "240")
			}
			if time.Since(start) < 4*time.Minute {
				t.Fatal("preflight retried too early")
			}
			resp, err := counts(req, 200)
			if strings.Contains(body["Query"], "First=min") {
				count := map[string]int{"DeviceProcessEvents": 19000, "DeviceNetworkEvents": 9000, "DeviceFileEvents": 22}[table]
				resp.Body = io.NopCloser(strings.NewReader(fmt.Sprintf(`{"results":[{"Expected":%d}]}`, count)))
			} else {
				order = append(order, table)
			}
			return resp, err
		}
		plan, err := c.Preflight(t.Context(), s, nop)
		if err != nil || len(plan.Checks) != 3 {
			t.Fatal(plan, err)
		}
		s.Boundary = plan.Boundary
		db := workspace(t)
		if err = c.DownloadReviewed(t.Context(), s, db, nop, func(bool) error { return nil }); err != nil {
			t.Fatal(err)
		}
		if strings.Join(order, ",") != "DeviceFileEvents,DeviceNetworkEvents,DeviceProcessEvents" || db.Info.Issues != 0 || db.Info.Rows != 0 {
			t.Fatal("preflight order or download count mismatch", order, db.Info)
		}
		if time.Since(start) < 4*time.Minute+10*time.Second {
			t.Fatal("after throttling the client did not pace requests", time.Since(start))
		}
	})
}
