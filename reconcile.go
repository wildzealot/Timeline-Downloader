package main

import (
	"errors"
	"timeline-downloader/internal/timeline"
)

func (a *App) CompareCounts() (timeline.Report, error) {
	ctx, end, err := a.begin()
	if err != nil {
		return timeline.Report{}, err
	}
	defer end()
	a.mu.Lock()
	s, c := a.store, a.client
	a.mu.Unlock()
	if c == nil {
		return timeline.Report{}, errors.New("connect to Microsoft to compare counts")
	}
	if s == nil {
		return timeline.Report{}, noTimeline
	}
	results, err := c.Reconcile(ctx, s, a.progress)
	if err != nil {
		return timeline.Report{}, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if ctx.Err() != nil {
		return timeline.Report{}, ctx.Err()
	}
	if s.Info.Comparison != nil && s.Info.Comparison.Automatic {
		s.Info.Recheck = results
	} else {
		s.Info.Comparison = results
	}
	a.changed = true
	return s.Info, nil
}
