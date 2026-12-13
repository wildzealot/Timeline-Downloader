package output

import (
	"bufio"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"sync"
	"time"

	"timeline-downloader/internal/logging"
)

// EventWriter is the interface for writing timeline events
type EventWriter interface {
	Write(data json.RawMessage) error
	Close() error
}

// TruncatableWriter extends EventWriter with truncation capability.
// Used by identity timeline downloads to handle skip limit restarts.
type TruncatableWriter interface {
	EventWriter
	TruncateLastLines(n int) error
}

// TimestampExtractor extracts a timestamp from an event for filtering.
// Return an error if the timestamp is missing or unparseable.
type TimestampExtractor func(data json.RawMessage) (time.Time, error)

// actionTimeEvent is used to extract ActionTime from raw event JSON
type actionTimeEvent struct {
	ActionTimeIsoString string `json:"ActionTimeIsoString"`
}

// getEventActionTime extracts the ActionTime from a raw timeline event JSON.
func getEventActionTime(data json.RawMessage) (time.Time, error) {
	var event actionTimeEvent
	if err := json.Unmarshal(data, &event); err != nil {
		return time.Time{}, err
	}

	if event.ActionTimeIsoString == "" {
		return time.Time{}, fmt.Errorf("missing ActionTimeIsoString field")
	}

	return time.Parse(time.RFC3339Nano, event.ActionTimeIsoString)
}

// JSONLWriter writes JSON objects as newline-delimited JSON (JSONL).
// If a timestamp extractor is provided, events are filtered by [from, to).
// If no extractor is provided, all events are written without filtering.
type JSONLWriter struct {
	file             *os.File
	gzipWriter       *gzip.Writer  // nil if not compressing
	writer           *bufio.Writer // Buffered writer for better I/O performance
	from             time.Time
	to               time.Time
	timestampExtract TimestampExtractor // nil = no filtering
	mu               sync.Mutex

	writtenCount  int
	filteredCount int
	closed        bool
}

// NewJSONLWriter creates a new JSONL writer at the specified path.
// If filterByActionTime is true, events are filtered by ActionTime in [from, to).
// If filterByActionTime is false, all events are written (from/to ignored).
// If useGzip is true, the output is compressed with gzip.
func NewJSONLWriter(path string, from, to time.Time, filterByActionTime bool, useGzip bool) (*JSONLWriter, error) {
	// Ensure directory exists
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return nil, fmt.Errorf("failed to create output directory: %w", err)
		}
	}

	file, err := os.Create(path)
	if err != nil {
		return nil, fmt.Errorf("failed to create output file: %w", err)
	}

	var extractor TimestampExtractor
	if filterByActionTime {
		extractor = getEventActionTime
	}

	var gzipWriter *gzip.Writer
	var baseWriter io.Writer = file

	if useGzip {
		gzipWriter = gzip.NewWriter(file)
		baseWriter = gzipWriter
	}

	return &JSONLWriter{
		file:             file,
		gzipWriter:       gzipWriter,
		writer:           bufio.NewWriterSize(baseWriter, 64*1024), // 64KB buffer
		from:             from,
		to:               to,
		timestampExtract: extractor,
	}, nil
}

// Write writes a JSON event.
// If a timestamp extractor is configured, events are filtered by [from, to).
// Events with unparseable timestamps are skipped with a warning when filtering is enabled.
func (w *JSONLWriter) Write(data json.RawMessage) error {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.closed {
		return fmt.Errorf("writer is closed")
	}

	// Apply filtering only if extractor is configured
	if w.timestampExtract != nil {
		ts, err := w.timestampExtract(data)
		if err != nil {
			logging.Warn("event skipped",
				"error", err)
			w.filteredCount++
			return nil
		}
		// Filter: include if ts >= from AND ts < to
		if ts.Before(w.from) || !ts.Before(w.to) {
			w.filteredCount++
			return nil
		}
	}

	return w.writeData(data)
}

// writeData writes data to the buffer (must be called with lock held)
func (w *JSONLWriter) writeData(data json.RawMessage) error {
	if _, err := w.writer.Write(data); err != nil {
		return err
	}
	if err := w.writer.WriteByte('\n'); err != nil {
		return err
	}
	w.writtenCount++
	return nil
}

// WriteAny writes any value as JSON
func (w *JSONLWriter) WriteAny(v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("failed to marshal value: %w", err)
	}
	return w.Write(data)
}

// Count returns the number of items written
func (w *JSONLWriter) Count() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.writtenCount
}

// FilteredCount returns the number of events that were filtered out
func (w *JSONLWriter) FilteredCount() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.filteredCount
}

// Close flushes the buffer and closes the writer
func (w *JSONLWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.closed {
		return nil
	}

	w.closed = true

	// Flush buffered data before closing
	if err := w.writer.Flush(); err != nil {
		w.file.Close() // Still try to close file
		return fmt.Errorf("failed to flush buffer: %w", err)
	}

	// Close gzip writer if used (flushes compression buffer)
	if w.gzipWriter != nil {
		if err := w.gzipWriter.Close(); err != nil {
			w.file.Close()
			return fmt.Errorf("failed to close gzip writer: %w", err)
		}
	}

	return w.file.Close()
}

// TruncateLastLines removes the last n lines from the output file.
// Only works for uncompressed files (chunk files).
// Flushes buffer, seeks backwards to find n newlines, truncates file.
func (w *JSONLWriter) TruncateLastLines(n int) error {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.closed {
		return fmt.Errorf("writer is closed")
	}

	if n <= 0 {
		return nil
	}

	if w.gzipWriter != nil {
		return fmt.Errorf("truncation not supported for gzip-compressed files")
	}

	// Flush the buffer to ensure all data is written to file
	if err := w.writer.Flush(); err != nil {
		return fmt.Errorf("failed to flush buffer: %w", err)
	}

	// Get current file size
	fileSize, err := w.file.Seek(0, io.SeekEnd)
	if err != nil {
		return fmt.Errorf("failed to seek to end: %w", err)
	}

	if fileSize == 0 {
		return nil
	}

	// Each line in JSONL format ends with \n, so the file looks like:
	// line1\nline2\nline3\n
	// To remove the last n lines, we need to find n+1 newlines from the end
	// (the extra one accounts for the trailing newline of the last remaining line)
	// and truncate right after that newline.
	//
	// Example: "line1\nline2\nline3\n" (positions 0-17)
	// - newlines at positions: 5, 11, 17
	// - to remove 1 line: find 2nd newline from end (pos 11), truncate at 12 -> "line1\nline2\n"
	// - to remove 2 lines: find 3rd newline from end (pos 5), truncate at 6 -> "line1\n"
	const bufSize = 8192
	buf := make([]byte, bufSize)
	newlinesFound := 0
	truncatePos := int64(0)
	pos := fileSize
	needNewlines := n + 1 // Need n+1 newlines to remove n lines

	for pos > 0 && newlinesFound < needNewlines {
		readSize := min(int64(bufSize), pos)
		pos -= readSize

		if _, err := w.file.Seek(pos, io.SeekStart); err != nil {
			return fmt.Errorf("failed to seek: %w", err)
		}

		bytesRead, err := w.file.Read(buf[:readSize])
		if err != nil {
			return fmt.Errorf("failed to read: %w", err)
		}

		// Scan backwards through this chunk
		for i := bytesRead - 1; i >= 0 && newlinesFound < needNewlines; i-- {
			if buf[i] == '\n' {
				newlinesFound++
				if newlinesFound == needNewlines {
					// Found the (n+1)th newline from end, truncate right after it
					truncatePos = pos + int64(i) + 1
					break
				}
			}
		}
	}

	// If we found fewer newlines than needed, truncate entire file
	if newlinesFound < needNewlines {
		truncatePos = 0
	}

	// Truncate the file
	if err := w.file.Truncate(truncatePos); err != nil {
		return fmt.Errorf("failed to truncate file: %w", err)
	}

	// Seek to new end position
	if _, err := w.file.Seek(truncatePos, io.SeekStart); err != nil {
		return fmt.Errorf("failed to seek to truncate position: %w", err)
	}

	// Reset the bufio.Writer to the new position
	w.writer.Reset(w.file)

	// Update written count
	w.writtenCount -= n
	if w.writtenCount < 0 {
		w.writtenCount = 0
	}

	return nil
}
