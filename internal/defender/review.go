package defender

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"

	"timeline-downloader/internal/timeline"
)

// Owned by a single signed-in client. The GUI can request a scope but cannot
// designate windows as successful or supply the list of gaps to skip.
type reviewedPlan struct {
	fingerprint           [32]byte
	available, useArchive bool
	canQueue              bool
	policy                timeline.Recovery
	gaps                  []timeline.Source
	rows                  map[string]int
	// Only an exact, successful table interval can size the initial requests.
	// It never replaces a fresh daily count or verifies an event.
	sizes   map[[3]string]int
	matches int
}

func fingerprint(s Scope) [32]byte {
	data, _ := json.Marshal(s)
	return sha256.Sum256(data)
}

func rememberPlan(s Scope, p Plan) *reviewedPlan {
	r := &reviewedPlan{fingerprint: fingerprint(s), rows: make(map[string]int), sizes: make(map[[3]string]int), canQueue: p.CanQueue}
	for _, v := range p.Checks {
		if v.Issue == "" {
			r.matches += v.Rows
			r.available = true
			r.useArchive = r.useArchive || v.Provider != hunting
			if v.Provider == hunting {
				r.rows[v.Table] += v.Rows
				r.sizes[[3]string{v.Table, v.From, v.To}] = v.Rows
			}
		} else {
			r.gaps = append(r.gaps, timeline.Source{Name: v.Table, Provider: v.Provider,
				From: v.From, To: v.To, Retryable: v.retryable, Issue: "Not run · " + v.Issue})
		}
	}
	return r
}

// DownloadReviewed is for a new investigation only. Resumes and later updates
// use Download, which retries unresolved intervals without this exclusion list.
func (c *Client) DownloadReviewed(ctx context.Context, s Scope, store *timeline.Store, progress timeline.Progress, checkpoint func(bool) error) error {
	r := c.review
	c.review = nil
	if r == nil || r.fingerprint != fingerprint(s) || len(store.Work.Request) > 0 {
		return errors.New("the selection or connection changed. Check sources again")
	}
	if !r.available && !(durable(ctx) && r.canQueue) {
		return errors.New("no source responded successfully. Review access and check sources again")
	}
	return c.download(ctx, s, store, progress, checkpoint, r)
}
