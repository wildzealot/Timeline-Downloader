package defender

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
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

type temporaryFailure struct {
	reason string
	until  int64
}

// Preserve a service-directed delay when the SDK returns its final HTTP
// response. The same absolute time must survive the review dialog.
func temporaryHTTP(ctx context.Context, resp *http.Response, reason string) error {
	e := &temporaryFailure{reason: reason}
	if header := strings.TrimSpace(resp.Header.Get("Retry-After")); header != "" {
		e.until = ceilMillis(retryTime(header, time.Now(), retries(ctx)))
	}
	return e
}

func ceilMillis(t time.Time) int64 { return t.Add(time.Millisecond - time.Nanosecond).UnixMilli() }

// Read through EOF. A valid first object followed by a service error or
// another frame is not proof of an empty window. Never surface raw bodies.
func decodeResponse(d *json.Decoder, dest any, issue string) error {
	err := d.Decode(dest)
	if err == nil {
		err = d.Decode(new(json.RawMessage))
		if err == io.EOF {
			return nil
		}
		if err == nil {
			return errors.New(issue)
		}
	}
	var network net.Error
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.As(err, &network) {
		return &temporaryFailure{reason: issue}
	}
	return errors.New(issue)
}

func (e *temporaryFailure) Error() string { return e.reason }
func transient(err error) bool {
	var temporary *temporaryFailure
	return errors.As(err, &temporary) || errors.Is(err, errThrottled)
}
func deadline(err error, attempt int) int64 {
	var temp *temporaryFailure
	if errors.As(err, &temp) && temp.until > 0 {
		return temp.until
	}
	var rate *rateLimit
	var header string
	if errors.As(err, &rate) {
		header = rate.retryAfter
	}
	return ceilMillis(retryTime(header, time.Now(), attempt))
}
func (c *Client) RestorePace(r timeline.Recovery) {
	if r.LocalRetry || r.HuntingAt == 0 {
		return
	}
	if t := time.UnixMilli(r.HuntingAt); t.After(c.pace.holdUntil) && t.After(time.Now()) {
		c.pace.holdUntil = t
		c.pace.next = t
	}
	c.pace.slowdown = max(c.pace.slowdown, min(28, r.Slowdown))
	if c.pace.slowdown > 0 && c.pace.next.Before(time.Now()) {
		c.pace.next = time.Now()
	}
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
	if provider == hunting {
		at := deadline(err, r.Failures)
		var temp *temporaryFailure
		r.LocalRetry = errors.As(err, &temp) && temp.until == 0
		r.Failures = min(7, r.Failures+1)
		if h, ok := graph.(*huntingSession); ok && errors.Is(err, errThrottled) && h.client.pace.holdUntil.After(time.Now()) {
			at = ceilMillis(h.client.pace.holdUntil)
			r.Slowdown = h.client.pace.slowdown
		}
		r.HuntingAt = max(r.HuntingAt, at)
	} else {
		r.ArchiveAt = max(r.ArchiveAt, deadline(err, r.ArchiveFailures))
		r.ArchiveFailures = min(7, r.ArchiveFailures+1)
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
