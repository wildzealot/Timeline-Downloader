package defender

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/runtime"
	"timeline-downloader/internal/access"
	"timeline-downloader/internal/timeline"
)

var objectID = regexp.MustCompile("^[a-zA-Z0-9_-][a-zA-Z0-9_.-]{0,511}$")

func PortalURL(kind, id string) (string, error) {
	if !objectID.MatchString(id) || (kind != "alerts" && kind != "incidents") {
		return "", errors.New("invalid Defender reference")
	}
	return "https://security.microsoft.com/" + kind + "/" + id, nil
}

// Follow identifiers only from scoped AlertEvidence results or their Graph
// responses. Never list unrelated alerts or navigate to a URL from evidence.
func (c *Client) get(ctx context.Context, kind, id string) (json.RawMessage, error) {
	if !objectID.MatchString(id) || (kind != "alerts_v2" && kind != "incidents") {
		return nil, errors.New("unsupported identifier")
	}
	if durable(ctx) {
		opts := retryOptions()
		opts.StatusCodes = []int{408, 500, 502, 503, 504}
		ctx = policy.WithRetryOptions(ctx, opts)
	}
	req, err := runtime.NewRequest(ctx, http.MethodGet, "https://graph.microsoft.com/v1.0/security/"+kind+"/"+id)
	if err != nil {
		return nil, err
	}
	action := access.Alert
	if kind == "incidents" {
		action = access.Incident
	}
	res, err := c.pipe.Do(req)
	if err != nil {
		return nil, serviceIssue(action, err, "Graph unavailable")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		if res.StatusCode == 429 {
			return nil, &rateLimit{retryAfter: res.Header.Get("Retry-After")}
		}
		if res.StatusCode == 408 || res.StatusCode >= 500 {
			return nil, temporaryHTTP(ctx, res, "Graph details temporarily unavailable")
		}
		if res.StatusCode == 403 || res.StatusCode == 401 {
			return nil, denied(action, res.StatusCode)
		}
		return nil, fmt.Errorf("Graph %s returned HTTP %d", kind, res.StatusCode)
	}
	const maxDetail = 16 << 20
	b, err := io.ReadAll(io.LimitReader(res.Body, maxDetail+1))
	if err != nil {
		return nil, &temporaryFailure{reason: "Graph detail transfer interrupted"}
	}
	if len(b) > maxDetail {
		return nil, errors.New("Graph detail exceeds the supported size")
	}
	var obj struct{ ID string }
	if err = decodeResponse(json.NewDecoder(bytes.NewReader(b)), &obj, "incomplete Graph detail response"); err != nil {
		return nil, err
	}
	if !strings.EqualFold(obj.ID, id) {
		return nil, errors.New("incomplete or mismatched detail response")
	}
	return b, nil
}
func (c *Client) enrich(ctx context.Context, s *timeline.Store, progress timeline.Progress) error {
	alerts, err := s.Alerts(ctx)
	if err != nil {
		return err
	}
	incidents := map[string]json.RawMessage{}
	for _, d := range s.Work.Enrichment {
		var ref struct{ IncidentID string }
		if d.Incident != nil && json.Unmarshal(d.Alert, &ref) == nil && ref.IncidentID != "" {
			incidents[ref.IncidentID] = d.Incident
		}
	}
	r := &s.Work.Recovery
	r.DetailsAt = 0
	failures := 0
	var stop, incidentDenied error
	for i, a := range alerts {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if d, ok := s.Work.Enrichment[a.ID]; ok && d.Issue == "" {
			continue
		}
		progress("Defender alerts and incidents", i, len(alerts), s.Info.Rows)
		d := s.Work.Enrichment[a.ID]
		d.Issue = ""
		err = stop
		if err == nil && d.Alert == nil {
			d.Alert, err = c.get(ctx, "alerts_v2", a.ID)
		}
		if err == nil {
			var g struct{ IncidentID string }
			_ = json.Unmarshal(d.Alert, &g)
			if g.IncidentID != "" {
				d.Incident = incidents[g.IncidentID]
				if d.Incident == nil {
					err = incidentDenied
					if err == nil {
						d.Incident, err = c.get(ctx, "incidents", g.IncidentID)
					}
					if errors.Is(err, errAccess) {
						incidentDenied = err
					}
					incidents[g.IncidentID] = d.Incident
				}
			}
		}
		if err != nil {
			failures++
			d.Issue = err.Error()
			if transient(err) || (d.Alert == nil && errors.Is(err, errAccess)) {
				stop = err
			}
		}
		s.Work.Enrichment[a.ID] = d
	}
	if durable(ctx) && transient(stop) {
		r.DetailsAt = max(time.Now().UnixMilli()+1, deadline(stop, r.DetailFailures))
		r.DetailFailures = min(7, r.DetailFailures+1)
	} else {
		r.DetailFailures = 0
	}
	if failures > 0 {
		s.Info.Warnings = append(s.Info.Warnings, fmt.Sprintf("%d alerts have incomplete Graph detail. Scoped evidence remains available.", failures))
	}
	return ctx.Err()
}
