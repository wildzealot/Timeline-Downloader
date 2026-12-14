package timeline

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"timeline-downloader/internal/vault"
)

// The collection request contains identifiers and scope only. Authentication
// state is owned by the desktop session and cannot be serialized here.
type Work struct {
	SourceMatches  int    `json:",omitempty"`
	Generation     string `json:",omitempty"`
	Recovery       Recovery
	OwnerBinding   string `json:",omitempty"`
	Name, Findings string
	Searches       map[string]Filter
	Request        json.RawMessage
	Enrichment     map[string]Detail
	Indicators     []Indicator       `json:",omitempty"`
	Dispositions   map[string]string `json:",omitempty"`
	Expert         *ExpertRun        `json:",omitempty"`
	HuntSelection  []string          `json:",omitempty"`
	LastHuntCount  int               `json:",omitempty"`
}

// Recovery contains only the retry policy and service deadlines. Successful
// intervals and any outstanding gaps live in the authenticated case report.
type Recovery struct {
	HuntingAt, ArchiveAt, DetailsAt                int64
	Slowdown, Failures, Mismatches, DetailFailures int
	ArchiveFailures                                int
	// A local transfer or count mismatch applies only to this case.
	// Older cases without this flag retain their original service hold.
	LocalRetry bool `json:",omitempty"`
	Reconnect  bool
}

func (r Recovery) Due() int64 {
	var first int64
	for _, at := range []int64{r.HuntingAt, r.ArchiveAt, r.DetailsAt} {
		if at > 0 && (first == 0 || at < first) {
			first = at
		}
	}
	return first
}

type Detail struct {
	Alert, Incident json.RawMessage
	Issue           string
}
type header struct {
	Info Report
	Work Work
}
type savedRow struct {
	Raw, Source, SHA256, Note string
	Marked                    bool
}

func (s *Store) Summarize() error {
	return s.db.QueryRow("SELECT count(*) FROM events WHERE dupe=1").Scan(&s.Info.Duplicates)
}
func (s *Store) Note(id int64, note string) error {
	if len(note) > 16000 {
		return errors.New("note is too long")
	}
	r, err := s.db.Exec("UPDATE events SET note=? WHERE id=?", strings.TrimSpace(note), id)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n != 1 {
		return errors.New("event no longer available")
	}
	s.last = nil
	return nil
}

func (s *Store) Save(ctx context.Context, path string) error {
	if err := s.Summarize(); err != nil {
		return err
	}
	return vault.Save(ctx, path, func(w io.Writer) error {
		enc := json.NewEncoder(w)
		if err := enc.Encode(header{s.Info, s.Work}); err != nil {
			return err
		}
		rows, err := s.db.QueryContext(ctx, "SELECT raw,source,hash,note,marked FROM events ORDER BY id")
		if err != nil {
			return err
		}
		defer rows.Close()
		n := 0
		for rows.Next() {
			var r savedRow
			if err = rows.Scan(&r.Raw, &r.Source, &r.SHA256, &r.Note, &r.Marked); err != nil {
				return err
			}
			if err = enc.Encode(r); err != nil {
				return err
			}
			n++
		}
		if err = rows.Err(); err != nil {
			return err
		}
		if n != s.Info.Rows {
			return errors.New("investigation row count mismatch")
		}
		return nil
	})
}

// Load is used only with a fresh store. Reject truncated files, trailing
// records, mismatched hashes and invalid counts before activating the store.
func (s *Store) Load(ctx context.Context, path string) error {
	if s.Info.Rows != 0 {
		return errors.New("open a fresh case first")
	}
	var h header
	err := s.Batch(ctx, func(add Insert) error {
		return vault.Load(path, func(r io.Reader) error {
			dec := json.NewDecoder(r)
			if err := dec.Decode(&h); err != nil || h.Info.Rows < 0 || h.Info.Mode == "" {
				return errors.New("invalid investigation header")
			}
			for i := 0; i < h.Info.Rows; i++ {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				var row savedRow
				if err := dec.Decode(&row); err != nil || len(row.SHA256) != 64 {
					return errors.New("incomplete investigation")
				}
				rec, err := Parse([]byte(row.Raw), row.Source)
				if err != nil {
					return err
				}
				rec.Bookmarked, rec.Note, rec.SHA256 = row.Marked, row.Note, row.SHA256
				if err = add(rec); err != nil {
					return err
				}
			}
			if dec.Decode(new(any)) != io.EOF {
				return errors.New("investigation integrity check failed")
			}
			return nil
		})
	})
	if err == nil {
		// Rebuild counts from the verified records even for older cases
		// with missing or outdated classifications in their headers.
		h.Info.CategoryCounts = s.Info.CategoryCounts
		s.Info, s.Work = h.Info, h.Work
		if s.Work.Searches == nil {
			s.Work.Searches = map[string]Filter{}
		}
		if s.Work.Enrichment == nil {
			s.Work.Enrichment = map[string]Detail{}
		}
	}
	return err
}
