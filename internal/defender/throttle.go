package defender

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
	"timeline-downloader/internal/timeline"
)

// The desktop serializes operations on a client. Keep the rate limit across
// Check sources, collection and Retry gaps, even if the user cancels a wait.
type huntingPace struct {
	next, holdUntil time.Time
	slowdown        int
}

type rateLimit struct{ retryAfter string }

func (r *rateLimit) Error() string { return errThrottled.Error() }
func (r *rateLimit) Unwrap() error { return errThrottled }

func retryTime(header string, now time.Time, attempt int) time.Time {
	header = strings.TrimSpace(header)
	if n, err := strconv.ParseUint(header, 10, 32); err == nil && n > 0 {
		return now.Add(time.Duration(n) * time.Second)
	}
	if until, err := http.ParseTime(header); err == nil && until.After(now) {
		return until
	}
	return now.Add((30 * time.Second) << min(attempt, 7))
}

// Keep long rate-limit waits visible and cancellable, and bound a run even
// if the service keeps asking us to retry. This is a client policy, not a
// claim about the quota available to an organization.
const maxHuntingWait = 65 * time.Minute
const maxHuntingRetries = 7

type huntingSession struct {
	history           *graphHistory
	schema            *[]timeline.ExpertColumn
	client            *Client
	notify            timeline.Progress
	name              string
	done, total, rows int
	waited            time.Duration
}

func (h *huntingSession) progress(name string, done, total, rows int) {
	h.name, h.done, h.total, h.rows = name, done, total, rows
	h.notify(name, done, total, rows)
}

func waitUntil(ctx context.Context, when time.Time) error {
	if delay := time.Until(when); delay > 0 {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
		}
	}
	return ctx.Err()
}

func (h *huntingSession) Query(ctx context.Context, q string, from, to time.Time) ([][]byte, error) {
	// Let the Azure SDK handle transient network and server errors. Handle
	// 429 here only, so the SDK never spends a second, invisible retry budget.
	options := retryOptions()
	options.StatusCodes = []int{408, 500, 502, 503, 504}
	ctx = policy.WithRetryOptions(ctx, options)
	pace := &h.client.pace
	for attempt := 0; ; attempt++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if delay := time.Until(pace.holdUntil); delay > 0 || attempt > maxHuntingRetries {
			when := pace.holdUntil.UTC().Format("Jan 2 15:04:05 UTC")
			if durable(ctx) || attempt > maxHuntingRetries || delay > maxHuntingWait-h.waited {
				return nil, fmt.Errorf("%w · Retry no earlier than %s", errThrottled, when)
			}
			h.waited += delay
			h.notify("Microsoft Graph rate limit · automatic retry at "+when+" · "+h.name, h.done, h.total, h.rows)
			if err := waitUntil(ctx, pace.holdUntil); err != nil {
				return nil, err
			}
			h.notify(h.name, h.done, h.total, h.rows)
		}
		// Space queued calls even after a slow response or a long review.
		// An idle desktop must not accumulate a burst of request credits.
		if err := waitUntil(ctx, pace.next); err != nil {
			return nil, err
		}
		if floor := time.Now().Add(-8 * time.Second); pace.next.Before(floor) {
			pace.next = floor
		}
		if durable(ctx) && pace.next.Before(time.Now()) {
			pace.next = time.Now()
		}
		pace.next = pace.next.Add(time.Duration(2+pace.slowdown) * time.Second)
		rows, err := h.client.querySchema(ctx, q, from, to, h.schema)
		var limited *rateLimit
		if !errors.As(err, &limited) {
			if err == nil && pace.slowdown > 0 {
				pace.slowdown--
			}
			return rows, err
		}
		backoff := attempt
		if durable(ctx) {
			backoff = max(attempt, retries(ctx))
			pace.slowdown = min(28, 4+pace.slowdown*2)
		}
		pace.holdUntil = retryTime(limited.retryAfter, time.Now(), backoff)
		// Resume at a steady pace after throttling, without a new burst.
		pace.next = pace.holdUntil
	}
}
