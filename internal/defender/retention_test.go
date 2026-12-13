package defender

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestNonMidnightCutoffAtReview(t *testing.T) {
	s := scopeFor(90 * 24 * time.Hour)
	a, b := s.times()
	for _, offset := range []time.Duration{3*time.Minute + 10*time.Second, 43*24*time.Hour + 11*time.Hour + 23*time.Minute, b.Sub(a) - 4*time.Minute} {
		cut := a.Add(offset)
		calls := 0
		r := fakeReader(func(_ context.Context, q string, from, to time.Time) ([][]byte, error) {
			calls++
			if from.Before(a) || to.After(b) || !from.Before(to) || !strings.Contains(q, "summarize") {
				t.Fatal("invalid review request")
			}
			if from.Before(cut) {
				return nil, errDateRange
			}
			return [][]byte{[]byte(`{"Expected":0}`)}, nil
		})
		var stop error
		budget := maxProbeSplits
		checked := probe(t.Context(), r, s, "DeviceEvents", span{hunting, a, b}, &stop, &budget)
		cursor := b
		for _, v := range checked {
			if iso(cursor) != v.To || v.Issue != "" && cursor.After(cut.Add(time.Minute)) {
				t.Fatalf("missed available time up to %s with cutoff %s", cursor, cut)
			}
			cursor, _ = time.Parse(time.RFC3339Nano, v.From)
			if v.Issue == "" && cursor.Before(cut) {
				t.Fatal("counted a failed range")
			}
		}
		if !cursor.Equal(a) || calls > 26 {
			t.Fatal("unbounded search or missing period", calls, cursor)
		}
	}
}

// An explicit time-range rejection can happen long after Check sources, or
// between the count and the records request for an otherwise readable week.
func TestMovedCutoffDuringTransfer(t *testing.T) {
	for _, stage := range []string{"count", "records"} {
		t.Run(stage, func(t *testing.T) {
			s := scopeFor(chunk)
			s.Tables = []string{"DeviceEvents"}
			start, end := s.times()
			cut := start.Add(2*24*time.Hour + 3*time.Hour + 17*time.Minute)
			events := []time.Time{start, cut.Add(-time.Millisecond), cut.Add(2 * time.Minute), end.Add(-time.Millisecond)}
			db := workspace(t)
			db.Work.Request, _ = json.Marshal(s)
			calls, retry, firstCount := 0, false, true
			var edge time.Time
			r := fakeReader(func(ctx context.Context, q string, a, b time.Time) ([][]byte, error) {
				calls++
				if a.Before(start) || b.After(end) || !a.Before(b) || retry && b.After(edge) {
					t.Fatalf("query escaped unresolved dates %s – %s", a, b)
				}
				count := strings.Contains(q, "summarize")
				if !retry && a.Before(cut) && !(stage == "records" && count && firstCount) {
					return nil, errDateRange
				}
				firstCount = false
				var rows [][]byte
				for _, at := range events {
					if !at.Before(a) && at.Before(b) {
						rows = append(rows, record(at))
					}
				}
				if count {
					return [][]byte{fmt.Appendf(nil, `{"Expected":%d}`, len(rows))}, nil
				}
				return rows, nil
			})
			if err := Collect(t.Context(), s, r, db, nop); err != nil {
				t.Fatal(err)
			}
			if db.Info.Rows != 2 || db.Info.Issues != 1 || calls > 34 {
				t.Fatalf("rows=%d gaps=%d calls=%d", db.Info.Rows, db.Info.Issues, calls)
			}
			for _, source := range db.Info.Sources {
				if source.Issue != "" {
					edge, _ = time.Parse(time.RFC3339Nano, source.To)
					if source.From != iso(start) || edge.Before(cut) || edge.Sub(cut) > time.Minute {
						t.Fatalf("unexpected gap %+v, cutoff %s", source, cut)
					}
				}
			}
			retry = true
			if err := Collect(t.Context(), s, r, db, nop); err != nil || db.Info.Rows != 4 || db.Info.Issues != 0 {
				t.Fatal("gap recovery", err, db.Info.Rows, db.Info.Issues)
			}
			if _, _, err := comparisonParts(db); err != nil {
				t.Fatal("restored windows must cover the original scope exactly once", err)
			}
		})
	}
}

func TestMovedCutoffDuringDailyComparison(t *testing.T) {
	s := scopeFor(chunk)
	s.Tables = []string{"DeviceEvents"}
	start, end := s.times()
	cut := start.Add(11*time.Hour + 23*time.Minute)
	samples := []time.Time{cut.Add(-time.Hour), cut.Add(2 * time.Minute), end.Add(-time.Second)}
	db := workspace(t)
	rows := [][]byte{record(samples[0]), record(samples[1]), record(samples[2])}
	if err := db.AddWindow(t.Context(), start, end, s.Tables[0], rows); err != nil {
		t.Fatal(err)
	}
	parts := []comparisonPart{{s.Tables[0], span{hunting, start, end}}}
	calls := 0
	r := fakeReader(func(ctx context.Context, q string, a, b time.Time) ([][]byte, error) {
		calls++
		if a.Before(start) || b.After(end) || !a.Before(b) || !strings.Contains(q, "summarize") {
			t.Fatal("comparison should only request scoped summaries")
		}
		if a.Before(cut) {
			return nil, errDateRange
		}
		var counts [][]byte
		for _, at := range samples {
			if !at.Before(a) && at.Before(b) {
				counts = append(counts, fmt.Appendf(nil, `{"Bucket":"%s","Total":1}`, iso(at.Truncate(24*time.Hour))))
			}
		}
		if strings.Contains(q, "Expected=count()") {
			return [][]byte{fmt.Appendf(nil, `{"Expected":%d}`, len(counts))}, nil
		}
		return counts, nil
	})
	result, err := compareCounts(t.Context(), s, db, parts, r, nil, nop)
	if err != nil || result.Matched != 2 || result.Different != 0 || result.Unavailable == 0 || calls > 34 {
		t.Fatalf("incomplete daily comparison %+v, requests=%d, err=%v", result, calls, err)
	}
	cursor, unseen := start, 0
	for _, v := range result.Intervals {
		if v.From != iso(cursor) {
			t.Fatal("overlap or missing dates", v)
		}
		cursor, err = time.Parse(time.RFC3339Nano, v.To)
		if err != nil {
			t.Fatal(err)
		}
		if v.Issue != "" {
			unseen += v.Saved
			if cursor.After(cut.Add(time.Minute)) {
				t.Fatal("available dates marked unavailable", v)
			}
		}
	}
	if !cursor.Equal(end) || unseen != 1 || db.Info.Rows != 3 {
		t.Fatal("incorrect partition of saved events", cursor, unseen, db.Info.Rows)
	}
}

func TestDateRecoveryStopsOnDenial(t *testing.T) {
	for _, failure := range []error{errAccess, errTableAccess, errThrottled} {
		t.Run(failure.Error(), func(t *testing.T) {
			a, b := scopeFor(chunk).times()
			calls := 0
			db := workspace(t)
			reader := fakeReader(func(context.Context, string, time.Time, time.Time) ([][]byte, error) {
				calls++
				if calls == 1 {
					return nil, errDateRange
				}
				return nil, failure
			})
			c := collector{Reader: reader, store: db, table: "DeviceEvents", provider: hunting, emit: func() {}}
			err := c.fetch(t.Context(), a, b)
			if calls != 2 || !errors.Is(err, failure) || db.Info.Issues != 1 || db.Info.Rows != 0 {
				t.Fatalf("requests=%d, err=%v, gaps=%d", calls, err, db.Info.Issues)
			}
		})
	}
}

func TestDateRecoveryHonorsDurationLimitsAndCancellation(t *testing.T) {
	s := scopeFor(chunk)
	s.Tables = []string{"DeviceEvents"}
	a, b := s.times()
	calls := 0
	r := fakeReader(func(ctx context.Context, q string, from, to time.Time) ([][]byte, error) {
		calls++
		if to.Sub(from) > chunk/2 {
			return nil, errDateRange
		}
		if strings.Contains(q, "summarize") {
			return [][]byte{[]byte(`{"Expected":1}`)}, nil
		}
		return [][]byte{record(from)}, nil
	})
	db := workspace(t)
	if err := Collect(t.Context(), s, r, db, nop); err != nil || db.Info.Rows != 2 || db.Info.Issues != 0 || calls != 7 {
		t.Fatal("expected two disjoint halves", err, db.Info, calls)
	}
	if w := db.Info.Sources; len(w) != 2 || w[0].From != iso(a) || w[0].To != w[1].From || w[1].To != iso(b) {
		t.Fatal(w)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	calls = 0
	interrupt := fakeReader(func(context.Context, string, time.Time, time.Time) ([][]byte, error) {
		calls++
		cancel()
		return [][]byte{[]byte(`{"Expected":0}`)}, nil
	})
	if _, _, err := splitRejectedDates(ctx, interrupt, s.Tables[0], s.predicate(s.Tables[0]), a, b); !errors.Is(err, context.Canceled) || calls != 1 {
		t.Fatal("continued after cancellation", err, calls)
	}
}

func TestStopAtProviderAcrossHistoryPeriods(t *testing.T) {
	session := &reviewSession{}
	c, s := reviewFixture(t, session)
	s.Tables = devices[:2]
	calls := 0
	session.transport = func(req *http.Request) (*http.Response, error) {
		calls++
		return counts(req, http.StatusUnauthorized)
	}
	p, err := c.Preflight(t.Context(), s, nop)
	if err != nil || len(p.Checks) != 6 || calls != 1 {
		t.Fatal("retried unauthorized checks", err, calls, p)
	}
	for _, check := range p.Checks {
		if !strings.Contains(check.Issue, "HTTP 401") {
			t.Fatal("lost access guidance", check)
		}
	}
	calls = 0
	r := fakeReader(func(context.Context, string, time.Time, time.Time) ([][]byte, error) {
		calls++
		return nil, errThrottled
	})
	db := workspace(t)
	if err := Collect(t.Context(), s, r, db, nop); err == nil || calls != 1 || db.Info.Issues != p.Windows {
		t.Fatal("repeated throttled requests or lost gaps", err, calls, db.Info.Issues, p.Windows)
	}
}
