package main

import (
	"errors"
	"path/filepath"
	"timeline-downloader/internal/timeline"
)

func settled(j recoveryJob) bool {
	return j.Owner != "" && (j.State == "Waiting" || j.State == "Review" || j.State == "Ready")
}

// SyncRecovery follows only the local collection attached to the active view.
// An empty response defers to the next poll when a user action or writer won
// the race. Never interrupt a save, open an unrelated case or contact Microsoft.
func (a *App) SyncRecovery(id string) (*timeline.Report, error) {
	if !validSchedule(id) {
		return nil, errSchedule
	}
	ctx, finish, err := a.begin()
	if err != nil {
		return nil, nil
	}
	defer finish()
	a.mu.Lock()
	current, attached, seen := a.store, a.followID, a.followed
	a.mu.Unlock()
	if current == nil || attached != id {
		return nil, nil
	}
	dir, err := library()
	if err != nil {
		return nil, err
	}
	lock, err := claim(filepath.Join(dir, id+".busy"))
	if err != nil {
		return nil, nil
	}
	defer lock()
	job, err := readRecovery(dir, id)
	if err != nil || !settled(job) || job.Updated <= seen || held(dir, id) {
		return nil, nil
	}
	failure := errors.New("Cannot refresh this timeline safely. The current case is intact. Review the saved snapshot in Investigations.")
	if job.Owner != current.Work.OwnerBinding || job.Tenant != current.Info.Tenant {
		return nil, failure
	}
	next, err := timeline.New("Microsoft Graph")
	if err != nil {
		return nil, failure
	}
	installed := false
	defer func() {
		if !installed {
			next.Close()
		}
	}()
	if err = next.LoadCheckpoint(ctx, filepath.Join(dir, id+".tdcase")); err != nil ||
		next.Info.Rows != job.Rows || next.Info.Issues != job.Gaps ||
		next.CarryForward(ctx, current) != nil || next.Summarize() != nil || next.AnalyzeHunts(ctx) != nil {
		return nil, failure
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if ctx.Err() != nil || a.store != current || a.followID != id {
		return nil, nil
	}
	next.Info.RecoveryID = ""
	a.store, a.followed, installed = next, job.Updated, true
	current.Close()
	report := next.Info
	if job.active() {
		report.RecoveryID = id
	} else {
		a.followID = ""
	}
	return &report, nil
}
