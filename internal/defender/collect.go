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
	CanQueue bool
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
	// A restarted caller may only have the original request. Preserve the
	// exact provider boundary used to plan the first pass.
	var saved Scope
	if json.Unmarshal(store.Work.Request, &saved) == nil && s.Boundary == 0 && saved.Boundary != 0 {
		boundary := saved.Boundary
		saved.Boundary = 0
		if fingerprint(saved) == fingerprint(s) {
			s.Boundary = boundary
		}
	}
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
	r := &store.Work.Recovery
	if durable(ctx) {
		c.RestorePace(*r)
		ctx = context.WithValue(ctx, queueKey{}, queueOptions{automatic(ctx), r.Failures})
		r.Reconnect = false
	}
	var archive Reader
	if (review == nil || review.useArchive) && (!automatic(ctx) || needsArchive(s, p, store)) {
		archive, err = c.prepare(ctx, s, p)
		if err != nil {
			return err
		}
	}
	if !resuming {
		store.Work.OwnerBinding = c.caseOwner()
	}
	previous := store.Info.Comparison
	store.Info.Comparison = nil
	store.Info.Tenant, store.Info.Workspace = c.Tenant, s.Workspace
	s.Boundary = p.Boundary
	if durable(ctx) {
		// A fresh collection, explicit retry or extension must earn its own
		// result. Only an automatic continuation can reuse matching days.
		if automatic(ctx) && previous != nil && previous.Automatic && fingerprint(saved) == fingerprint(s) {
			store.Info.Comparison = previous
		} else {
			store.Info.Comparison = newCheck(s)
		}
		store.Info.Recheck = nil
	}
	store.Work.Request, _ = json.Marshal(s)
	if review != nil {
		store.Work.SourceMatches = review.matches
	} else if saved.From != s.From || saved.To != s.To {
		store.Work.SourceMatches = 0
	}
	graph := &huntingSession{client: c, notify: progress}
	if durable(ctx) {
		graph.history = &graphHistory{db: store, touched: make(map[int]bool)}
	}
	if err = runAvailable(ctx, s, graph, archive, store, graph.progress, checkpoint, review); err != nil {
		return err
	}
	if durable(ctx) {
		if err = c.finalPass(ctx, store, graph, archive, graph.progress); err != nil {
			return err
		}
		if err = graph.history.finish(ctx); err != nil {
			return err
		}
		r.Slowdown = c.pace.slowdown
		if r.HuntingAt == 0 {
			r.Failures = 0
		}
		if r.ArchiveAt == 0 {
			r.ArchiveFailures = 0
		}
	}
	if s.Alerts && s.Details && r.DetailsAt <= time.Now().UnixMilli() && !r.Reconnect {
		if !c.Details {
			return errors.New("reconnect with Graph alert details enabled")
		}
		if err = c.enrich(ctx, store, progress); err != nil {
			return err
		}
	}
	store.Info.Paused = r.HuntingAt != 0 || r.ArchiveAt != 0 || r.Reconnect
	if durable(ctx) {
		step := "Saving encrypted snapshot and preparing the timeline"
		if at := r.Due(); at > time.Now().UnixMilli() {
			step = "Saving progress · automatic retry from " + time.UnixMilli(at).UTC().Format("Jan 2 15:04:05 UTC")
		} else if store.Info.CountIssue() {
			step = "Saving available evidence · review the completeness report in Coverage"
		}
		progress(step, 0, 0, store.Info.Rows)
	}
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
	var ok, retained []timeline.Source
	// Keep completed work and the boundaries learned before a throttle.
	// Rejoining the outstanding children into their parent wastes the next
	// quota period counting and splitting the same oversized range again.
	cuts := make(map[string][]int64)
	r := &store.Work.Recovery
	now := time.Now().UnixMilli()
	if r.HuntingAt <= now {
		r.HuntingAt = 0
		r.LocalRetry = false
	}
	if r.ArchiveAt <= now {
		r.ArchiveAt = 0
	}
	for _, source := range store.Info.Sources {
		if durable(ctx) && source.Provider == hunting && source.Issue != "" && source.Retryable {
			for _, bound := range []string{source.From, source.To} {
				if t, err := time.Parse(time.RFC3339Nano, bound); err == nil {
					cuts[source.Name] = append(cuts[source.Name], t.UnixMilli())
				}
			}
		}
		if source.Issue == "" {
			ok = append(ok, source)
		} else if automatic(ctx) && !source.Retryable {
			retained = append(retained, source)
		} else if durable(ctx) && source.Retryable && ((source.Provider == hunting && r.HuntingAt > now) || (source.Provider != hunting && r.ArchiveAt > now)) {
			// Waking a different provider must not relabel an earlier failure
			// or count the skipped request as a new attempt.
			retained = append(retained, source)
		}
	}
	for table, times := range cuts {
		slices.Sort(times)
		cuts[table] = slices.Compact(times)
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
	exclude := slices.Clone(ok)
	if review != nil {
		for _, v := range review.gaps {
			if v.Retryable && durable(ctx) && review.policy.HuntingAt > 0 {
				if review.policy.HuntingAt <= now {
					continue
				}
				*r = review.policy
			}
			retained = append(retained, v)
		}
	}
	for _, v := range retained {
		if v.Retryable && durable(ctx) && review != nil && r.HuntingAt == 0 {
			retryWindow(r, v.Provider, errThrottled, c)
		}
		store.AddSource(v)
		if review != nil && v.Provider == hunting && v.Retryable && strings.Contains(v.Issue, errThrottled.Error()) {
			if h, ok := c.(*huntingSession); ok && h.history != nil {
				h.history.held(collectionPhase, v.Name, v.From, v.To, true)
			}
		}
		// Mark this exact interval off limits for the initial pass only.
		// Preserve its issue in the stored case so Retry gaps can fill it.
		v.Issue = ""
		exclude = append(exclude, v)
	}
	if durable(ctx) && checkpoint != nil {
		if err := checkpoint(true); err != nil {
			return err
		}
	}
	done, completed := 0, 0

	type task struct {
		table, provider      string
		window               worker.TimeChunk
		attempts, dateSplits int
	}
	var todo []task
	parts := s.parts(plan.Boundary)
	type segment struct {
		provider string
		w        worker.TimeChunk
	}
	var segments []segment
	for _, part := range parts {
		for _, w := range worker.SplitTimeRange(part.from, part.to, chunk) {
			segments = append(segments, segment{part.provider, w})
		}
	}
	if durable(ctx) {
		// Alternate the oldest at-risk window with the most recent one.
		slices.SortFunc(segments, func(a, b segment) int { return a.w.From.Compare(b.w.From) })
		ordered := make([]segment, 0, len(segments))
		for len(segments) > 0 {
			ordered = append(ordered, segments[0])
			segments = segments[1:]
			if len(segments) > 0 {
				ordered = append(ordered, segments[len(segments)-1])
				segments = segments[:len(segments)-1]
			}
		}
		segments = ordered
	}
	for _, seg := range segments {
		tables := plan.Tables
		if review != nil && seg.provider == hunting {
			tables = slices.Clone(tables)
			slices.SortStableFunc(tables, func(a, b string) int { return cmp.Compare(review.rows[a], review.rows[b]) })
		}
		batches := make([][]task, len(tables))
		for index, table := range tables {
			for _, u := range pending(seg.w, table, seg.provider, exclude) {
				windows := []worker.TimeChunk{u}
				if durable(ctx) && seg.provider == hunting {
					windows = splitAtCuts(u, cuts[table])
					if review != nil && len(windows) == 1 {
						windows = sizedWindows(u, review.sizes[[3]string{table, iso(u.From), iso(u.To)}])
					}
				}
				for _, window := range windows {
					batches[index] = append(batches[index], task{table: table, provider: seg.provider, window: window})
				}
			}
		}
		// Give each table a turn before the next slice of a large table.
		for i := 0; ; i++ {
			before := len(todo)
			for _, batch := range batches {
				if i < len(batch) {
					todo = append(todo, batch[i])
				}
			}
			if len(todo) == before {
				break
			}
		}
	}
	stopped := map[string]error{}
	if r.HuntingAt > now {
		stopped[hunting] = errThrottled
		if r.LocalRetry {
			stopped[hunting] = &temporaryFailure{reason: "waiting for this case's next transfer check"}
		}
	}
	if r.ArchiveAt > now {
		stopped[logs] = errThrottled
		stopped[lake] = errThrottled
	}
	changed := false
	total := len(todo)
	var history *graphHistory
	if h, ok := c.(*huntingSession); ok {
		history = h.history
	}
	if durable(ctx) && (review != nil || total > 0) {
		store.Info.CollectionPasses++
	}
	for len(todo) > 0 {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		item := todo[0]
		todo = todo[1:]
		table, provider, u := item.table, item.provider, item.window
		reader := c
		if provider != hunting {
			reader = archive
		}
		emit := func() {
			step := provider + " · " + table
			if durable(ctx) {
				step = fmt.Sprintf("Collection pass %d · %s · %s UTC", store.Info.CollectionPasses, step, u.From.Format("Jan 2"))
			}
			progress(step, done, total, store.Info.Rows)
		}
		skip := stopped[provider]
		if skip == nil {
			skip = stopped[provider+table]
		}
		if skip != nil {
			if provider == hunting && history != nil && errors.Is(skip, errThrottled) {
				history.held(collectionPhase, table, iso(u.From), iso(u.To), true)
			}
			gap(store, table, u.From, u.To, "Not run · "+skip.Error(), provider)
			store.Info.Sources[len(store.Info.Sources)-1].Retryable = transient(skip) || errors.Is(skip, errAccess)
		} else {
			if reader == nil {
				return errors.New("sign in to the selected archive")
			}
			batch := collector{Reader: reader, store: store, table: table, predicate: s.predicate(table), provider: provider, emit: emit, consecutiveFailures: item.attempts, dateSplits: item.dateSplits}
			if durable(ctx) {
				// A large count yields its place. Each sibling table gets a turn
				// before either of the smaller, disjoint children is queried.
				batch.enqueue = func(a, b time.Time) {
					todo = append(todo, task{table, provider, worker.TimeChunk{From: a, To: b}, batch.consecutiveFailures, batch.dateSplits})
					total++
				}
			}
			deferred := false
			if provider == hunting && history != nil {
				deferred = c.(*huntingSession).client.pace.holdUntil.After(time.Now())
				if !deferred {
					history.attempt(collectionPhase, table, u.From, u.To)
				}
			}
			err = batch.fetch(ctx, u.From, u.To)
			if ctx.Err() != nil {
				return ctx.Err()
			}
			completed += batch.success
			if errors.Is(err, errAccess) || transient(err) {
				stopped[provider] = err
				if durable(ctx) {
					retryWindow(r, provider, err, c)
					if provider == hunting && history != nil && errors.Is(err, errThrottled) {
						history.held(collectionPhase, table, iso(u.From), iso(u.To), deferred)
						progress("Graph rate limit · saving "+table+" and remaining ranges for automatic retry", done, total, store.Info.Rows)
					}
					store.Info.Sources[len(store.Info.Sources)-1].Retryable = true
				}
			}
			if errors.Is(err, errTableAccess) {
				stopped[provider+table] = err
			}
			if durable(ctx) && (errors.Is(err, errCountChanged) || errors.Is(err, invalidSummary)) && r.Mismatches < 3 {
				changed = true
				store.Info.Sources[len(store.Info.Sources)-1].Retryable = true
				at := time.Now().Add(time.Minute << r.Mismatches).UnixMilli()
				if provider == hunting {
					if r.HuntingAt == 0 {
						r.LocalRetry = true
					}
					r.HuntingAt = max(r.HuntingAt, at)
				} else {
					r.ArchiveAt = max(r.ArchiveAt, at)
				}
			}
			if checkpoint != nil && ctx.Err() == nil && (batch.success > 0 || durable(ctx) && err != nil) {
				if saveErr := checkpoint(false); saveErr != nil {
					return saveErr
				}
			}
		}
		done++
	}
	if changed {
		r.Mismatches++
	} else if r.Due() == 0 {
		r.Mismatches = 0
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if completed == 0 && len(ok) == 0 && len(store.Info.Sources) > 0 && !durable(ctx) {
		return fmt.Errorf("no window succeeded. %s · %s", store.Info.Sources[0].Name, store.Info.Sources[0].Issue)
	}
	store.Info.Paused = false
	return nil
}

type collector struct {
	Reader
	enqueue          func(time.Time, time.Time)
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
	return c.fetchCounted(ctx, from, to, nil)
}

// A final check already supplied a count for the exact affected day. Use
// it once, validate the rows and count again after appending. Any smaller
// child window must obtain its own count.
func (c *collector) fetchCounted(ctx context.Context, from, to time.Time, days map[int64]int) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	c.emit()
	base := query(c.table, c.predicate, c.provider, from, to)
	var err error
	var expected int64
	if durable(ctx) {
		if days == nil {
			days, err = readDays(ctx, c.Reader, base, span{c.provider, from, to})
		}
		for _, n := range days {
			expected += int64(min(maxBatch*32, n))
		}
	} else {
		var found [][]byte
		found, err = c.Query(ctx, base+" | summarize Expected=count()", from, to)
		if err == nil {
			expected, err = expectedRows(found)
		}
	}
	var rows [][]byte
	if err == nil {
		switch {
		case expected > maxBatch:
			err = errLimit
		case expected > 0:
			rows, err = c.Query(ctx, base+fmt.Sprintf(" | take %d", maxBatch+1), from, to)
			if err == nil && int64(len(rows)) != expected {
				err = fmt.Errorf("%w (%d expected, %d received)", errCountChanged, expected, len(rows))
				if !durable(ctx) {
					err = fmt.Errorf("%w or %w", errLimit, err)
				}
			} else if err == nil && days != nil {
				err = checkDays(rows, days, c.provider)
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
			if c.enqueue != nil {
				c.enqueue(mid, to)
				return nil
			}
			return c.fetch(ctx, mid, to)
		}
	} else if errors.Is(err, errLimit) && c.consecutiveFailures < 6 && to.Sub(from) >= 2*time.Millisecond {
		if c.enqueue != nil && c.provider == hunting && expected > maxBatch {
			for _, child := range sizedWindows(worker.TimeChunk{From: from, To: to}, int(expected)) {
				c.enqueue(child.From, child.To)
			}
			return nil
		}
		mid = from.Add(to.Sub(from) / 2).Truncate(time.Millisecond)
	}
	if !mid.IsZero() {
		if c.enqueue != nil {
			c.enqueue(from, mid)
			c.enqueue(mid, to)
			return nil
		}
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
