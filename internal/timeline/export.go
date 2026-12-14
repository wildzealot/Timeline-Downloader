package timeline

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"

	"timeline-downloader/internal/output"
)

// CSV is a convenience view for spreadsheets. Keep raw evidence in JSONL.
func safeCell(s string) string {
	if strings.HasPrefix(s, "\t") || strings.HasPrefix(s, "\r") || strings.HasPrefix(s, "\n") {
		return "'" + s
	}
	for _, r := range strings.TrimLeftFunc(s, unicode.IsSpace) {
		if strings.ContainsRune("=+-@＝＋－＠", r) {
			return "'" + s
		}
		break
	}
	return s
}

// Write beside the destination and replace it only after a successful close.
func (s *Store) Export(ctx context.Context, path, format string, f Filter) (int, error) {
	extension := format
	if format == "matches" {
		extension = "csv"
	}
	if !strings.HasSuffix(strings.ToLower(path), "."+extension) {
		return 0, errors.New("choose a filename ending in ." + extension)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".timeline-*.tmp")
	if err != nil {
		return 0, err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if err = tmp.Close(); err != nil {
		return 0, err
	}
	count := 0
	if format == "json" {
		b, err := json.MarshalIndent(s.Info, "", "  ")
		if err != nil {
			return 0, err
		}
		if err = os.WriteFile(name, b, 0600); err != nil {
			return 0, err
		}
	} else if format == "matches" {
		count, err = s.writeMatches(ctx, name)
		if err != nil {
			return 0, err
		}
	} else {
		count, err = s.write(ctx, name, format, f)
		if err != nil {
			return 0, err
		}
	}
	if err = ctx.Err(); err != nil {
		return 0, err
	}
	return count, os.Rename(name, path)
}

func (s *Store) write(ctx context.Context, path, format string, f Filter) (int, error) {
	clause, args := f.clauses()
	rows, err := s.db.QueryContext(ctx, "SELECT time,activity,kind,detail,device,account,source,marked,raw FROM events"+clause+f.order(), args...)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	count := 0
	var writer *output.JSONLWriter
	var csvOut *csv.Writer
	var file *os.File
	switch format {
	case "jsonl", "jsonl.gz":
		writer, err = output.NewJSONLWriter(path, time.Time{}, time.Time{}, false, format == "jsonl.gz")
		if err != nil {
			return 0, err
		}
		defer writer.Close()
	case "csv":
		file, err = os.OpenFile(path, os.O_WRONLY|os.O_TRUNC, 0600)
		if err != nil {
			return 0, err
		}
		defer file.Close()
		csvOut = csv.NewWriter(file)
		csvOut.UseCRLF = true
		if err = csvOut.Write([]string{"Timestamp", "ActionType", "Category", "Details", "DeviceName", "AccountName", "Source", "Bookmarked"}); err != nil {
			return 0, err
		}
	default:
		return 0, errors.New("unknown export format")
	}
	for rows.Next() {
		var e Event
		var raw []byte
		if err = rows.Scan(&e.Time, &e.Activity, &e.Kind, &e.Detail, &e.Device, &e.Account, &e.Source, &e.Bookmarked, &raw); err != nil {
			return count, err
		}
		if csvOut != nil {
			err = csvOut.Write([]string{e.Time, safeCell(e.Activity), e.Kind, safeCell(e.Detail), safeCell(e.Device), safeCell(e.Account), safeCell(e.Source), strconv.FormatBool(e.Bookmarked)})
		} else {
			var buf bytes.Buffer
			if err = json.Compact(&buf, raw); err == nil {
				err = writer.Write(buf.Bytes())
			}
		}
		if err != nil {
			return count, fmt.Errorf("write failed: %w", err)
		}
		count++
	}
	if err = rows.Err(); err != nil {
		return count, err
	}
	if csvOut != nil {
		csvOut.Flush()
		if err = csvOut.Error(); err != nil {
			return count, err
		}
		return count, file.Close()
	}
	return count, writer.Close()
}
