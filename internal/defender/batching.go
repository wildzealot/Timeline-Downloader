package defender

import (
	"slices"
	"time"

	"timeline-downloader/internal/worker"
)

// Leave headroom for uneven activity. A count is a hint, never an upper bound.
// Split on millisecond boundaries and preserve the exact half-open range.
func sizedWindows(w worker.TimeChunk, rows int) []worker.TimeChunk {
	duration := w.To.Sub(w.From).Milliseconds()
	if rows <= maxBatch || duration < 2 {
		return []worker.TimeChunk{w}
	}
	n := min(32, 1+(rows-1)/(maxBatch*4/5), int(duration))
	cuts := make([]int64, 0, n-1)
	for i := 1; i < n; i++ {
		cuts = append(cuts, w.From.UnixMilli()+duration*int64(i)/int64(n))
	}
	return splitAtCuts(w, cuts)
}

func splitAtCuts(w worker.TimeChunk, cuts []int64) []worker.TimeChunk {
	var out []worker.TimeChunk
	start, _ := slices.BinarySearch(cuts, w.From.UnixMilli())
	for _, ms := range cuts[start:] {
		if ms >= w.To.UnixMilli() {
			break
		}
		if ms <= w.From.UnixMilli() {
			continue
		}
		boundary := time.UnixMilli(ms).UTC()
		out = append(out, worker.TimeChunk{From: w.From, To: boundary})
		w.From = boundary
	}
	return append(out, w)
}
