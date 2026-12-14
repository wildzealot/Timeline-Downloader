package defender

import (
	"context"
	"time"

	"timeline-downloader/internal/timeline"
	"timeline-downloader/internal/worker"
)

const collectionPhase = "Collection"
const finalPhase = "Final check"

// Summarize repeated service holds by range. A request skipped because a
// different table hit a limit is neither a failed request nor a retry.
type graphHistory struct {
	db      *timeline.Store
	touched map[int]bool
}

func (h *graphHistory) attempt(phase, table string, a, b time.Time) {
	for i := range h.db.Info.GraphRecovery {
		w := &h.db.Info.GraphRecovery[i]
		if w.Table != table || w.Phase != phase || w.State == "Verified" || h.touched[i] {
			continue
		}
		start, _ := time.Parse(time.RFC3339Nano, w.From)
		end, _ := time.Parse(time.RFC3339Nano, w.To)
		if a.Before(end) && start.Before(b) {
			w.Retries++
			h.touched[i] = true
		}
	}
}

func (h *graphHistory) held(phase, table, from, to string, deferred bool) {
	info := &h.db.Info
	now := iso(time.Now())
	index := len(info.GraphRecovery)
	for i, w := range info.GraphRecovery {
		if w.Phase == phase && w.Table == table && w.From == from && w.To == to && w.State != "Verified" {
			index = i
			break
		}
	}
	if index == len(info.GraphRecovery) {
		info.GraphRecovery = append(info.GraphRecovery, timeline.GraphWindow{Table: table, Phase: phase, From: from, To: to, First: now})
	}
	w := &info.GraphRecovery[index]
	w.Last, w.State = now, "Waiting"
	w.RetryAfter = iso(time.UnixMilli(h.db.Work.Recovery.HuntingAt))
	if deferred {
		w.Deferred++
	} else {
		w.Limited++
	}
}

// A retry may split one original gap into many leaves. Verify the entire
// original range, including empty leaves, before closing a recovery entry.
func (h *graphHistory) finish(ctx context.Context) error {
	info := &h.db.Info
	var checked []timeline.Source
	for _, w := range info.GraphRecovery {
		if w.Phase == finalPhase && w.State != "Verified" {
			for _, d := range info.Comparison.Intervals {
				if d.Provider == hunting && d.Issue == "" && d.Checked != "" && d.Saved == d.Service {
					checked = append(checked, timeline.Source{Name: d.Table, Provider: hunting, From: d.From, To: d.To})
				}
			}
			break
		}
	}
	for i := range info.GraphRecovery {
		w := &info.GraphRecovery[i]
		if w.State == "Verified" {
			continue
		}
		a, _ := time.Parse(time.RFC3339Nano, w.From)
		b, _ := time.Parse(time.RFC3339Nano, w.To)
		sources := info.Sources
		if w.Phase == finalPhase {
			sources = checked
		}
		outstanding := pending(worker.TimeChunk{From: a, To: b}, w.Table, hunting, sources)
		switch {
		case len(outstanding) == 0:
			w.State = "Verified"
		case h.db.Work.Recovery.HuntingAt > 0:
			w.State = "Waiting"
			w.RetryAfter = iso(time.UnixMilli(h.db.Work.Recovery.HuntingAt))
		default:
			w.State = "Review"
		}
		if !h.touched[i] && w.State == "Waiting" && w.Phase == collectionPhase {
			continue
		}
		counts, err := h.db.DailyCounts(ctx, w.Table, a, b)
		if err != nil {
			return err
		}
		w.Saved = 0
		for _, n := range counts {
			w.Saved += n
		}
	}
	return nil
}
