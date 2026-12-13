package defender

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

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
	if errors.Is(err, errDateRange) && part.provider == hunting && *budget > 0 && b.Sub(a) > 24*time.Hour {
		*budget--
		// Bisect on whole days relative to the newer edge. The branches
		// tile the original half-open range without widening the request.
		mid := b.Add(-max(1, b.Sub(a)/(48*time.Hour)) * 24 * time.Hour)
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
func allFailed(checks []Check) bool {
	for _, c := range checks {
		if c.Issue == "" {
			return false
		}
	}
	return true
}
