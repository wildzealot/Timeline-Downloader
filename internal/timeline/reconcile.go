package timeline

import (
	"context"
	"time"
)

type ComparisonDay struct {
	Table, Provider, From, To, Issue string
	Saved, Service                   int
}
type Reconciliation struct {
	Checked                                string
	Matched, Empty, Different, Unavailable int
	Intervals                              []ComparisonDay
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
