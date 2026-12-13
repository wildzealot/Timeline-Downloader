package main

import (
	"testing"
	"time"
	"timeline-downloader/internal/defender"
)

func TestDailyUpdateBoundaries(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Millisecond)
	scope := defender.Scope{Devices: []string{"device"}, To: now.Add(-24 * time.Hour).UnixMilli(), Boundary: now.Add(-30 * 24 * time.Hour).UnixMilli(), Archive: "logs", Workspace: "11111111-1111-1111-1111-111111111111", ArchiveAfter: 30}
	next, err := nextInterval(scope, now, true)
	if err != nil || next.From != scope.To || next.To != now.Add(-30*time.Minute).UnixMilli() || next.Boundary != scope.To {
		t.Fatal(err, next)
	}
	plan, err := next.Validate(now)
	if err != nil || plan.Boundary > next.From {
		t.Fatal("automatic update would access a workspace", err)
	}
	manual, err := nextInterval(scope, now, false)
	if err != nil || manual.To != now.UnixMilli() {
		t.Fatal("manual update must continue to now")
	}
	for _, last := range []time.Time{now.Add(-30 * 24 * time.Hour), now.Add(-time.Minute)} {
		scope.To = last.UnixMilli()
		if _, err := nextInterval(scope, now, true); err == nil {
			t.Fatal("invalid automatic interval")
		}
	}
}
