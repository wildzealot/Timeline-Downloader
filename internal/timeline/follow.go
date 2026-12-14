package timeline

import (
	"bytes"
	"context"
	"errors"
)

var errChangedCase = errors.New("the updated snapshot does not match the open evidence")

// CarryForward is called on an unopened, authenticated snapshot. Confirm that
// every existing ID still refers to the same source and original record before
// moving analyst work, including removals, to the new view. Nothing is written
// to the original case or to the collector's checkpoint.
func (s *Store) CarryForward(ctx context.Context, current *Store) error {
	if current == nil || current.Work.OwnerBinding == "" ||
		s.Work.OwnerBinding != current.Work.OwnerBinding || s.Info.Tenant != current.Info.Tenant ||
		len(current.Work.Request) == 0 || !bytes.Equal(current.Work.Request, s.Work.Request) ||
		s.Info.Rows < current.Info.Rows || s.Info.Start != current.Info.Start || s.Info.End != current.Info.End {
		return errChangedCase
	}
	// Both databases have one connection. Read both prefixes first,
	// then apply only changed annotations after the read cursor closes.
	const query = "SELECT id,hash,source,note,marked FROM events ORDER BY id LIMIT ?"
	old, err := current.db.QueryContext(ctx, query, current.Info.Rows)
	if err != nil {
		return err
	}
	defer old.Close()
	fresh, err := s.db.QueryContext(ctx, query, current.Info.Rows)
	if err != nil {
		return err
	}
	defer fresh.Close()
	type row struct {
		id                 int64
		hash, source, note string
		marked             int
	}
	var changed []row
	for i := 0; i < current.Info.Rows; i++ {
		var a, b row
		if !old.Next() || !fresh.Next() ||
			old.Scan(&a.id, &a.hash, &a.source, &a.note, &a.marked) != nil ||
			fresh.Scan(&b.id, &b.hash, &b.source, &b.note, &b.marked) != nil ||
			a.id != b.id || a.hash != b.hash || a.source != b.source {
			return errChangedCase
		}
		if a.note != b.note || a.marked != b.marked {
			changed = append(changed, a)
		}
	}
	if err = old.Close(); err != nil {
		return err
	}
	if err = fresh.Close(); err != nil {
		return err
	}
	if len(changed) > 0 {
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		for _, edit := range changed {
			if _, err = tx.ExecContext(ctx, "UPDATE events SET note=?,marked=? WHERE id=?", edit.note, edit.marked, edit.id); err != nil {
				return err
			}
		}
		if err = tx.Commit(); err != nil {
			return err
		}
	}
	// Keep all analyst-owned fields. Transport and alert enrichment belong
	// to the new snapshot. The old store is retired immediately after adoption.
	work := current.Work
	work.Generation, work.Recovery = s.Work.Generation, s.Work.Recovery
	work.Enrichment, work.SourceMatches = s.Work.Enrichment, s.Work.SourceMatches
	s.Work = work
	s.last = nil
	return nil
}
