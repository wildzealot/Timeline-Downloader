package defender

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

// Limit the number of subdivisions when a source rejects the duration
// even though the beginning and end can both be read.
const maxProbeSplits = 8

func expectedRows(rows [][]byte) (int64, error) {
	var count struct{ Expected json.Number }
	if len(rows) != 1 || json.Unmarshal(rows[0], &count) != nil {
		return 0, errors.New("missing service count")
	}
	n, err := count.Expected.Int64()
	if err != nil || n < 0 {
		return 0, errors.New("invalid service count")
	}
	return n, nil
}

// A rejected Graph interval may straddle a rolling cutoff or be too wide.
// Test only one-minute counts inside the rejected interval. A zero count is
// a successful request, not evidence that any history was retained.
//
// If both ends are readable, split by duration and retry both halves.
// Otherwise keep the older prefix as a gap and retry the readable suffix.
// A non-date error stops the search immediately.
func splitRejectedDates(ctx context.Context, reader Reader, table, predicate string, from, to time.Time) (edge time.Time, gap bool, err error) {
	if to.Sub(from) <= time.Minute {
		return time.Time{}, false, errDateRange
	}
	test := func(a time.Time) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		b := a.Add(time.Minute)
		q := query(table, predicate, hunting, a, b) + " | summarize Expected=count()"
		rows, err := reader.Query(ctx, q, a, b)
		if err != nil {
			return err
		}
		_, err = expectedRows(rows)
		return err
	}
	lo, hi := from, to.Add(-time.Minute)
	if err := test(hi); err != nil {
		return time.Time{}, false, err
	}
	if err := test(lo); err == nil {
		return from.Add(to.Sub(from) / 2).Truncate(time.Millisecond), false, nil
	} else if !errors.Is(err, errDateRange) {
		return time.Time{}, false, err
	}
	// Try whole retention days first, allowing for the clock to advance
	// during the check. These guesses never establish availability on
	// their own. For other cutoffs, bisect the remaining part of a day.
	const day = 24 * time.Hour
	anchor := time.Now().UTC().Add(45 * time.Second).Truncate(time.Millisecond)
	triedEdge := false
	for hi.Sub(lo) > time.Minute {
		mid := lo.Add(hi.Sub(lo) / 2).Truncate(time.Millisecond)
		guess := anchor.Add(-((anchor.Sub(mid) + day/2) / day) * day)
		if guess.After(lo) && guess.Before(hi) {
			mid = guess
		} else if !triedEdge {
			mid = hi.Add(-time.Minute)
			triedEdge = true
		}
		err := test(mid)
		switch {
		case err == nil:
			hi = mid
		case errors.Is(err, errDateRange):
			lo = mid
		default:
			return time.Time{}, false, err
		}
	}
	return hi, true, nil
}

func stopReading(err error) bool {
	return errors.Is(err, errAccess) || errors.Is(err, errThrottled) || errors.Is(err, errTableAccess)
}

type summaryRange[T any] struct {
	span
	value T
	issue error
}

// Keep review and comparison on the same interval rules. The one-minute
// search queries never contribute to the result. Only the final, disjoint
// summaries count. A denial or throttling also stops the sibling request.
func readSummaries[T any](ctx context.Context, r Reader, s Scope, table string, part span, budget *int, stop *error, read func(span) (T, error)) []summaryRange[T] {
	v := summaryRange[T]{span: part, issue: *stop}
	if v.issue == nil {
		v.issue = ctx.Err()
	}
	if v.issue == nil {
		v.value, v.issue = read(part)
	}
	if part.provider == hunting && errors.Is(v.issue, errDateRange) && *budget > 0 {
		*budget--
		edge, expired, err := splitRejectedDates(ctx, r, table, s.predicate(table), part.from, part.to)
		if err == nil {
			left, right := part, part
			left.to, right.from = edge, edge
			var older []summaryRange[T]
			if expired {
				older = []summaryRange[T]{{span: left, issue: errDateRange}}
			} else {
				older = readSummaries(ctx, r, s, table, left, budget, stop, read)
			}
			return append(older, readSummaries(ctx, r, s, table, right, budget, stop, read)...)
		}
		v.issue = err
	}
	if stopReading(v.issue) {
		*stop = v.issue
	}
	return []summaryRange[T]{v}
}
