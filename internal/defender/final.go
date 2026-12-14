package defender

import (
	"context"
	"errors"
	"fmt"
	"time"

	"timeline-downloader/internal/timeline"
)

const maxFinalAttempts = 3

func newCheck(s Scope) *timeline.Reconciliation {
	a, b := s.times()
	return &timeline.Reconciliation{
		Automatic: true, State: timeline.Recovering, From: iso(a), To: iso(b),
		Reason:    "Final check pending. Collection is still in progress.",
		Intervals: []timeline.ComparisonDay{},
	}
}

type finalCheck struct {
	history      *graphHistory
	ctx          context.Context
	scope        Scope
	db           *timeline.Store
	graph        Reader
	progress     timeline.Progress
	stopped      map[string]error
	retry        map[string]int64
	previous     map[[4]string]timeline.ComparisonDay
	index, total int
}

func dayKey(d timeline.ComparisonDay) [4]string {
	return [4]string{d.Table, d.Provider, d.From, d.To}
}

// finalPass is part of every queued collection, including scheduled increments.
// It checks the actual saved rows, never the preflight estimate. The next full
// encrypted checkpoint contains both the report and any additional evidence.
func (c *Client) finalPass(ctx context.Context, db *timeline.Store, graph, archive Reader, progress timeline.Progress) error {
	out, r := db.Info.Comparison, &db.Work.Recovery
	if out.State == timeline.Complete && !db.Info.CountIssue() && db.Info.Issues == 0 {
		// An independent alert/incident detail retry has no new time window.
		return nil
	}
	if r.Reconnect {
		out.Summarize(false, "Reconnect with the original work account to finish the final check.")
		progress(out.Reason, 0, 0, db.Info.Rows)
		return nil
	}
	if r.HuntingAt != 0 || r.ArchiveAt != 0 {
		out.Summarize(true, "Final check pending until the outstanding requests resume.")
		progress(out.Reason, 0, 0, db.Info.Rows)
		return nil
	}
	gaps := map[comparisonPart]string{}
	scope, parts, err := comparisonPlan(db, gaps)
	if err != nil {
		out.Summarize(false, "The saved intervals do not cover the approved selection. Check the dates and retry gaps.")
		progress(out.Reason, 0, 0, db.Info.Rows)
		return nil
	}
	f := finalCheck{ctx: ctx, scope: scope, db: db, graph: graph, progress: progress,
		stopped: map[string]error{}, retry: map[string]int64{}, previous: map[[4]string]timeline.ComparisonDay{}, total: len(parts)}
	if h, ok := graph.(*huntingSession); ok {
		f.history = h.history
	}
	for _, day := range out.Intervals {
		f.previous[dayKey(day)] = day
	}
	out.Intervals = []timeline.ComparisonDay{}
	out.Passes++
	for i, p := range parts {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		f.index = i
		progress(fmt.Sprintf("Final check · pass %d · %s · %s", out.Passes, p.table, p.provider), i, len(parts), db.Info.Rows)
		days, complete, err := f.localDays(p)
		if err != nil {
			return err
		}
		if !complete {
			reader := graph
			if p.provider != hunting {
				if archive == nil && gaps[p] == "" && f.stopped[p.provider] == nil {
					// A background job may reuse an existing archive connection.
					// Never open a new consent dialog for a completed archive.
					if automatic(ctx) && (c.archive == nil || c.archive.kind != scope.Archive || c.archive.id != scope.Workspace || c.archive.name != scope.Lake) {
						f.stopped[p.provider] = errors.New("Reconnect to the selected archive and retry the final check")
					} else {
						archive, err = c.prepare(ctx, scope, Plan{Boundary: scope.To})
						if err != nil {
							f.stop(p, err)
						}
					}
				}
				reader = archive
			}
			if err := f.checkPart(p, reader, days, gaps[p]); err != nil {
				return err
			}
		}
		out.Intervals = append(out.Intervals, days...)
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	// Defer local backoff until all other tables have had their turn. A
	// service hold always wins and is never shortened by a local retry.
	for provider, at := range f.retry {
		if provider == hunting {
			if r.HuntingAt == 0 {
				r.LocalRetry = true
			}
			r.HuntingAt = max(r.HuntingAt, at)
		} else {
			r.ArchiveAt = max(r.ArchiveAt, at)
		}
	}
	out.Checked = iso(time.Now())
	waiting := r.HuntingAt != 0 || r.ArchiveAt != 0
	reason := ""
	switch {
	case r.Reconnect:
		reason = "Reconnect with the original work account to finish the final check."
	case waiting:
		reason = "The app will retry outstanding checks automatically. Keep it open and connected."
	case db.Info.Issues != 0:
		reason = "Some source intervals were unavailable. Check access and retry gaps."
	}
	out.Summarize(waiting, reason)
	if out.State == timeline.Incomplete && out.Reason == "" {
		out.Reason = "Saved evidence was preserved. Review the affected dates and source access before retrying."
	}
	progress(fmt.Sprintf("Final check · %s · %d records recovered", out.State, out.Recovered), len(parts), len(parts), db.Info.Rows)
	return nil
}

// Match a previous successful check only by its complete table, source and
// half-open time range and confirm its local count still holds after reopening.
func (f *finalCheck) localDays(p comparisonPart) ([]timeline.ComparisonDay, bool, error) {
	saved, err := f.db.DailyCounts(f.ctx, p.table, p.from, p.to)
	if err != nil {
		return nil, false, err
	}
	var days []timeline.ComparisonDay
	complete := true
	for a := p.from; a.Before(p.to); {
		b := a.Truncate(24 * time.Hour).Add(24 * time.Hour)
		if b.After(p.to) {
			b = p.to
		}
		d := timeline.ComparisonDay{Table: p.table, Provider: p.provider, From: iso(a), To: iso(b), Saved: saved[a.Unix()/86400]}
		old := f.previous[dayKey(d)]
		if old.Checked != "" && old.Issue == "" && old.Service == old.Saved && old.Saved == d.Saved {
			d = old
		} else {
			complete = false
			d.Attempts, d.Recovered = old.Attempts, old.Recovered
			if old.AwaitingRows && old.Saved == d.Saved && old.Service > d.Saved {
				d.AwaitingRows, d.Service = true, old.Service
			}
		}
		days = append(days, d)
		a = b
	}
	return days, complete, nil
}

func (f *finalCheck) stop(p comparisonPart, err error) {
	if retryWindow(&f.db.Work.Recovery, p.provider, err, f.graph) || errors.Is(err, errAccess) {
		f.stopped[p.provider] = err
	} else if errors.Is(err, errTableAccess) {
		f.stopped[p.provider+p.table] = err
	}
}

func (f *finalCheck) deferDay(d *timeline.ComparisonDay) {
	d.Attempts++
	if d.Attempts < maxFinalAttempts {
		at := time.Now().Add(time.Minute << (d.Attempts - 1)).UnixMilli()
		f.retry[d.Provider] = max(at, f.retry[d.Provider])
	}
}

func (f *finalCheck) checkPart(p comparisonPart, reader Reader, days []timeline.ComparisonDay, gap string) error {
	blocked := f.stopped[p.provider]
	if blocked == nil {
		blocked = f.stopped[p.provider+p.table]
	}
	if gap != "" {
		blocked = errors.New(gap)
	}
	if blocked == nil && reader == nil {
		blocked = errors.New("Reconnect to the archive to verify its counts")
	}
	var counts map[int64]int
	var err error
	if blocked == nil {
		if p.provider == hunting && f.history != nil {
			f.history.attempt(finalPhase, p.table, p.from, p.to)
		}
		// When a hold interrupted an event read, spend the next eligible
		// request on those rows. A new post-repair count is still mandatory.
		for _, d := range days {
			if d.Checked == "" && !d.AwaitingRows {
				counts, err = serviceCounts(f.ctx, reader, f.scope, p)
				break
			}
		}
		if err != nil {
			f.stop(p, err)
		}
	} else {
		err = blocked
	}
	if p.provider == hunting && f.history != nil && errors.Is(err, errThrottled) {
		f.history.held(finalPhase, p.table, iso(p.from), iso(p.to), blocked != nil)
	}
	for i := range days {
		if f.ctx.Err() != nil {
			return f.ctx.Err()
		}
		d := &days[i]
		if d.Checked != "" && gap == "" {
			continue
		}
		if err != nil {
			d.Issue = err.Error()
			if errors.Is(err, invalidSummary) {
				f.deferDay(d)
			}
			continue
		}
		a, _ := time.Parse(time.RFC3339Nano, d.From)
		b, _ := time.Parse(time.RFC3339Nano, d.To)
		if counts != nil {
			d.Service = counts[a.Unix()/86400]
		}
		d.Checked, d.AwaitingRows = iso(time.Now()), false
		if d.Saved == d.Service {
			continue
		}
		if d.Attempts >= maxFinalAttempts {
			continue
		}
		if d.Service > d.Saved {
			if held := f.stopped[p.provider]; held != nil {
				d.Issue = held.Error()
				d.AwaitingRows = transient(held)
				if p.provider == hunting && f.history != nil && errors.Is(held, errThrottled) {
					f.history.held(finalPhase, p.table, d.From, d.To, true)
				}
				continue
			}
			if held := f.stopped[p.provider+p.table]; held != nil {
				d.Issue = held.Error()
				continue
			}
			window := comparisonPart{p.table, span{p.provider, a, b}}
			repairErr := f.repair(window, reader, d)
			if repairErr != nil {
				if f.ctx.Err() != nil {
					return f.ctx.Err()
				}
				d.Issue = repairErr.Error()
				d.AwaitingRows = transient(repairErr) && d.Service > d.Saved
				f.stop(p, repairErr)
				if p.provider == hunting && f.history != nil && errors.Is(repairErr, errThrottled) {
					f.history.held(finalPhase, p.table, d.From, d.To, false)
				}
				if transient(repairErr) || errors.Is(repairErr, errAccess) || errors.Is(repairErr, errTableAccess) || errors.Is(repairErr, errDateRange) {
					continue
				}
			}
		}
		if d.Saved != d.Service || d.Issue != "" {
			f.deferDay(d)
		}
	}
	return nil
}

func (f *finalCheck) repair(p comparisonPart, reader Reader, d *timeline.ComparisonDay) error {
	emit := func() {
		f.progress(fmt.Sprintf("Recovering · %s · %s UTC · %d saved, %d at source", p.table, p.from.Format("Jan 2"), d.Saved, d.Service), f.index, f.total, f.db.Info.Rows)
	}
	staging, err := timeline.New("Reconciliation")
	if err != nil {
		return err
	}
	defer staging.Close()
	batch := collector{Reader: reader, store: staging, table: p.table, predicate: f.scope.predicate(p.table), provider: p.provider, emit: emit}
	if err = batch.fetchCounted(f.ctx, p.from, p.to, map[int64]int{p.from.Unix() / 86400: d.Service}); err != nil {
		return err
	}
	n, err := f.db.AppendMissing(f.ctx, staging, p.table, p.provider, p.from, p.to, d.Service)
	if err != nil {
		return err
	}
	d.Saved += n
	d.Recovered += n
	f.progress(fmt.Sprintf("Rechecking %s · added %d", p.table, n), f.index, f.total, f.db.Info.Rows)
	counts, err := serviceCounts(f.ctx, reader, f.scope, p)
	if err != nil {
		return err
	}
	saved, err := f.db.DailyCounts(f.ctx, p.table, p.from, p.to)
	if err != nil {
		return err
	}
	id := p.from.Unix() / 86400
	d.Saved, d.Service, d.Checked = saved[id], counts[id], iso(time.Now())
	return nil
}
