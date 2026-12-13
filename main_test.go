package main

import (
	"context"
	"errors"
	"testing"
	"timeline-downloader/internal/timeline"
)

func TestRetainWorkspaceOnFailure(t *testing.T) {
	a := &App{ctx: t.Context()}
	defer a.shutdown(t.Context())
	report, err := a.Sample()
	if err != nil {
		t.Fatal(err)
	}
	ctx, finish, err := a.begin()
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = a.begin(); err == nil {
		t.Fatal("started two operations")
	}
	a.Cancel()
	if !errors.Is(ctx.Err(), context.Canceled) {
		t.Fatal("cancel ignored")
	}
	finish()
	for _, failure := range []error{nil, errors.New("unreadable")} {
		_, err = a.replace(ctx, "Microsoft Graph", func(*timeline.Store) error { return failure })
		if err == nil {
			t.Fatal("expected failure")
		}
		p, err := a.Query(timeline.Filter{Size: 1})
		if err != nil || p.Total != report.Rows {
			t.Fatal(err, p.Total)
		}
	}
}
