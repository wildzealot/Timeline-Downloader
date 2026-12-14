package timeline

import (
	"context"
	"errors"
	"time"
)

// GraphWindow remains in the case when successful source intervals replace
// transient gaps. Retries count passes that actually revisited this range.
type GraphWindow struct {
	Table, Phase, From, To, State     string
	Limited, Deferred, Retries, Saved int
	First, Last, RetryAfter           string
}

type ComparisonDay struct {
	AwaitingRows                     bool `json:",omitempty"`
	Table, Provider, From, To, Issue string
	Saved, Service                   int
	Attempts, Recovered              int
	Checked                          string
}
type Reconciliation struct {
	Automatic                              bool
	State, Reason, From, To                string
	Passes, Recovered                      int
	Checked                                string
	Matched, Empty, Different, Unavailable int
	Intervals                              []ComparisonDay
}

const (
	Complete   = "Complete"
	Recovering = "Recovering"
	Incomplete = "Incomplete — Attention Required"
)

// A count exception is independent of a failed download. An older case
// without any comparison must never be labelled as having passed this check.
func (r Report) CountIssue() bool {
	for _, c := range []*Reconciliation{r.Comparison, r.Recheck} {
		if c != nil && (c.Different != 0 || c.Unavailable != 0 || c.State != "" && c.State != Complete || c.Automatic && len(c.Intervals) == 0) {
			return true
		}
	}
	return false
}

func (r *Reconciliation) Summarize(waiting bool, reason string) {
	r.Matched, r.Empty, r.Different, r.Unavailable, r.Recovered = 0, 0, 0, 0, 0
	for _, d := range r.Intervals {
		r.Recovered += d.Recovered
		switch {
		case d.Issue != "":
			r.Unavailable++
		case d.Saved != d.Service:
			r.Different++
		case d.Saved == 0:
			r.Empty++
		default:
			r.Matched++
		}
	}
	r.Reason = reason
	switch {
	case waiting:
		r.State = Recovering
	case reason != "" || len(r.Intervals) == 0 || r.Different+r.Unavailable > 0:
		r.State = Incomplete
	default:
		r.State = Complete
	}
}

var ErrSourceChanged = errors.New("the new response does not contain every saved record. Original evidence kept")

// AppendMissing accepts only an exact multiset superset. Count identical
// records separately and keep the original IDs, annotations and raw bytes.
// The candidate was validated by the ordinary split-window collector.
func (s *Store) AppendMissing(ctx context.Context, candidate *Store, table, provider string, a, b time.Time, expected int) (int, error) {
	if candidate == nil || candidate == s || candidate.Info.Issues != 0 || candidate.Info.Rows != expected {
		return 0, ErrSourceChanged
	}
	rows, err := s.db.QueryContext(ctx, "SELECT hash,count(*) FROM events WHERE source=? AND stamp>=? AND stamp<? GROUP BY hash", table, a.UnixNano(), b.UnixNano())
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	need := make(map[string]int)
	total := 0
	for rows.Next() {
		var digest string
		var n int
		if err = rows.Scan(&digest, &n); err != nil {
			return 0, err
		}
		need[digest] = n
		total += n
	}
	if err = rows.Err(); err != nil {
		return 0, err
	}
	if err = rows.Close(); err != nil {
		return 0, err
	}
	if expected <= total {
		return 0, ErrSourceChanged
	}
	fresh, err := candidate.db.QueryContext(ctx, "SELECT hash,raw FROM events WHERE source=? AND stamp>=? AND stamp<? ORDER BY id", table, a.UnixNano(), b.UnixNano())
	if err != nil {
		return 0, err
	}
	defer fresh.Close()
	var extra [][]byte
	for fresh.Next() {
		var digest string
		var raw []byte
		if err = fresh.Scan(&digest, &raw); err != nil {
			return 0, err
		}
		if need[digest] > 0 {
			need[digest]--
			total--
		} else {
			extra = append(extra, raw)
		}
	}
	if err = fresh.Err(); err != nil {
		return 0, err
	}
	if total != 0 || len(extra) == 0 {
		return 0, ErrSourceChanged
	}
	if err = s.AddWindow(ctx, a, b, table, extra); err != nil {
		return 0, err
	}
	src := &s.Info.Sources[len(s.Info.Sources)-1]
	src.Provider, src.Supplement = provider, true
	return len(extra), nil
}

// Count the records actually in SQLite. Do not reuse the original service
// summary or the count recorded in the collection manifest.
func (s *Store) DailyCounts(ctx context.Context, table string, a, b time.Time) (map[int64]int, error) {
	const day = int64(24 * time.Hour)
	rows, err := s.db.QueryContext(ctx, "SELECT stamp/?,count(*) FROM events WHERE source=? AND stamp>=? AND stamp<? GROUP BY 1", day, table, a.UnixNano(), b.UnixNano())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]int{}
	for rows.Next() {
		var bucket int64
		var n int
		if err := rows.Scan(&bucket, &n); err != nil {
			return nil, err
		}
		out[bucket] = n
	}
	return out, rows.Err()
}
