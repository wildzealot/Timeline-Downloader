package defender

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"timeline-downloader/internal/timeline"
	"timeline-downloader/internal/worker"
)

type queueOptions struct {
	automatic bool
	failures  int
}
type queueKey struct{}

// Queued makes service waits durable. Only a user-approved collection or a
// scheduled increment uses this policy. A preflight can never start a download.
func Queued(ctx context.Context, automatic bool) context.Context {
	return context.WithValue(ctx, queueKey{}, queueOptions{automatic: automatic})
}
func durable(ctx context.Context) bool { return ctx.Value(queueKey{}) != nil }
func automatic(ctx context.Context) bool {
	o, _ := ctx.Value(queueKey{}).(queueOptions)
	return o.automatic
}
func retries(ctx context.Context) int {
	o, _ := ctx.Value(queueKey{}).(queueOptions)
	return o.failures
}

type temporaryFailure struct{ reason string }

func (e *temporaryFailure) Error() string { return e.reason }
func transient(err error) bool {
	var temporary *temporaryFailure
	return errors.As(err, &temporary) || errors.Is(err, errThrottled)
}
func deadline(err error, attempt int) int64 {
	var rate *rateLimit
	var header string
	if errors.As(err, &rate) {
		header = rate.retryAfter
	}
	return retryTime(header, time.Now(), attempt).UTC().Add(time.Millisecond - time.Nanosecond).UnixMilli()
}
func (c *Client) RestorePace(r timeline.Recovery) {
	if t := time.UnixMilli(r.HuntingAt); t.After(c.pace.holdUntil) && t.After(time.Now()) {
		c.pace.holdUntil = t
		c.pace.next = t
	}
	c.pace.slowdown = max(c.pace.slowdown, min(28, r.Slowdown))
}
func (c *Client) Owns(binding, tenant string) bool {
	return c != nil && binding != "" && binding == c.caseOwner() && c.Tenant == tenant
}

func retryWindow(r *timeline.Recovery, provider string, err error, graph Reader) bool {
	if errors.Is(err, errAccess) {
		r.Reconnect = true
	}
	if !transient(err) {
		return false
	}
	at := deadline(err, r.Failures)
	if provider == hunting {
		if h, ok := graph.(*huntingSession); ok && errors.Is(err, errThrottled) && h.client.pace.holdUntil.After(time.Now()) {
			at = h.client.pace.holdUntil.Add(time.Millisecond - time.Nanosecond).UnixMilli()
		}
		r.HuntingAt = max(r.HuntingAt, at)
	} else {
		r.ArchiveAt = max(r.ArchiveAt, at)
	}
	return true
}

// Compare each day's count as well as the whole response before committing.
// This uses the existing count round trip, even for high-volume collections.
func checkDays(rows [][]byte, counts map[int64]int, provider string) error {
	for _, raw := range rows {
		var event struct{ Timestamp, TimeGenerated string }
		if json.Unmarshal(raw, &event) != nil {
			return invalidSummary
		}
		stamp := event.Timestamp
		if provider != hunting {
			stamp = event.TimeGenerated
		}
		t, err := time.Parse(time.RFC3339Nano, stamp)
		if err != nil {
			return invalidSummary
		}
		day := t.Unix() / 86400
		counts[day]--
	}
	for _, left := range counts {
		if left != 0 {
			return fmt.Errorf("%w: daily counts changed during collection", errCountChanged)
		}
	}
	return nil
}

var errCountChanged = errors.New("source count mismatch")

// Never prompt for archive consent in the background for an already
// completed archive or a window the operator explicitly left out.
func needsArchive(s Scope, p Plan, db *timeline.Store) bool {
	if s.Archive == "" || p.Boundary <= s.From {
		return false
	}
	covered := []timeline.Source{}
	for _, v := range db.Info.Sources {
		if !v.Retryable {
			v.Issue = ""
			covered = append(covered, v)
		}
	}
	for _, part := range s.parts(p.Boundary) {
		if part.provider == hunting {
			continue
		}
		for _, table := range p.Tables {
			if len(pending(worker.TimeChunk{From: part.from, To: part.to}, table, part.provider, covered)) > 0 {
				return true
			}
		}
	}
	return false
}
