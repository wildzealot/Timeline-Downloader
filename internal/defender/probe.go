package defender

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

// Seven halvings cover a 90-day period. Reserve one more split for
// the edge day when the service cutoff moved after the dates were chosen.
const maxProbeSplits = 8

func probe(ctx context.Context, r Reader, s Scope, table string, part span, stop *error, budget *int) []Check {
	a, b := part.from, part.to
	check := Check{Table: table, Provider: part.provider, From: iso(a), To: iso(b)}
	field := "Timestamp"
	if part.provider != hunting {
		field = "TimeGenerated"
	}
	q := query(table, s.predicate(table), part.provider, a, b) + " | summarize Expected=count(), First=min(" + field + "), Last=max(" + field + ")"
	var rows [][]byte
	err := *stop
	if err == nil {
		err = ctx.Err()
	}
	if err == nil {
		rows, err = r.Query(ctx, q, a, b)
	}
	if errors.Is(err, errDateRange) && part.provider == hunting && *budget > 0 && b.Sub(a) > time.Minute {
		// Test the newest minute before splitting a long rejected period.
		// If even that check fails, keep the original gap. A fully expired
		// period should not cost a series of increasingly small queries.
		if *budget == maxProbeSplits && b.Sub(a) > 24*time.Hour {
			var single int
			latest := probe(ctx, r, s, table, span{part.provider, b.Add(-time.Minute), b}, stop, &single)
			if latest[0].Issue != "" {
				check.Issue = latest[0].Issue
				return []Check{check}
			}
		}
		*budget--
		// Bisect on whole days relative to the newer edge. The branches
		// tile the original half-open range without widening the request.
		// Count a partial day as a full slot. Otherwise a 90-day period
		// plus a few seconds can cost an extra split at the oldest edge.
		days := 1 + (b.Sub(a)-time.Nanosecond)/(24*time.Hour)
		mid := b.Add(-(days / 2) * 24 * time.Hour)
		if b.Sub(a) <= 24*time.Hour {
			// A rolling cutoff may have moved since the analyst picked
			// the dates. Try just inside the nearest whole-day cutoff and
			// check both sides so neither portion silently disappears.
			mid = a.Add(time.Minute)
			offset := time.Since(a) % (24 * time.Hour)
			if offset > 0 && offset+time.Minute < b.Sub(a) {
				mid = mid.Add(offset.Truncate(time.Millisecond))
			}
			// Avoid walking a fully unavailable day minute by minute.
			var last int
			budget = &last
		}
		newer := probe(ctx, r, s, table, span{part.provider, mid, b}, stop, budget)
		if allFailed(newer) {
			single := 0
			return append(newer, probe(ctx, r, s, table, span{part.provider, a, mid}, stop, &single)...)
		}
		return append(newer, probe(ctx, r, s, table, span{part.provider, a, mid}, stop, budget)...)
	}
	if err == nil {
		var v struct {
			Expected    json.Number
			First, Last string
		}
		if len(rows) != 1 || json.Unmarshal(rows[0], &v) != nil {
			err = errors.New("missing count")
		} else {
			var n int64
			n, err = v.Expected.Int64()
			if err != nil || n < 0 {
				err = errors.New("invalid count")
			} else {
				check.Rows, check.First, check.Last = int(n), v.First, v.Last
			}
		}
	}
	if err != nil {
		if errors.Is(err, errAccess) || errors.Is(err, errThrottled) {
			*stop = err
		}
		check.Issue = err.Error()
	}
	return []Check{check}
}

// Adjacent failures from the same date check are one gap in the review.
// Download and retry still split each source into bounded request windows.
func groupDateGaps(checks []Check) []Check {
	out := checks[:0]
	for _, v := range checks {
		n := len(out)
		if n > 0 && v.Issue == errDateRange.Error() && out[n-1].Issue == v.Issue &&
			v.Table == out[n-1].Table && v.Provider == out[n-1].Provider && v.To == out[n-1].From {
			out[n-1].From = v.From
			continue
		}
		out = append(out, v)
	}
	return out
}

func allFailed(checks []Check) bool {
	for _, c := range checks {
		if c.Issue == "" {
			return false
		}
	}
	return true
}
