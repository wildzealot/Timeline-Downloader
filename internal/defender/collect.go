package defender

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"timeline-downloader/internal/timeline"
	"timeline-downloader/internal/worker"
)

type Scope struct {
	Devices, Accounts         []string
	From, To, Boundary        int64
	Archive, Workspace, Lake  string
	ArchiveAfter              int
	Alerts, Details, Extended bool
	Tables                    []string
}
type Plan struct {
	Tables   []string
	Windows  int
	Checks   []Check
	Boundary int64
}
type Reader interface {
	Query(context.Context, string, time.Time, time.Time) ([][]byte, error)
}

var devices = []string{"DeviceProcessEvents", "DeviceNetworkEvents", "DeviceFileEvents", "DeviceLogonEvents", "DeviceRegistryEvents", "DeviceImageLoadEvents", "DeviceEvents"}
var accounts = []string{"IdentityLogonEvents", "IdentityDirectoryEvents", "IdentityQueryEvents", "EntraIdSignInEvents", "CloudAppEvents"}
var deviceName = regexp.MustCompile("^[a-zA-Z0-9_][a-zA-Z0-9._-]{0,252}$")
var username = regexp.MustCompile("^[a-zA-Z0-9_.+#~-]{1,128}@[a-zA-Z0-9.-]{1,253}$")
var deviceID = regexp.MustCompile("(?i)^[a-f0-9]{40}$")

func ValidDevice(name string) bool {
	return deviceName.MatchString(name) && !strings.Contains(name, "..") && !strings.HasSuffix(name, ".")
}

const chunk = 7 * 24 * time.Hour
const maxBatch = 5000

func iso(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }
func (s Scope) times() (time.Time, time.Time) {
	return time.UnixMilli(s.From).UTC(), time.UnixMilli(s.To).UTC()
}

func (s Scope) Validate(now time.Time) (Plan, error) {
	var plan Plan
	n := len(s.Devices) + len(s.Accounts)
	if n < 1 || n > 100 {
		return plan, errors.New("choose 1 to 100 devices or accounts")
	}
	for _, d := range s.Devices {
		if !ValidDevice(d) {
			return plan, errors.New("enter device names, full DNS names or Defender device IDs without wildcards")
		}
	}
	for _, u := range s.Accounts {
		if !username.MatchString(u) && !guid.MatchString(u) {
			return plan, errors.New("use a user principal name such as alex@example.com or an Entra object ID")
		}
	}
	from, to := s.times()
	if !from.Before(to) || to.After(now) || to.Sub(from) > 180*24*time.Hour || from.Before(now.Add(-181*24*time.Hour)) {
		return plan, errors.New("select a start before the end within the past 180 days, in UTC")
	}
	if len(s.Devices) > 0 {
		plan.Tables = append(plan.Tables, devices...)
	}
	if len(s.Accounts) > 0 {
		plan.Tables = append(plan.Tables, accounts...)
	}
	if s.ArchiveAfter < 0 || s.ArchiveAfter > 179 {
		return plan, errors.New("choose a history boundary between 1 and 179 days")
	}
	if s.Archive != "" {
		if (s.Archive != "logs" && s.Archive != "lake") || !guid.MatchString(s.Workspace) {
			return plan, errors.New("choose an archive and enter the workspace ID")
		}
		if s.Archive == "lake" && !workspaceName.MatchString(s.Lake) {
			return plan, errors.New("enter a valid Sentinel workspace name")
		}
	} else if !s.Extended && from.Before(now.Add(-90*24*time.Hour-time.Minute)) {
		return plan, errors.New("select a Sentinel history source for dates beyond 90 days")
	}
	if len(s.Tables) > 0 {
		var chosen []string
		for _, t := range s.Tables {
			if !slices.Contains(plan.Tables, t) || slices.Contains(chosen, t) {
				return plan, errors.New("invalid table selection")
			}
			chosen = append(chosen, t)
		}
		plan.Tables = chosen
	}
	if s.Alerts {
		plan.Tables = append(plan.Tables, "AlertEvidence")
	}
	plan.Boundary = s.cut(now)
	for _, part := range s.parts(plan.Boundary) {
		plan.Windows += len(plan.Tables) * len(worker.SplitTimeRange(part.from, part.to, chunk))
	}
	return plan, nil
}

// Only called after validation. Table and field names come from this package,
// and user input is restricted to identifiers without query metacharacters.
func (s Scope) predicate(table string) string {
	var parts []string
	if strings.HasPrefix(table, "Device") || table == "AlertEvidence" {
		for _, d := range s.Devices {
			field := "DeviceName"
			if deviceID.MatchString(d) {
				field = "DeviceId"
			} else if !strings.Contains(d, ".") {
				field = "tostring(split(DeviceName, '.')[0])"
			}
			parts = append(parts, field+" =~ '"+d+"'")
		}
	}
	if !strings.HasPrefix(table, "Device") {
		for _, u := range s.Accounts {
			field := "AccountUpn"
			if guid.MatchString(u) {
				field = "AccountObjectId"
			} else if table == "CloudAppEvents" {
				field = "AccountId"
			}
			parts = append(parts, field+" =~ '"+u+"'")
			if table == "IdentityDirectoryEvents" || table == "IdentityQueryEvents" {
				parts = append(parts, "tostring(column_ifexists('Target"+field+"', '')) =~ '"+u+"'")
			}
		}
	}
	return strings.Join(parts, " or ")
}

func (s Scope) validateRun(store *timeline.Store) (Plan, error) {
	var saved Scope
	if len(store.Work.Request) > 0 && json.Unmarshal(store.Work.Request, &saved) == nil && s.From == saved.From && s.To == saved.To && s.To <= time.Now().UnixMilli() {
		return s.Validate(time.UnixMilli(s.To))
	}
	return s.Validate(time.Now())
}
func Collect(ctx context.Context, s Scope, c Reader, store *timeline.Store, progress timeline.Progress) error {
	return run(ctx, s, c, nil, store, progress, nil)
}
func (c *Client) Download(ctx context.Context, s Scope, store *timeline.Store, progress timeline.Progress, checkpoint func(bool) error) error {
	return c.download(ctx, s, store, progress, checkpoint, nil)
}
func (c *Client) download(ctx context.Context, s Scope, store *timeline.Store, progress timeline.Progress, checkpoint func(bool) error, review *reviewedPlan) error {
	p, err := s.validateRun(store)
	if err != nil {
		return err
	}
	resuming := len(store.Work.Request) != 0 || store.Info.Tenant != "" || store.Work.OwnerBinding != ""
	if resuming {
		if err := c.CheckCase(store); err != nil {
			return err
		}
	}
	var archive Reader
	if review == nil || review.useArchive {
		archive, err = c.prepare(ctx, s, p)
		if err != nil {
			return err
		}
	}
	if !resuming {
		store.Work.OwnerBinding = c.caseOwner()
	}
	store.Info.Comparison = nil
	store.Info.Tenant, store.Info.Workspace = c.Tenant, s.Workspace
	s.Boundary = p.Boundary
	store.Work.Request, _ = json.Marshal(s)
	graph := &huntingSession{client: c, notify: progress}
	if err = runAvailable(ctx, s, graph, archive, store, graph.progress, checkpoint, review); err != nil {
		return err
	}
	if s.Alerts && s.Details {
		if err = c.enrich(ctx, store, progress); err != nil {
			return err
		}
	}
	store.Info.Paused = false
	return checkpoint(true)
}
func run(ctx context.Context, s Scope, c, archive Reader, store *timeline.Store, progress timeline.Progress, checkpoint func(bool) error) error {
	return runAvailable(ctx, s, c, archive, store, progress, checkpoint, nil)
}
func runAvailable(ctx context.Context, s Scope, c, archive Reader, store *timeline.Store, progress timeline.Progress, checkpoint func(bool) error, review *reviewedPlan) error {
	plan, err := s.validateRun(store)
	if err != nil {
		return err
	}
	var targets []string
	if len(s.Devices) > 0 {
		targets = append(targets, "Devices · "+strings.Join(s.Devices, ", "))
	}
	if len(s.Accounts) > 0 {
		targets = append(targets, "Accounts · "+strings.Join(s.Accounts, ", "))
	}
	store.Info.Scope = strings.Join(targets, " / ")
	var ok []timeline.Source
	for _, source := range store.Info.Sources {
		if source.Issue == "" {
			ok = append(ok, source)
		}
	}
	if len(ok) == 0 {
		store.Info.Unmatched = append(append([]string{}, s.Devices...), s.Accounts...)
	}
	store.Info.Sources = append([]timeline.Source{}, ok...)
	store.Info.Issues = 0
	if store.Info.Start == 0 || s.From < store.Info.Start {
		store.Info.Start = s.From
	}
	store.Info.End = s.To
	store.Info.Paused = true
	store.Info.Warnings = []string{"Counts reflect accessible records only. An empty window cannot establish historical retention or sensor coverage."}
	if store.Info.Start < time.Now().Add(-30*24*time.Hour-time.Minute).UnixMilli() {
		store.Info.Warnings = append(store.Info.Warnings, "History beyond 30 days depends on prior retention and table access. Check the first and last observed records for each source.")
	}
	exclude := ok
	if review != nil {
		for _, v := range review.gaps {
			store.AddSource(v)
			// Mark this exact interval off limits for the initial pass only.
			// Preserve its issue in the stored case so Retry gaps can fill it.
			v.Issue = ""
			exclude = append(exclude, v)
		}
	}
	done, completed := 0, 0
	stoppedByProvider := map[string]error{}
	for _, part := range s.parts(plan.Boundary) {
		r := c
		if part.provider != hunting {
			r = archive
		}
		stopped := stoppedByProvider[part.provider]
		windows := worker.SplitTimeRange(part.from, part.to, chunk)
		tables := plan.Tables
		if review != nil && part.provider == hunting {
			// Finish smaller sources before a high-volume table can consume
			// the request budget. Never trust preflight counts as evidence.
			tables = slices.Clone(tables)
			slices.SortStableFunc(tables, func(a, b string) int {
				return cmp.Compare(review.rows[a], review.rows[b])
			})
		}
		for _, table := range tables {
			var blocked error
			for _, w := range windows {
				for _, u := range pending(w, table, part.provider, exclude) {
					if r == nil {
						return errors.New("sign in to the selected archive")
					}
					if ctx.Err() != nil {
						return ctx.Err()
					}
					emit := func() { progress(part.provider+" · "+table, done, plan.Windows, store.Info.Rows) }
					emit()
					skipped := stopped
					if skipped == nil {
						skipped = blocked
					}
					if skipped != nil {
						gap(store, table, u.From, u.To, "Not run · "+skipped.Error(), part.provider)
					} else {
						batch := collector{Reader: r, store: store, table: table, predicate: s.predicate(table), provider: part.provider, emit: emit}
						err = batch.fetch(ctx, u.From, u.To)
						completed += batch.success
						if errors.Is(err, errAccess) || errors.Is(err, errThrottled) {
							stopped = err
						}
						if errors.Is(err, errTableAccess) {
							blocked = err
						}
						if checkpoint != nil && batch.success > 0 && ctx.Err() == nil {
							if err = checkpoint(false); err != nil {
								return err
							}
						}
					}
				}
				done++
			}
		}
		stoppedByProvider[part.provider] = stopped
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if completed == 0 && len(ok) == 0 && len(store.Info.Sources) > 0 {
		return fmt.Errorf("no window succeeded. %s · %s", store.Info.Sources[0].Name, store.Info.Sources[0].Issue)
	}
	store.Info.Paused = false
	return nil
}

type collector struct {
	Reader
	store            *timeline.Store
	table, predicate string
	emit             func()
	success          int
	provider         string
	// Bound retries when even the count requests cannot return results.
	consecutiveFailures int
	dateSplits          int
}

func gap(store *timeline.Store, table string, from, to time.Time, issue, provider string) {
	store.AddSource(timeline.Source{Name: table, Provider: provider, From: iso(from), To: iso(to), Issue: issue})
}

// Count first, then fetch. Never commit a truncated response or retain a partial
// parent window when retrying its two disjoint children.
func (c *collector) fetch(ctx context.Context, from, to time.Time) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	c.emit()
	base := query(c.table, c.predicate, c.provider, from, to)
	found, err := c.Query(ctx, base+" | summarize Expected=count()", from, to)
	var expected int64
	if err == nil {
		expected, err = expectedRows(found)
	}
	var rows [][]byte
	if err == nil {
		switch {
		case expected > maxBatch:
			err = errLimit
		case expected > 0:
			rows, err = c.Query(ctx, base+fmt.Sprintf(" | take %d", maxBatch+1), from, to)
			if err == nil && int64(len(rows)) != expected {
				err = fmt.Errorf("%w or count changed (%d expected, %d received)", errLimit, expected, len(rows))
			}
		}
	}
	// A genuine oversize count can require many subdivisions. Only charge
	// failures that have no usable count or whose returned rows disagree.
	if errors.Is(err, errLimit) && expected <= maxBatch {
		c.consecutiveFailures++
	}
	var mid time.Time
	if c.provider == hunting && errors.Is(err, errDateRange) && c.dateSplits < maxProbeSplits {
		c.dateSplits++
		var expired bool
		mid, expired, err = splitRejectedDates(ctx, c.Reader, c.table, c.predicate, from, to)
		if expired {
			gap(c.store, c.table, from, mid, errDateRange.Error(), c.provider)
			return c.fetch(ctx, mid, to)
		}
	} else if errors.Is(err, errLimit) && c.consecutiveFailures < 6 && to.Sub(from) >= 2*time.Millisecond {
		mid = from.Add(to.Sub(from) / 2).Truncate(time.Millisecond)
	}
	if !mid.IsZero() {
		left := c.fetch(ctx, from, mid)
		if stopReading(left) || ctx.Err() != nil {
			gap(c.store, c.table, mid, to, "Not run · previous request interrupted", c.provider)
			return left
		}
		if right := c.fetch(ctx, mid, to); right != nil {
			return right
		}
		return left
	}
	if err == nil {
		err = c.store.AddWindow(ctx, from, to, c.table, rows)
	}
	if err != nil {
		gap(c.store, c.table, from, to, err.Error(), c.provider)
	} else {
		c.store.Info.Sources[len(c.store.Info.Sources)-1].Provider = c.provider
		c.success++
		c.consecutiveFailures = 0
	}
	return err
}
