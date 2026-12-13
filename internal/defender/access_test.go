package defender

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
	"timeline-downloader/internal/access"
	"timeline-downloader/internal/winlogin"
)

func TestScopedPermissionDiagnostics(t *testing.T) {
	for _, status := range []int{401, 403} {
		for _, tc := range []struct{ action, required string }{
			{access.Hunting, "ThreatHunting.Read.All"},
			{access.Alert, "SecurityAlert.Read.All"},
			{access.Incident, "SecurityIncident.Read.All"},
			{access.Logs, "Data.Read"},
			{access.Lake, "data lake query service"},
		} {
			session := &mockWindows{transport: func(req *http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: status, Header: http.Header{}, Request: req, Body: io.NopCloser(strings.NewReader("private-service-response"))}, nil
			}}
			c, err := fromWindows(session, "user", "00000000-0000-0000-0000-000000000001", "organizations", "app", true)
			if err != nil {
				t.Fatal(err)
			}
			start, end := scopeFor(24 * time.Hour).times()
			switch tc.action {
			case access.Hunting:
				_, err = c.Query(t.Context(), "scope", start, end)
			case access.Alert:
				_, err = c.get(t.Context(), "alerts_v2", "test")
			case access.Incident:
				_, err = c.get(t.Context(), "incidents", "test")
			default:
				w := workspaceReader{pipe: c.pipe, id: "11111111-2222-3333-4444-555555555555", kind: "logs"}
				if tc.action == access.Lake {
					w.kind = "lake"
				}
				_, err = w.Query(t.Context(), "scope", start, end)
			}
			expected := errAccess
			if status == 403 && tc.action != access.Alert && tc.action != access.Incident {
				expected = errTableAccess
			}
			if !errors.Is(err, expected) || !strings.Contains(err.Error(), tc.required) || !strings.Contains(err.Error(), fmt.Sprintf("%s · HTTP %d", tc.action, status)) || strings.Contains(err.Error(), "private-service-response") {
				t.Fatal(tc, status, err)
			}
			c.Close()
		}
	}
}

func TestIdentityFailuresAreActionSpecific(t *testing.T) {
	for _, tc := range []struct {
		action  string
		err     error
		browser bool
		want    string
	}{
		{access.Login(access.Windows, true), fmt.Errorf("%w · AADSTS90094", winlogin.ErrSignIn), false, "SecurityAlert.Read.All"},
		{access.Login(access.Browser, false), errors.New("AADSTS50011: private-service-response"), true, "http://localhost"},
		{access.Logs, winlogin.ErrAccount, false, access.Mismatch},
		{access.Lake, winlogin.ErrAuth, false, access.Reconnect},
		{access.Logs, errors.New("AADSTS53003: private-service-response"), true, "Conditional Access"},
	} {
		err := identityIssue(tc.action, tc.err, tc.browser)
		if !errors.Is(err, errAccess) || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), "private-service-response") {
			t.Fatal(tc, err)
		}
	}
	if identityIssue(access.Windows, context.Canceled, true) != context.Canceled {
		t.Fatal("cancellation classified as permission problem")
	}
	if serviceIssue(access.Logs, errors.New("network"), "network unavailable").Error() != "network unavailable" {
		t.Fatal("network misdiagnosed")
	}
}

func TestPartialScopeExplainsDeniedTableOnly(t *testing.T) {
	session := &mockWindows{transport: func(req *http.Request) (*http.Response, error) {
		v, _ := io.ReadAll(req.Body)
		status := 200
		if strings.Contains(string(v), "DeviceFileEvents") {
			status = 403
		}
		return &http.Response{StatusCode: status, Header: http.Header{}, Request: req, Body: io.NopCloser(strings.NewReader(`{"results":[{"Expected":0}]}`))}, nil
	}}
	c, _ := fromWindows(session, "user", "00000000-0000-0000-0000-000000000001", "organizations", "app", false)
	defer c.Close()
	s := scopeFor(time.Hour)
	s.Tables = []string{"DeviceFileEvents", "DeviceEvents"}
	p, err := c.Preflight(t.Context(), s, nop)
	if err != nil || len(p.Checks) != 2 || !strings.Contains(p.Checks[0].Issue, "ThreatHunting.Read.All") || p.Checks[1].Issue != "" {
		t.Fatal(err, p.Checks)
	}
	db := workspace(t)
	if err = c.Download(t.Context(), s, db, nop, func(bool) error { return nil }); err != nil || db.Info.Issues != 1 || len(db.Info.Sources) != 2 || !strings.Contains(db.Info.Sources[0].Issue, "HTTP 403") || db.Info.Sources[1].Issue != "" {
		t.Fatal(err, db.Info.Sources)
	}
}
