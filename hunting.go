package main

import (
	"errors"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"io"
	"os"
	"path/filepath"
	"time"
	"timeline-downloader/internal/defender"
	"timeline-downloader/internal/timeline"
)

func (a *App) Hunts(q timeline.HuntQuery) (timeline.HuntPage, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.store == nil {
		return timeline.HuntPage{}, noTimeline
	}
	return a.store.Hunts(q), nil
}
func (a *App) ReviewFinding(id, state string) error {
	return a.edit(func(s *timeline.Store) error { return s.Disposition(id, state) })
}
func (a *App) SelectHunts(families []string) error {
	return a.edit(func(s *timeline.Store) error { return s.SelectHunts(families) })
}

func (a *App) Indicators(input, action string) (timeline.FeedResult, error) {
	var r timeline.FeedResult
	ctx, end, err := a.begin()
	if err != nil {
		return r, err
	}
	defer end()
	a.mu.Lock()
	s := a.store
	a.mu.Unlock()
	if s == nil {
		return r, noTimeline
	}
	source := "Pasted list"
	var feed []timeline.Indicator
	switch action {
	case "csv":
		path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{Title: "Open local indicator feed", Filters: []runtime.FileFilter{{DisplayName: "CSV or text", Pattern: "*.csv;*.txt"}}})
		if err != nil || path == "" {
			r.Canceled = true
			return r, err
		}
		f, err := os.Open(path)
		if err != nil {
			return r, err
		}
		defer f.Close()
		b, err := io.ReadAll(io.LimitReader(f, timeline.MaxFeedBytes+1))
		if err != nil {
			return r, err
		}
		input, source = string(b), filepath.Base(path)
	case "paste", "clear":
	default:
		return r, errors.New("choose a list or a CSV file")
	}
	if action != "clear" {
		feed, r, err = timeline.ParseIndicators(s.Work.Indicators, input, source, time.Now())
		if err != nil || r.Added == 0 {
			return r, err
		}
	}
	index, err := s.BuildHunts(ctx, feed)
	if err != nil {
		return timeline.FeedResult{}, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if ctx.Err() != nil {
		return timeline.FeedResult{}, ctx.Err()
	}
	s.SetHunts(index, feed)
	a.changed = true
	return r, nil
}

func (a *App) PreviewQuery(input string, from, to int64) (timeline.ExpertRun, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return defender.ExpertPlan(a.store, input, from, to, time.Now())
}

func (a *App) RunQuery(input string, from, to int64, reviewed string) (timeline.ExpertRun, error) {
	ctx, end, err := a.begin()
	if err != nil {
		return timeline.ExpertRun{}, err
	}
	defer end()
	a.mu.Lock()
	s, c := a.store, a.client
	a.mu.Unlock()
	plan, err := defender.ExpertPlan(s, input, from, to, time.Now())
	if err != nil {
		return timeline.ExpertRun{}, err
	}
	if plan.Query != reviewed {
		return timeline.ExpertRun{}, errors.New("the case or query changed. Review the scope before running again")
	}
	if c == nil {
		return timeline.ExpertRun{}, errors.New("connect with the account used for this collection first")
	}
	run, err := c.RunExpert(ctx, s, plan, a.progress)
	if err != nil {
		return timeline.ExpertRun{}, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if ctx.Err() != nil {
		return timeline.ExpertRun{}, ctx.Err()
	}
	s.Work.Expert = &run
	a.changed = true
	return run, nil
}
