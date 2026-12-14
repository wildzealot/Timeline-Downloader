package defender

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"timeline-downloader/internal/timeline"
)

type testBroker struct {
	mockWindows
	binding string
}

func (b *testBroker) Binding() string { return b.binding }
func (b *testBroker) Prepare(context.Context, string, string, string) error {
	b.archive = "unexpected"
	return errors.New("unexpected archive preparation")
}

func TestCaseOwnerChangeStopsBeforeQueries(t *testing.T) {
	s := scopeFor(24 * time.Hour)
	s.Tables = []string{"DeviceEvents"}
	s.Archive, s.Workspace, s.Boundary = "logs", "00000000-0000-0000-0000-000000000007", s.To
	db := workspace(t)
	db.Info.Start, db.Info.End, db.Info.Tenant = s.From, s.To, "directory"
	db.Work.Request, _ = json.Marshal(s)
	db.Work.OwnerBinding = strings.Repeat("A", 64)
	db.Info.Comparison = &timeline.Reconciliation{Matched: 1}
	client := &Client{Tenant: "directory", native: &testBroker{binding: strings.Repeat("B", 64)}}
	for _, c := range []*Client{client, {Tenant: "directory", app: "app", account: "another"}} {
		c.archive = nil
		before, _ := json.Marshal([]any{db.Info, db.Work})
		// A mismatch must fail before preparing a workspace or saving a checkpoint.
		if err := c.Download(t.Context(), s, db, nop, func(bool) error {
			t.Fatal("saved a case under the wrong account")
			return nil
		}); err == nil || !strings.Contains(err.Error(), "original") {
			t.Fatal("missing account guidance", err)
		}
		if c.archive != nil || client.native.(*testBroker).archive != "" {
			t.Fatal("contacted archive before owner check")
		}
		if _, err := c.Reconcile(t.Context(), db, nop); err == nil || !strings.Contains(err.Error(), "original") {
			t.Fatal("compared with a different analyst", err)
		}
		after, _ := json.Marshal([]any{db.Info, db.Work})
		if string(before) != string(after) {
			t.Fatal("request or evidence changed")
		}
	}
}

func TestWindowsOwnerRetainedOnUpdate(t *testing.T) {
	b := &testBroker{binding: strings.Repeat("A", 64)}
	b.transport = func(req *http.Request) (*http.Response, error) { return counts(req, 200) }
	c, err := fromWindows(b, "tester", "00000000-0000-0000-0000-000000000001", "organizations", "app", false)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	s := scopeFor(time.Hour)
	s.Tables = []string{"DeviceEvents"}
	db := workspace(t)
	for i := 0; i < 2; i++ {
		if err := c.Download(t.Context(), s, db, nop, func(bool) error { return nil }); err != nil || db.Work.OwnerBinding != b.binding {
			t.Fatal("did not retain original Windows identity", err)
		}
		s.From, s.To = s.To, s.To+1000
	}
}

func TestBrowserCaseUsesAccountAndRegistration(t *testing.T) {
	db := workspace(t)
	c := &Client{app: "one", Tenant: "only", account: "home-identifier"}
	db.Info.Tenant = c.Tenant
	db.Work.OwnerBinding = c.caseOwner()
	if !strings.HasPrefix(db.Work.OwnerBinding, browserBinding) || strings.Contains(db.Work.OwnerBinding, c.account) {
		t.Fatal("browser cases require a private, distinct ownership reference")
	}
	if _, ok := c.DailyIdentity(); ok || c.CheckCase(db) != nil {
		t.Fatal("browser user must be able to reopen but cannot schedule")
	}
	for _, other := range []*Client{
		{Tenant: c.Tenant, app: c.app, account: "other"},
		{Tenant: c.Tenant, app: c.app, account: strings.ToUpper(c.account)},
		{Tenant: c.Tenant, app: "two", account: c.account},
		{Tenant: c.Tenant, app: c.app, native: &mockWindows{}},
	} {
		err := other.CheckCase(db)
		if err == nil || !strings.Contains(err.Error(), "Default browser") || strings.Contains(err.Error(), c.account) {
			t.Fatal("wrong or identifying error", err)
		}
	}
	db.Work.OwnerBinding = ""
	if err := c.CheckCase(db); err != nil || db.Work.OwnerBinding != "" {
		t.Fatal("legacy case owner changed", err)
	}
}

func TestWindowsSignInRequiresAccountBinding(t *testing.T) {
	b := &testBroker{}
	c, err := fromWindows(b, "tester", "00000000-0000-0000-0000-000000000001", "organizations", "app", false)
	if c != nil || err == nil || !b.closed {
		t.Fatal("unidentified account accepted")
	}
}

func TestSharedRegistrationKeepsOrganizationsSeparate(t *testing.T) {
	const app = "aaaa1111-1111-1111-1111-111111111111"
	const one = "bbbb2222-2222-2222-2222-222222222222"
	const two = "cccc3333-3333-3333-3333-333333333333"
	b := &testBroker{binding: strings.Repeat("A", 64)}
	c, err := fromWindows(b, "analyst", one, "organizations", app, false)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	identity, ok := c.DailyIdentity()
	if !ok || identity.Tenant != one || identity.App != app {
		t.Fatal("schedule must retain the resolved directory and publisher client")
	}
	db := workspace(t)
	db.Info.Tenant, db.Work.OwnerBinding = one, c.caseOwner()
	// Even a matching account reference cannot authorize a different directory.
	other := &Client{Tenant: two, app: app, native: b}
	if c.CheckCase(db) != nil || other.CheckCase(db) == nil {
		t.Fatal("Windows case crossed a directory boundary")
	}
	browser := &Client{Tenant: one, app: app, account: "analyst"}
	db.Work.OwnerBinding = browser.caseOwner()
	browser.Tenant = two
	if browser.CheckCase(db) == nil || browser.caseOwner() == db.Work.OwnerBinding {
		t.Fatal("browser case crossed a directory boundary")
	}
	for _, wrong := range []string{"", "organizations", "common"} {
		bad := &testBroker{binding: b.binding}
		if _, err := fromWindows(bad, "analyst", wrong, "organizations", app, false); err == nil || !bad.closed {
			t.Fatal("accepted an unresolved directory")
		}
	}
}
