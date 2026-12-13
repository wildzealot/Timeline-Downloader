package defender

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"timeline-downloader/internal/timeline"
	"timeline-downloader/internal/worker"
)

type Scope struct {
	Devices, Accounts []string
	From, To          int64
}
type Plan struct {
	Tables  []string
	Windows int
}
type Reader interface {
	Query(context.Context, string, time.Time, time.Time) ([][]byte, error)
}

var devices = []string{"DeviceProcessEvents", "DeviceNetworkEvents", "DeviceFileEvents", "DeviceLogonEvents", "DeviceRegistryEvents", "DeviceImageLoadEvents", "DeviceEvents"}
var accounts = []string{"IdentityLogonEvents", "IdentityDirectoryEvents", "IdentityQueryEvents", "EntraIdSignInEvents", "CloudAppEvents"}
var deviceName = regexp.MustCompile("^[a-zA-Z0-9_][a-zA-Z0-9._-]{0,252}$")
var username = regexp.MustCompile("^[a-zA-Z0-9_.+#~-]{1,128}@[a-zA-Z0-9.-]{1,253}$")
var deviceID = regexp.MustCompile("(?i)^[a-f0-9]{40}$")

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
		if !deviceName.MatchString(d) || strings.Contains(d, "..") || strings.HasSuffix(d, ".") {
			return plan, errors.New("enter device names, full DNS names or Defender device IDs without wildcards")
		}
	}
	for _, u := range s.Accounts {
		if !username.MatchString(u) && !guid.MatchString(u) {
			return plan, errors.New("use a user principal name such as alex@example.com or an Entra object ID")
		}
	}
	from, to := s.times()
	if !from.Before(to) || to.After(now) || from.Before(now.Add(-90*24*time.Hour-time.Minute)) {
		return plan, errors.New("select a start before the end within the past 90 days, in UTC")
	}
	if len(s.Devices) > 0 {
		plan.Tables = append(plan.Tables, devices...)
	}
	if len(s.Accounts) > 0 {
		plan.Tables = append(plan.Tables, accounts...)
	}
	plan.Windows = len(plan.Tables) * len(worker.SplitTimeRange(from, to, chunk))
	return plan, nil
}

// Only called after validation. Table and field names come from this package,
// and user input is restricted to identifiers without query metacharacters.
func (s Scope) predicate(table string) string {
	var parts []string
	if strings.HasPrefix(table, "Device") {
		for _, d := range s.Devices {
			field := "DeviceName"
			if deviceID.MatchString(d) {
				field = "DeviceId"
			} else if !strings.Contains(d, ".") {
				field = "tostring(split(DeviceName, '.')[0])"
			}
			parts = append(parts, field+" =~ '"+d+"'")
		}
	} else {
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

func Collect(ctx context.Context, s Scope, c Reader, store *timeline.Store, progress timeline.Progress) error {
	plan, err := s.Validate(time.Now())
	if err != nil {
		return err
	}
	from, to := s.times()
	var targets []string
	if len(s.Devices) > 0 {
		targets = append(targets, "Devices · "+strings.Join(s.Devices, ", "))
	}
	if len(s.Accounts) > 0 {
		targets = append(targets, "Accounts · "+strings.Join(s.Accounts, ", "))
	}
	store.Info.Scope = strings.Join(targets, " / ")
	store.Info.Unmatched = append(append([]string{}, s.Devices...), s.Accounts...)
	store.Info.Start, store.Info.End = s.From, s.To
	windows := worker.SplitTimeRange(from, to, chunk)
	done := 0
	var stopped error
	completed := 0
	for _, table := range plan.Tables {
		var blocked error
		for _, w := range windows {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			emit := func() { progress(table, done, plan.Windows, store.Info.Rows) }
			emit()
			skipped := stopped
			if skipped == nil {
				skipped = blocked
			}
			if skipped != nil {
				gap(store, table, w.From, w.To, "Not run · "+skipped.Error())
			} else {
				run := collector{Reader: c, store: store, table: table, predicate: s.predicate(table), emit: emit}
				err = run.fetch(ctx, w.From, w.To)
				completed += run.success
				if errors.Is(err, errAccess) || errors.Is(err, errThrottled) {
					stopped = err
				}
				if errors.Is(err, errTableAccess) {
					blocked = err
				}
			}
			done++
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if completed == 0 && len(store.Info.Sources) > 0 {
		return fmt.Errorf("no window succeeded. %s · %s", store.Info.Sources[0].Name, store.Info.Sources[0].Issue)
	}
	return nil
}

type collector struct {
	Reader
	store            *timeline.Store
	table, predicate string
	emit             func()
	success          int
	// Bound retries when even the count requests cannot return results.
	consecutiveFailures int
}

func gap(store *timeline.Store, table string, from, to time.Time, issue string) {
	store.AddSource(timeline.Source{Name: table, From: iso(from), To: iso(to), Issue: issue})
}

// Count first, then fetch. Never commit a truncated response or retain a partial
// parent window when retrying its two disjoint children.
func (c *collector) fetch(ctx context.Context, from, to time.Time) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	c.emit()
	base := fmt.Sprintf("%s | where Timestamp >= datetime(%s) and Timestamp < datetime(%s) | where %s", c.table, iso(from), iso(to), c.predicate)
	found, err := c.Query(ctx, base+" | summarize Expected=count()", from, to)
	var count struct{ Expected json.Number }
	var expected int64
	if err == nil {
		if len(found) != 1 || json.Unmarshal(found[0], &count) != nil {
			err = errors.New("missing service count")
		} else {
			expected, err = count.Expected.Int64()
			if err != nil || expected < 0 {
				err = errors.New("invalid service count")
			}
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
				err = fmt.Errorf("%w or count changed (%d expected, %d received)", errLimit, expected, len(rows))
			}
		}
	}
	// A genuine oversize count can require many subdivisions. Only charge
	// failures that have no usable count or whose returned rows disagree.
	if errors.Is(err, errLimit) && expected <= maxBatch {
		c.consecutiveFailures++
	}
	if errors.Is(err, errLimit) && c.consecutiveFailures < 6 && to.Sub(from) >= 2*time.Millisecond {
		mid := from.Add(to.Sub(from) / 2).Truncate(time.Millisecond)
		left := c.fetch(ctx, from, mid)
		if errors.Is(left, errThrottled) || errors.Is(left, errAccess) || ctx.Err() != nil {
			gap(c.store, c.table, mid, to, "Not run · previous request interrupted")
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
		gap(c.store, c.table, from, to, err.Error())
	} else {
		c.success++
		c.consecutiveFailures = 0
	}
	return err
}
