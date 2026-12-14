package defender

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

type mockWindows struct {
	transport
	archive string
	closed  bool
}

func (m *mockWindows) Prepare(ctx context.Context, kind, workspace, lake string) error {
	m.archive = kind + ":" + workspace
	return ctx.Err()
}
func (m *mockWindows) Close()          { m.closed = true }
func (m *mockWindows) Binding() string { return strings.Repeat("A", 64) }

func TestWindowsEnforcesTenant(t *testing.T) {
	session := &mockWindows{}
	_, err := fromWindows(session, "work", "aaaa1111-1111-1111-1111-111111111111", "bbbb1111-1111-1111-1111-111111111111", "app", false)
	if err == nil || !session.closed {
		t.Fatal("accepted a different directory")
	}
	if _, err = NativeSignIn(t.Context(), "bad", "bad", false, false); err == nil {
		t.Fatal("accepted invalid registration")
	}
}

func TestWindowsThreePeriodPreflightAndCollection(t *testing.T) {
	synctest.Test(t, checkWindowsThreePeriodPreflightAndCollection)
}

func checkWindowsThreePeriodPreflightAndCollection(t *testing.T) {
	for _, after := range []int{30, 90} {
		s := scopeFor(180 * 24 * time.Hour)
		s.Tables = []string{"DeviceEvents"}
		s.Extended = true
		s.Archive = "logs"
		s.ArchiveAfter = after
		s.Workspace = "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"
		tid := "00000000-0000-0000-0000-000000000001"
		n := 0
		session := &mockWindows{transport: func(req *http.Request) (*http.Response, error) {
			if req.Header.Get("Authorization") != "" {
				t.Error("broker authorization escaped to parent")
			}
			n++
			body := `{"results":[{"Expected":0}]}`
			if req.URL.Host == "api.loganalytics.azure.com" {
				body = `{"tables":[{"columns":[{"name":"Expected"}],"rows":[[0]]}]}`
			}
			return &http.Response{StatusCode: 200, Header: http.Header{}, Request: req, Body: io.NopCloser(strings.NewReader(body))}, nil
		}}
		c, err := fromWindows(session, "user", tid, "organizations", "app", false)
		if err != nil || c.Tenant != tid {
			t.Fatal("directory binding failed", err)
		}
		plan, err := c.Preflight(t.Context(), s, nop)
		if err != nil || len(plan.Checks) != 3 || n != 3 || session.archive != "logs:"+s.Workspace {
			t.Fatal(err, n, plan, session.archive)
		}
		if plan.Checks[0].Provider != hunting || plan.Checks[2].Provider != logs || (plan.Checks[1].Provider == hunting) != (after == 90) {
			t.Fatal("unexpected providers", plan)
		}
		if plan.Checks[0].From != plan.Checks[1].To || plan.Checks[1].From != plan.Checks[2].To {
			t.Fatal("time gap")
		}
		s.Boundary = plan.Boundary
		db := workspace(t)
		if err = c.Download(t.Context(), s, db, nop, func(bool) error { return nil }); err != nil {
			t.Fatal(err)
		}
		if n != plan.Windows+3 || db.Info.Tenant != tid || len(db.Info.Sources) != plan.Windows || db.Info.Issues != 0 {
			t.Fatal("window mismatch", n, plan.Windows)
		}
		db.Info.Tenant = "another"
		if err = c.Download(t.Context(), s, db, nop, func(bool) error { return nil }); err == nil {
			t.Fatal("wrong tenant allowed to resume")
		}
		c.Close()
		if !session.closed {
			t.Fatal("connection remained open")
		}
	}
}

func TestHistoryBoundaryValidation(t *testing.T) {
	s := scopeFor(30 * 24 * time.Hour)
	s.ArchiveAfter = 180
	if _, err := s.Validate(time.Now()); err == nil {
		t.Fatal("invalid boundary")
	}
	s.ArchiveAfter = 0
	c := Client{native: &mockWindows{}}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := c.Preflight(ctx, s, nop)
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
