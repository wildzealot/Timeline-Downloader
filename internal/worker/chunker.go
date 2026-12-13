package worker

import "time"

// TimeChunk represents a single time range chunk
type TimeChunk struct {
	Index int
	Total int
	From  time.Time
	To    time.Time
}

// SplitTimeRange splits a time range into chunks of the specified duration.
// If chunkDuration <= 0, returns a single chunk covering the entire range.
func SplitTimeRange(from, to time.Time, chunkDuration time.Duration) []TimeChunk {
	if chunkDuration <= 0 {
		return []TimeChunk{{Index: 0, Total: 1, From: from, To: to}}
	}

	totalDuration := to.Sub(from)
	totalChunks := int(totalDuration / chunkDuration)
	if totalDuration%chunkDuration > 0 {
		totalChunks++
	}
	if totalChunks == 0 {
		totalChunks = 1
	}

	chunks := make([]TimeChunk, 0, totalChunks)
	for i := range totalChunks {
		chunkFrom := from.Add(time.Duration(i) * chunkDuration)
		chunkTo := from.Add(time.Duration(i+1) * chunkDuration)
		if chunkTo.After(to) {
			chunkTo = to
		}
		if !chunkFrom.Before(chunkTo) {
			continue
		}
		chunks = append(chunks, TimeChunk{
			Index: i,
			Total: totalChunks,
			From:  chunkFrom,
			To:    chunkTo,
		})
	}
	return chunks
}
