package defender

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"sort"
	"time"

	"timeline-downloader/internal/timeline"
)

type comparisonPart struct {
	table string
	span
}

var incompleteCase = errors.New("finish collection and retry gaps before comparing counts")
var invalidSummary = errors.New("the service returned an incomplete daily summary")

// Make a new read-only query with a different aggregation from collection.
// Derive the exact target predicates from the validated saved request.
func comparisonParts(db *timeline.Store) (Scope, []comparisonPart, error) {
	return comparisonPlan(db, nil)
}

// The automatic pass accounts for inaccessible intervals without querying
// excluded sources. Manual comparisons still require an uninterrupted case.
func comparisonPlan(db *timeline.Store, gaps map[comparisonPart]string) (Scope, []comparisonPart, error) {
	var s Scope
	if db.Info.Paused || db.Info.Issues != 0 && gaps == nil || json.Unmarshal(db.Work.Request, &s) != nil || s.To != db.Info.End || db.Info.Start > s.From || s.To > time.Now().UnixMilli() {
		return s, nil, incompleteCase
	}
	plan, err := s.Validate(time.UnixMilli(s.To))
	if err != nil {
		return s, nil, err
	}
	byTable := map[string][]span{}
	for _, src := range db.Info.Sources {
		if src.Supplement {
			continue
		}
		if !slices.Contains(plan.Tables, src.Name) || src.Issue != "" && gaps == nil ||
			!(src.Provider == hunting || src.Provider == logs && s.Archive == "logs" || src.Provider == lake && s.Archive == "lake") {
			return s, nil, incompleteCase
		}
		a, e1 := time.Parse(time.RFC3339Nano, src.From)
		b, e2 := time.Parse(time.RFC3339Nano, src.To)
		if e1 != nil || e2 != nil || !a.Before(b) || b.Sub(a) > chunk && src.Issue == "" {
			return s, nil, incompleteCase
		}
		window := span{src.Provider, a.UTC(), b.UTC()}
		byTable[src.Name] = append(byTable[src.Name], window)
		if src.Issue != "" {
			gaps[comparisonPart{src.Name, window}] = src.Issue
		}
	}
	var parts []comparisonPart
	for _, table := range plan.Tables {
		windows := byTable[table]
		sort.Slice(windows, func(i, j int) bool { return windows[i].from.Before(windows[j].from) })
		cursor := time.UnixMilli(db.Info.Start)
		for _, w := range windows {
			if !cursor.Equal(w.from) {
				return s, nil, incompleteCase
			}
			cursor = w.to
			if gaps != nil {
				// An extension authorizes the increment alone.
				if w.to.UnixMilli() <= s.From {
					continue
				}
				if w.from.UnixMilli() < s.From {
					return s, nil, incompleteCase
				}
			}
			i := len(parts) - 1
			if i >= 0 && parts[i].table == table && parts[i].provider == w.provider && w.to.Sub(parts[i].from) <= 30*24*time.Hour && gaps[parts[i]] == "" && gaps[comparisonPart{table, w}] == "" {
				parts[i].to = w.to
			} else {
				parts = append(parts, comparisonPart{table, w})
			}
		}
		if !cursor.Equal(time.UnixMilli(db.Info.End)) {
			return s, nil, incompleteCase
		}
	}
	if len(parts) == 0 {
		return s, nil, incompleteCase
	}
	s.Details = false // comparing event counts never requests extra alert scopes
	return s, parts, nil
}

func (c *Client) Reconcile(ctx context.Context, db *timeline.Store, progress timeline.Progress) (*timeline.Reconciliation, error) {
	if err := c.CheckCase(db); err != nil {
		return nil, err
	}
	scope, parts, err := comparisonParts(db)
	if err != nil {
		return nil, err
	}
	var archive Reader
	for _, p := range parts {
		if p.provider != hunting {
			archive, err = c.prepare(ctx, scope, Plan{Boundary: scope.To})
			if err != nil {
				return nil, err
			}
			break
		}
	}
	graph := &huntingSession{client: c, notify: progress}
	return compareCounts(ctx, scope, db, parts, graph, archive, graph.progress)
}

func serviceCounts(ctx context.Context, reader Reader, s Scope, p comparisonPart) (map[int64]int, error) {
	return readDays(ctx, reader, query(p.table, s.predicate(p.table), p.provider, p.from, p.to), p.span)
}

func readDays(ctx context.Context, reader Reader, base string, p span) (map[int64]int, error) {
	field := "Timestamp"
	if p.provider != hunting {
		field = "TimeGenerated"
	}
	q := base + " | summarize Total=count() by Bucket=bin(" + field + ", 1d)"
	rows, err := reader.Query(ctx, q, p.from, p.to)
	if err != nil {
		return nil, err
	}
	result := map[int64]int{}
	for _, raw := range rows {
		var row struct {
			Total  json.Number
			Bucket string
		}
		if json.Unmarshal(raw, &row) != nil {
			return nil, invalidSummary
		}
		n, e1 := row.Total.Int64()
		day, e2 := time.Parse(time.RFC3339Nano, row.Bucket)
		id := day.Unix() / 86400
		_, duplicated := result[id]
		if e1 != nil || e2 != nil || duplicated || n < 0 || !day.Truncate(24*time.Hour).Equal(day) || !day.Before(p.to) || !day.Add(24*time.Hour).After(p.from) {
			return nil, invalidSummary
		}
		result[id] = int(n)
	}
	return result, nil
}

func compareCounts(ctx context.Context, s Scope, db *timeline.Store, parts []comparisonPart, graph, archive Reader, progress timeline.Progress) (*timeline.Reconciliation, error) {
	result := &timeline.Reconciliation{From: iso(time.UnixMilli(db.Info.Start)), To: iso(time.UnixMilli(db.Info.End))}
	stopped := map[string]error{}
	for i, p := range parts {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		progress(p.table, i, len(parts), db.Info.Rows)
		r := graph
		if p.provider != hunting {
			r = archive
		}
		stop := stopped[p.provider]
		if stop == nil {
			stop = stopped[p.provider+p.table]
		}
		budget := maxProbeSplits
		ranges := readSummaries(ctx, r, s, p.table, p.span, &budget, &stop, func(window span) (map[int64]int, error) {
			return serviceCounts(ctx, r, s, comparisonPart{p.table, window})
		})
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if errors.Is(stop, errAccess) || errors.Is(stop, errThrottled) {
			stopped[p.provider] = stop
		}
		if errors.Is(stop, errTableAccess) {
			stopped[p.provider+p.table] = stop
		}
		// A cutoff may divide a UTC day. Compare SQLite and the service
		// over exactly the same part of that day.
		for _, v := range ranges {
			saved, err := db.DailyCounts(ctx, p.table, v.from, v.to)
			if err != nil {
				return nil, err
			}
			for a := v.from; a.Before(v.to); {
				b := a.Truncate(24 * time.Hour).Add(24 * time.Hour)
				if b.After(v.to) {
					b = v.to
				}
				id := a.Unix() / 86400
				d := timeline.ComparisonDay{Table: p.table, Provider: p.provider, From: iso(a), To: iso(b), Saved: saved[id], Service: v.value[id]}
				if v.issue != nil {
					d.Issue = v.issue.Error()
				}
				d.Checked = iso(time.Now())
				result.Intervals = append(result.Intervals, d)
				a = b
			}
		}
	}
	result.Checked = iso(time.Now())
	result.Summarize(false, "")
	return result, nil
}
