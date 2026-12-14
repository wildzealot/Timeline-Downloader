package defender

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"
	"timeline-downloader/internal/winlogin"
)

type reviewSession struct {
	mockWindows
	prep     error
	attempts int
}

func (s *reviewSession) Prepare(ctx context.Context, kind, id, name string) error {
	s.attempts++
	return s.prep
}

func reviewFixture(t *testing.T, session *reviewSession) (*Client, Scope) {
	t.Helper()
	s := scopeFor(180 * 24 * time.Hour)
	s.Extended = true
	s.Tables = []string{"DeviceEvents"}
	c, err := fromWindows(session, "synthetic", "00000000-0000-0000-0000-000000000001", "organizations", "app", false)
	if err != nil {
		t.Fatal(err)
	}
	return c, s
}

func counts(req *http.Request, status int) (*http.Response, error) {
	data := `{"results":[{"Expected":0}]}`
	if req.URL.Host == "api.loganalytics.azure.com" {
		data = `{"tables":[{"columns":[{"name":"Expected"}],"rows":[[0]]}]}`
	}
	return &http.Response{StatusCode: status, Header: http.Header{}, Request: req, Body: io.NopCloser(strings.NewReader(data))}, nil
}

func TestAvailableHistoryAndRetry(t *testing.T) {
	synctest.Test(t, checkAvailableHistoryAndRetry)
}

func checkAvailableHistoryAndRetry(t *testing.T) {
	session := &reviewSession{prep: winlogin.ErrSignIn}
	c, s := reviewFixture(t, session)
	s.Archive, s.Workspace, s.ArchiveAfter = "logs", "00000000-0000-0000-0000-000000000002", 30
	graph, logs := 0, 0
	session.transport = func(req *http.Request) (*http.Response, error) {
		if req.URL.Host == "graph.microsoft.com" {
			graph++
		} else {
			logs++
		}
		return counts(req, 200)
	}
	ctx := t.Context()
	p, err := c.Preflight(ctx, s, nop)
	if err != nil || len(p.Checks) != 3 || p.Checks[0].Issue != "" || p.Checks[1].Issue == "" || p.Checks[2].Issue == "" {
		t.Fatal(p, err)
	}
	s.Boundary = p.Boundary
	db := workspace(t)
	save := func(bool) error { return nil }
	if err = c.DownloadReviewed(ctx, s, db, nop, save); err != nil {
		t.Fatal(err)
	}
	if db.Info.Issues != 2 || graph < 2 || logs != 0 || session.attempts != 1 || !strings.Contains(db.Info.Sources[0].Issue, "Log Analytics") {
		t.Fatal(graph, logs, session.attempts, db.Info)
	}
	before := graph
	session.prep = nil
	if err = c.Download(ctx, s, db, nop, save); err != nil {
		t.Fatal(err)
	}
	if db.Info.Issues != 0 || graph != before || logs == 0 || session.attempts != 2 {
		t.Fatal("did not retry gaps only", db.Info)
	}
	session.prep = winlogin.ErrAccount
	c.archive = nil
	if _, err = c.Preflight(ctx, s, nop); !errors.Is(err, winlogin.ErrAccount) || c.review != nil {
		t.Fatal("account mismatch must halt review", err)
	}
}

// A single provider serves two adjacent periods, but only the newer one is
// available. A seven-day transfer window straddles their shared boundary.
func TestReviewedPartialArchiveBoundary(t *testing.T) {
	synctest.Test(t, checkReviewedPartialArchiveBoundary)
}

func checkReviewedPartialArchiveBoundary(t *testing.T) {
	session := &reviewSession{}
	c, s := reviewFixture(t, session)
	s.Archive, s.Workspace, s.ArchiveAfter = "logs", "00000000-0000-0000-0000-000000000002", 30
	var boundary time.Time
	var old, recent time.Duration
	retry := false
	session.transport = func(req *http.Request) (*http.Response, error) {
		if req.URL.Host == "graph.microsoft.com" {
			if retry {
				t.Error("retried successful Graph data")
			}
			return counts(req, 200)
		}
		var body map[string]string
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		parts := strings.Split(body["timespan"], "/")
		from, e1 := time.Parse(time.RFC3339Nano, parts[0])
		to, e2 := time.Parse(time.RFC3339Nano, parts[1])
		if e1 != nil || e2 != nil || !to.After(from) {
			t.Fatal(parts)
		}
		if strings.Contains(body["query"], "First=min") {
			if boundary.IsZero() {
				boundary = from
				return counts(req, 200)
			}
			if !to.Equal(boundary) {
				t.Fatal("noncontiguous source checks")
			}
			return counts(req, 403)
		}
		if retry {
			if to.After(boundary) {
				t.Fatal("retried previously successful interval")
			}
			old += to.Sub(from)
		} else {
			if from.Before(boundary) {
				t.Fatal("queried denied dates")
			}
			recent += to.Sub(from)
		}
		return counts(req, 200)
	}
	p, err := c.Preflight(t.Context(), s, nop)
	if err != nil || len(p.Checks) != 3 || p.Checks[2].Issue == "" {
		t.Fatal(p, err)
	}
	s.Boundary = p.Boundary
	db := workspace(t)
	save := func(bool) error { return nil }
	if err = c.DownloadReviewed(t.Context(), s, db, nop, save); err != nil || db.Info.Issues != 1 || recent != time.UnixMilli(p.Boundary).Sub(boundary) {
		t.Fatal("newer archive interval", recent, db.Info.Issues, err)
	}
	retry = true
	if err = c.Download(t.Context(), s, db, nop, save); err != nil || db.Info.Issues != 0 || old != boundary.Sub(time.UnixMilli(s.From)) {
		t.Fatal("older archive interval", old, db.Info.Issues, err)
	}
}

func TestReviewBoundsAndPartialTable(t *testing.T) {
	synctest.Test(t, checkReviewBoundsAndPartialTable)
}

func checkReviewBoundsAndPartialTable(t *testing.T) {
	session := &reviewSession{}
	c, s := reviewFixture(t, session)
	s.Tables = append(s.Tables, "DeviceFileEvents")
	failed := 0
	session.transport = func(req *http.Request) (*http.Response, error) {
		var body map[string]string
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if strings.HasPrefix(body["Query"], "DeviceFileEvents ") {
			failed++
			return counts(req, 403)
		}
		return counts(req, 200)
	}
	ctx := t.Context()
	db := workspace(t)
	save := func(bool) error { return nil }
	p, err := c.Preflight(ctx, s, nop)
	if err != nil || len(p.Checks) != 6 || failed != 3 {
		t.Fatal(p, err)
	}
	s.Boundary = p.Boundary
	if err = c.DownloadReviewed(ctx, s, db, nop, save); err != nil || failed != 3 || db.Info.Issues != 3 {
		t.Fatal("queried a skipped interval", failed, db.Info, err)
	}
	if c.DownloadReviewed(ctx, s, workspace(t), nop, save) == nil {
		t.Fatal("reused review")
	}
	p, err = c.Preflight(ctx, s, nop)
	if err != nil {
		t.Fatal(err)
	}
	s.Boundary = p.Boundary
	s.Devices[0] = "another"
	if c.DownloadReviewed(ctx, s, workspace(t), nop, save) == nil {
		t.Fatal("accepted different scope")
	}
	s.Tables = []string{"DeviceFileEvents"}
	p, err = c.Preflight(ctx, s, nop)
	if err != nil {
		t.Fatal(err)
	}
	s.Boundary = p.Boundary
	if c.DownloadReviewed(ctx, s, workspace(t), nop, save) == nil {
		t.Fatal("accepted all failed review")
	}
}
