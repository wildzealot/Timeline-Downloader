package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"timeline-downloader/internal/winlogin"
)

const testApprovalClient = "aaaa1111-1111-1111-1111-111111111111"

func TestApprovalOnlyForPublisher(t *testing.T) {
	if winlogin.PublisherBuild() {
		// Never launch an actual review in automated tests.
		return
	}
	if _, err := (&App{}).ReviewOrganization(false); err == nil {
		t.Fatal("organization-owned installation opened shared approval")
	}
}

func TestApprovalReview(t *testing.T) {
	const tenant = "bbbb2222-2222-2222-2222-222222222222"
	const granted = "&admin_consent=True&tenant=" + tenant
	const graph = "https://graph.microsoft.com/"
	seen := map[string]bool{}
	for _, tc := range []struct {
		details     bool
		query, want string
	}{
		{false, granted, "returned"},
		{true, granted, "returned"},
		{false, granted + "&error=consent_required&error_description=private-context", "declined"},
		{false, "&error=access_denied", "declined"},
		{false, "&admin_consent=True", "incomplete"},
		{false, granted + "&admin_consent=false", "incomplete"},
		{false, "&admin_consent=False", "incomplete"},
	} {
		ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
		var callback string
		client := &http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
		got, err := reviewOrganization(ctx, testApprovalClient, tc.details, func(target string) error {
			u, err := url.Parse(target)
			if err != nil || u.Scheme != "https" || u.Host != "login.microsoftonline.com" || u.Path != "/organizations/v2.0/adminconsent" || u.User != nil || u.Fragment != "" {
				t.Fatal("unexpected Microsoft destination")
			}
			q := u.Query()
			scope := graph + "ThreatHunting.Read.All"
			if tc.details {
				scope += " " + graph + "SecurityAlert.Read.All " + graph + "SecurityIncident.Read.All"
			}
			state := q.Get("state")
			if len(q) != 4 || q.Get("client_id") != testApprovalClient || len(state) < 24 || seen[state] || q.Get("scope") != scope {
				t.Fatal("unexpected review parameters")
			}
			seen[state] = true
			reply, err := url.Parse(q.Get("redirect_uri"))
			if err != nil || reply.Scheme != "http" || reply.Hostname() != "localhost" || reply.Port() == "" || reply.Path != "" || reply.RawQuery != "" {
				t.Fatal("expected ephemeral localhost redirect")
			}
			callback = reply.String() + "/?state=" + url.QueryEscape(state)
			for _, test := range []struct {
				link, method, host string
				want               int
			}{
				{reply.String() + "/?state=wrong" + granted, "GET", "", 400},
				{callback + "&state=other" + granted, "GET", "", 400},
				{callback + granted, "POST", "", 400},
				{callback + granted, "GET", "example.invalid", 400},
				{callback + tc.query, "GET", "", 200},
			} {
				req, err := http.NewRequestWithContext(ctx, test.method, test.link, nil)
				if err != nil {
					t.Fatal(err)
				}
				if test.host != "" {
					req.Host = test.host
				}
				resp, err := client.Do(req)
				if err != nil {
					t.Fatal(err)
				}
				body, err := io.ReadAll(resp.Body)
				resp.Body.Close()
				if err != nil || resp.StatusCode != test.want || resp.Header.Get("Cache-Control") != "no-store" ||
					strings.Contains(string(body), "private-context") || strings.Contains(string(body), tenant) || strings.Contains(string(body), state) {
					t.Fatal("invalid or sensitive callback response")
				}
			}
			return nil
		})
		cancel()
		if err != nil || got != tc.want {
			t.Fatalf("got %q, %v, want %q", got, err, tc.want)
		}
		if resp, err := client.Get(callback); err == nil {
			resp.Body.Close()
			t.Fatal("listener stayed open")
		}
	}
}

func TestApprovalStops(t *testing.T) {
	for _, input := range []string{"", "https://example.invalid", "00000000-0000-0000-0000-000000000000", "00000003-0000-0000-c000-000000000000", testApprovalClient + "&scope=extra"} {
		if _, err := reviewOrganization(t.Context(), input, false, func(string) error { t.Fatal("opened invalid client"); return nil }); err == nil {
			t.Fatal("accepted invalid input")
		}
	}
	if _, err := reviewOrganization(t.Context(), testApprovalClient, false, func(string) error { return errors.New("private-context") }); err == nil || strings.Contains(err.Error(), "private-context") {
		t.Fatal("launch error handling")
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	if got, err := reviewOrganization(ctx, testApprovalClient, false, func(string) error { cancel(); return nil }); err != nil || got != "cancelled" {
		t.Fatal("cancel did not stop review")
	}
	timeout, stop := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer stop()
	if got, err := reviewOrganization(timeout, testApprovalClient, false, func(string) error { return nil }); err != nil || got != "timeout" {
		t.Fatal("review did not time out")
	}
}
