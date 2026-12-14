package timeline

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"timeline-downloader/internal/access"
	"unicode/utf8"

	"golang.org/x/text/encoding/unicode"
	"golang.org/x/text/transform"
)

type Progress func(string, int, int, int)

func (s *Store) Import(ctx context.Context, files []string, progress Progress) error {
	for i, path := range files {
		if err := ctx.Err(); err != nil {
			return err
		}
		src := Source{Name: filepath.Base(path)}
		progress(src.Name, i, len(files), s.Info.Rows)
		f, err := os.Open(path)
		if err == nil {
			hash := sha256.New()
			err = s.read(ctx, io.TeeReader(f, hash), &src, func() { progress(src.Name, i, len(files), s.Info.Rows+src.Rows) })
			f.Close()
			if err == nil {
				src.SHA256 = hex.EncodeToString(hash.Sum(nil))
				src.Provider = "File"
			}
		}
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			src.Rows = 0
			src.Undated = 0
			src.Issue = access.Local(err).Error() + " · File excluded"
		}
		s.AddSource(src)
	}
	if s.Info.Rows == 0 {
		msg := "No readable events. Select a Defender CSV or one JSON object per line."
		if len(s.Info.Sources) > 0 {
			v := s.Info.Sources[0]
			msg += fmt.Sprintf(" %s · %d skipped. %s", v.Name, v.Skipped, v.Issue)
		}
		return errors.New(msg)
	}
	return s.SetBounds()
}

func (s *Store) read(ctx context.Context, reader io.Reader, src *Source, notify func()) error {
	return s.readInput(ctx, reader, src, notify, nil)
}

func (s *Store) readInput(ctx context.Context, reader io.Reader, src *Source, notify func(), streamTenant *string) error {
	name := strings.ToLower(src.Name)
	if strings.HasSuffix(name, ".gz") {
		z, err := gzip.NewReader(reader)
		if err != nil {
			return err
		}
		defer z.Close()
		reader = z
		name = strings.TrimSuffix(name, ".gz")
	}
	in := bufio.NewReader(transform.NewReader(reader, unicode.BOMOverride(transform.Nop)))
	return s.Batch(ctx, func(add Insert) error {
		ingest := func(raw []byte) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			if (src.Rows+src.Skipped)%1000 == 999 {
				notify()
			}
			r, err := Parse(raw, src.Name)
			if err != nil {
				src.Skipped++
				return nil
			}
			if err = add(r); err != nil {
				return err
			}
			src.Rows++
			if r.Time == "" {
				src.Undated++
			}
			return nil
		}
		consume := func(raw []byte) error {
			if streamTenant != nil || (bytes.Contains(raw, []byte(`"records"`)) && bytes.Contains(raw, []byte("AdvancedHunting-"))) {
				var message struct{ Records []json.RawMessage }
				if json.Unmarshal(raw, &message) == nil && message.Records != nil {
					for _, record := range message.Records {
						if err := validateStream(record, streamTenant); err != nil {
							if streamTenant != nil {
								return err
							}
							src.Skipped++
							continue
						}
						if err := ingest(record); err != nil {
							return err
						}
					}
					return nil
				}
				if streamTenant != nil {
					if err := validateStream(raw, streamTenant); err != nil {
						return err
					}
				}
			}
			return ingest(raw)
		}
		switch filepath.Ext(name) {
		case ".csv", ".tsv":
			first, _ := in.Peek(4096)
			line, _, _ := bytes.Cut(first, []byte("\n"))
			rd := csv.NewReader(in)
			if bytes.Count(line, []byte("\t")) > bytes.Count(line, []byte(",")) {
				rd.Comma = '\t'
			} else if bytes.Count(line, []byte(";")) > bytes.Count(line, []byte(",")) {
				rd.Comma = ';'
			}
			header, err := rd.Read()
			if err != nil {
				return fmt.Errorf("invalid CSV header: %w", err)
			}
			seen := map[string]bool{}
			for _, h := range header {
				if !utf8.ValidString(h) || strings.TrimSpace(h) == "" || seen[key(h)] {
					return errors.New("duplicate, empty or unreadable CSV heading")
				}
				seen[key(h)] = true
			}
			for {
				fields, err := rd.Read()
				if err == io.EOF {
					return nil
				}
				if errors.Is(err, csv.ErrFieldCount) {
					src.Skipped++
					continue
				}
				if err != nil {
					return err
				}
				obj := make(map[string]string, len(fields))
				for j, v := range fields {
					if !utf8.ValidString(v) {
						return errors.New("save CSV as UTF-8 or UTF-16 with BOM")
					}
					obj[header[j]] = v
				}
				raw, err := json.Marshal(obj)
				if err != nil {
					return err
				}
				if err = ingest(raw); err != nil {
					return err
				}
			}
		case ".json":
			limited := &io.LimitedReader{R: in, N: 32 << 20}
			decoder := json.NewDecoder(limited)
			for {
				var raw json.RawMessage
				if err := decoder.Decode(&raw); err != nil {
					if err == io.EOF && limited.N > 0 {
						return nil
					}
					return errors.New("incomplete or oversized JSON message")
				}
				if len(raw) > 32<<20 {
					return errors.New("oversized JSON message")
				}
				if err := consume(raw); err != nil {
					return err
				}
				limited.N = 32 << 20
			}
		case ".jsonl", ".ndjson":
			scan := bufio.NewScanner(in)
			scan.Buffer(make([]byte, 64*1024), 32<<20)
			for scan.Scan() {
				line := bytes.TrimSpace(scan.Bytes())
				if len(line) > 0 {
					if err := consume(line); err != nil {
						return err
					}
				}
			}
			return scan.Err()
		default:
			return errors.New("unsupported file type")
		}
	})
}
