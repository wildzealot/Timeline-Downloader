package worker

import (
	"testing"
	"time"
)

// Verify that daily boundaries, weekly boundaries and partial windows are
// covered exactly once across the entire range accepted by the desktop app.
func TestCollectionWindows(t *testing.T) {
	from := time.Date(2024, time.February, 28, 19, 31, 12, 1000000, time.UTC)
	for days := 1; days <= 180; days++ {
		for _, offset := range []time.Duration{-time.Millisecond, 0, time.Millisecond} {
			end := from.Add(time.Duration(days)*24*time.Hour + offset)
			for _, width := range []time.Duration{0, 24 * time.Hour, 7 * 24 * time.Hour} {
				windows := SplitTimeRange(from, end, width)
				cursor := from
				for i, item := range windows {
					if item.Index != i || item.Total != len(windows) || !item.From.Equal(cursor) || !item.To.After(item.From) || item.To.After(end) || (width > 0 && item.To.Sub(item.From) > width) {
						t.Fatalf("invalid window for %v to %v at %v: %+v", from, end, width, item)
					}
					cursor = item.To
				}
				if !cursor.Equal(end) || (width <= 0 && len(windows) != 1) {
					t.Fatalf("interval ends at %v, expected %v", cursor, end)
				}
			}
		}
	}
}
