package defender

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
)

// The review lists the newest interval first. Table-specific errors stop
// only this table, while access loss and throttling apply to the provider.
func probe(ctx context.Context, r Reader, s Scope, table string, part span, stop *error, budget *int) []Check {
	field := "Timestamp"
	if part.provider != hunting {
		field = "TimeGenerated"
	}
	local := *stop
	predicate := s.predicate(table)
	results := readSummaries(ctx, r, s, table, part, budget, &local, func(p span) (Check, error) {
		q := query(table, predicate, p.provider, p.from, p.to) + " | summarize Expected=count(), First=min(" + field + "), Last=max(" + field + ")"
		rows, err := r.Query(ctx, q, p.from, p.to)
		if err != nil {
			return Check{}, err
		}
		var v struct {
			Expected    json.Number
			First, Last string
		}
		if len(rows) != 1 || json.Unmarshal(rows[0], &v) != nil {
			return Check{}, errors.New("missing count")
		}
		n, err := v.Expected.Int64()
		if err != nil || n < 0 {
			return Check{}, errors.New("invalid count")
		}
		return Check{Rows: int(n), First: v.First, Last: v.Last}, nil
	})
	if errors.Is(local, errAccess) || transient(local) {
		*stop = local
	}
	checks := make([]Check, 0, len(results))
	for _, v := range slices.Backward(results) {
		check := v.value
		check.Table, check.Provider = table, part.provider
		check.From, check.To = iso(v.from), iso(v.to)
		if v.issue != nil {
			check.Issue = v.issue.Error()
			check.retryable = part.provider == hunting && transient(v.issue)
		}
		checks = append(checks, check)
	}
	return checks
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
