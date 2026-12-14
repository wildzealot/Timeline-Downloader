package timeline

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"timeline-downloader/internal/vault"
)

// Each committed leaf gets a separate authenticated file. A full atomic save
// rotates the generation before deleting obsolete leaves. A crash on either
// side of the rename can therefore never append an interval twice.
type leaf struct {
	Generation       string
	Sequence, Before int
	Source           Source
	Recovery         Recovery
}

func leafPath(path string, generation string, index int) string {
	return fmt.Sprintf("%s.%s.%08d.interval", path, generation, index)
}

func ClearIntervals(path string) {
	dir, name := filepath.Split(path)
	list, _ := os.ReadDir(dir)
	for _, item := range list {
		tail, ok := strings.CutPrefix(item.Name(), name+".")
		if ok && len(tail) == 32+1+8+len(".interval") && strings.HasSuffix(tail, ".interval") && item.Type().IsRegular() {
			_ = os.Remove(filepath.Join(dir, item.Name()))
		}
	}
}

func (s *Store) Checkpointer(ctx context.Context, path string) func(bool) error {
	index, offset, before := 0, 0, 0
	return func(full bool) error {
		if full || s.Work.Generation == "" {
			var nonce [16]byte
			rand.Read(nonce[:])
			old := s.Work.Generation
			s.Work.Generation = hex.EncodeToString(nonce[:])
			if err := s.Save(ctx, path); err != nil {
				s.Work.Generation = old
				return err
			}
			ClearIntervals(path)
			index, offset, before = 0, len(s.Info.Sources), s.Info.Rows
			return nil
		}
		for _, v := range s.Info.Sources[offset:] {
			index++
			h := leaf{s.Work.Generation, index, before, v, s.Work.Recovery}
			err := vault.Save(ctx, leafPath(path, h.Generation, index), func(w io.Writer) error {
				enc := json.NewEncoder(w)
				if err := enc.Encode(h); err != nil {
					return err
				}
				if v.Rows == 0 {
					return nil
				}
				if v.FirstID != before+1 || v.LastID != before+v.Rows {
					return errors.New("non-contiguous recovery interval")
				}
				rows, err := s.db.QueryContext(ctx, "SELECT raw FROM events WHERE id BETWEEN ? AND ? ORDER BY id", v.FirstID, v.LastID)
				if err != nil {
					return err
				}
				defer rows.Close()
				n := 0
				for rows.Next() {
					var raw string
					if err = rows.Scan(&raw); err != nil {
						return err
					}
					if err = enc.Encode(raw); err != nil {
						return err
					}
					n++
				}
				if err = rows.Err(); err != nil {
					return err
				}
				if n != v.Rows {
					return errors.New("missing rows in recovery interval")
				}
				return nil
			})
			if err != nil {
				return err
			}
			before += v.Rows
			offset++
		}
		return nil
	}
}

var badInterval = errors.New("encrypted checkpoint is incomplete or does not belong to this case")

// LoadCheckpoint is only used with a validated, local library path. Files
// from a user-selected location are always opened as standalone snapshots.
func (s *Store) LoadCheckpoint(ctx context.Context, path string) error {
	if err := s.Load(ctx, path); err != nil {
		return err
	}
	gen := s.Work.Generation
	if gen == "" {
		return nil
	}
	if b, err := hex.DecodeString(gen); err != nil || len(b) != 16 {
		return badInterval
	}
	dir, name := filepath.Split(path)
	list, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	index := 0
	for _, entry := range list {
		if !strings.HasPrefix(entry.Name(), name+"."+gen+".") || !strings.HasSuffix(entry.Name(), ".interval") {
			continue
		}
		index++
		next := leafPath(path, gen, index)
		if !entry.Type().IsRegular() || entry.Name() != filepath.Base(next) {
			return badInterval
		}
		var h leaf
		var data [][]byte
		err = vault.Load(next, func(r io.Reader) error {
			dec := json.NewDecoder(r)
			if dec.Decode(&h) != nil || h.Generation != gen || h.Sequence != index || h.Before != s.Info.Rows || h.Source.Rows < 0 || h.Source.Rows > 5000 {
				return badInterval
			}
			for i := 0; i < h.Source.Rows; i++ {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				var raw string
				if dec.Decode(&raw) != nil {
					return badInterval
				}
				data = append(data, []byte(raw))
			}
			if dec.Decode(new(any)) != io.EOF {
				return badInterval
			}
			return nil
		})
		if err != nil {
			return err
		}
		v := h.Source
		if v.Issue != "" {
			if v.Rows != 0 {
				return badInterval
			}
			s.AddSource(v)
		} else {
			from, e1 := time.Parse(time.RFC3339Nano, v.From)
			to, e2 := time.Parse(time.RFC3339Nano, v.To)
			if e1 != nil || e2 != nil || !from.Before(to) {
				return badInterval
			}
			if err = s.AddWindow(ctx, from, to, v.Name, data); err != nil {
				return err
			}
			s.Info.Sources[len(s.Info.Sources)-1].Provider = v.Provider
		}
		s.Work.Recovery = h.Recovery
	}
	return nil
}
