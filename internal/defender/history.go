package defender

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/runtime"
	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"

	"timeline-downloader/internal/access"
	"timeline-downloader/internal/timeline"
	"timeline-downloader/internal/winlogin"
	"timeline-downloader/internal/worker"
)

const hunting = "Graph hunting"
const logs = "Log Analytics"
const lake = "Sentinel data lake"

var workspaceName = regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9-]{2,61}[a-zA-Z0-9]$")

type span struct {
	provider string
	from, to time.Time
}
type Check struct {
	retryable                                     bool
	Table, Provider, From, To, First, Last, Issue string
	Rows                                          int
}

func (s Scope) cut(now time.Time) int64 {
	if s.Archive == "" && !s.Extended {
		return 0
	}
	if s.Boundary > 0 {
		return s.Boundary
	}
	days := 30
	if s.Archive != "" && s.ArchiveAfter > 0 {
		days = s.ArchiveAfter
	}
	cut := now.Add(-time.Duration(days) * 24 * time.Hour).UnixMilli()
	if cut-s.From < 60000 {
		return s.From
	}
	return cut
}
func (s Scope) parts(cut int64) []span {
	a, b := s.times()
	if cut <= s.From {
		return []span{{hunting, a, b}}
	}
	if s.Archive == "" {
		// Check each native-retention boundary separately. A long-range error
		// must not hide a successful recent count in the review.
		var parts []span
		for _, start := range []int64{cut, cut - 60*24*60*60*1000, s.From} {
			if start >= b.UnixMilli() {
				continue
			}
			m := time.UnixMilli(max(start, s.From)).UTC()
			parts = append(parts, span{hunting, m, b})
			b = m
			if b.Equal(a) {
				break
			}
		}
		return parts
	}
	name := logs
	if s.Archive == "lake" {
		name = lake
	}
	if cut >= s.To {
		return []span{{name, a, b}}
	}
	m := time.UnixMilli(cut).UTC()
	return []span{{hunting, m, b}, {name, a, m}}
}

// Keep the 30-day and 90-day checks disjoint even when a single source
// serves both intervals. A busy recent period can mask missing history.
func (s Scope) checks(p Plan, now time.Time) []span {
	parts := s.parts(p.Boundary)
	if s.Archive == "" || s.ArchiveAfter == 0 {
		return parts
	}
	var out []span
	for _, part := range parts {
		end := part.to
		for _, days := range []int{30, 90} {
			cut := now.AddDate(0, 0, -days).Truncate(time.Millisecond).UTC()
			if cut.Sub(part.from) > time.Minute && end.Sub(cut) > time.Minute {
				out = append(out, span{part.provider, cut, end})
				end = cut
			}
		}
		out = append(out, span{part.provider, part.from, end})
	}
	return out
}

func query(table, predicate, provider string, a, b time.Time) string {
	field := "Timestamp"
	if provider == logs || provider == lake {
		field = "TimeGenerated"
	}
	return fmt.Sprintf("%s | where %s >= datetime(%s) and %s < datetime(%s) | where %s", table, field, iso(a), field, iso(b), predicate)
}

type workspaceReader struct {
	pipe           runtime.Pipeline
	kind, id, name string
}

func (c *Client) prepare(ctx context.Context, s Scope, p Plan) (Reader, error) {
	if s.Details && !c.Details {
		return nil, errors.New("reconnect with Graph alert details enabled. This case requires delegated SecurityAlert.Read.All and SecurityIncident.Read.All in addition to ThreatHunting.Read.All")
	}
	if s.Archive == "" || p.Boundary <= s.From {
		return nil, nil
	}
	if c.archive != nil && c.archive.kind == s.Archive && c.archive.id == s.Workspace && c.archive.name == s.Lake {
		return c.archive, nil
	}
	if c.native != nil {
		if err := c.native.Prepare(ctx, s.Archive, s.Workspace, s.Lake); err != nil {
			return nil, identityIssue(historyAction(s.Archive), err, false)
		}
		c.archive = &workspaceReader{pipe: c.pipe, kind: s.Archive, id: s.Workspace, name: s.Lake}
		return c.archive, nil
	}
	scopes := []string{"https://api.loganalytics.io/Data.Read"}
	if s.Archive == "lake" {
		scopes = []string{"4500ebfb-89b6-4b14-a480-7f749797bfcd/.default"}
	}
	opt := policy.TokenRequestOptions{Scopes: scopes}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	cred := c.cred
	if _, err := cred.GetToken(ctx, opt); err != nil {
		// A second interactive prompt must never switch the Graph account.
		var err error
		cred, err = azidentity.NewInteractiveBrowserCredential(&azidentity.InteractiveBrowserCredentialOptions{TenantID: c.Tenant, ClientID: c.app, DisableAutomaticAuthentication: true})
		if err != nil {
			return nil, errors.New("could not open workspace sign-in")
		}
		rec, err := cred.Authenticate(ctx, &opt)
		if err != nil {
			return nil, identityIssue(historyAction(s.Archive), err, true)
		}
		if !strings.EqualFold(c.Tenant, rec.TenantID) || rec.HomeAccountID != c.account {
			return nil, access.New(historyAction(s.Archive), access.Mismatch, nil)
		}
	}
	c.archive = &workspaceReader{pipe: pipeline(cred, scopes), kind: s.Archive, id: s.Workspace, name: s.Lake}
	return c.archive, nil
}

func (w *workspaceReader) Query(ctx context.Context, kql string, a, b time.Time) ([][]byte, error) {
	if durable(ctx) {
		opts := retryOptions()
		opts.StatusCodes = []int{408, 500, 502, 503, 504}
		ctx = policy.WithRetryOptions(ctx, opts)
	}
	endpoint := "https://api.loganalytics.azure.com/v1/workspaces/" + w.id + "/query"
	body := map[string]any{"query": kql, "timespan": iso(a) + "/" + iso(b)}
	if w.kind == "lake" {
		endpoint = "https://api.securityplatform.microsoft.com/lake/kql/v2/rest/query"
		body = map[string]any{"csl": kql, "db": w.name + "-" + w.id}
	}
	req, err := runtime.NewRequest(ctx, http.MethodPost, endpoint)
	if err != nil {
		return nil, err
	}
	if err = runtime.MarshalAsJSON(req, body); err != nil {
		return nil, err
	}
	res, err := w.pipe.Do(req)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, serviceIssue(historyAction(w.kind), err, "workspace request failed. Check the connection or sign in again")
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case 200:
	case 401, 403:
		return nil, denied(historyAction(w.kind), res.StatusCode)
	case 429:
		return nil, &rateLimit{retryAfter: res.Header.Get("Retry-After")}
	case 408, 500, 502, 503:
		return nil, temporaryHTTP(ctx, res, fmt.Sprintf("workspace returned HTTP %d", res.StatusCode))
	case 413, 504:
		return nil, errLimit
	default:
		return nil, fmt.Errorf("workspace query failed (HTTP %d). Check the table, workspace and retention", res.StatusCode)
	}
	return decodeWorkspace(json.NewDecoder(res.Body), w.kind == "lake")
}

type frame struct {
	Name, FrameType, TableKind      string
	Columns                         []struct{ Name, ColumnName string }
	Rows                            [][]json.RawMessage
	Error                           *json.RawMessage
	HasErrors, Cancelled, IsPartial bool
}

func decodeWorkspace(d *json.Decoder, isLake bool) ([][]byte, error) {
	var table frame
	if isLake {
		var frames []frame
		if err := decodeResponse(d, &frames, "invalid data lake response"); err != nil {
			return nil, err
		}
		end := false
		for _, f := range frames {
			if f.Error != nil || f.HasErrors || f.Cancelled || f.IsPartial {
				return nil, errLimit
			}
			if f.FrameType == "DataSetCompletion" {
				end = true
			}
			if f.TableKind == "PrimaryResult" {
				if table.Rows != nil {
					return nil, errLimit
				}
				table = f
			}
		}
		if !end {
			return nil, errLimit
		}
	} else {
		var resp struct {
			Tables []frame
			Error  *json.RawMessage
		}
		if err := decodeResponse(d, &resp, "invalid workspace response"); err != nil {
			return nil, err
		}
		if resp.Error != nil || len(resp.Tables) != 1 {
			return nil, errLimit
		}
		table = resp.Tables[0]
	}
	if len(table.Columns) == 0 || table.Rows == nil || table.Error != nil || table.IsPartial {
		return nil, errLimit
	}
	rows := make([][]byte, 0, len(table.Rows))
	for _, v := range table.Rows {
		if len(v) != len(table.Columns) {
			return nil, errLimit
		}
		obj := map[string]json.RawMessage{}
		for j, col := range table.Columns {
			name := col.Name
			if name == "" {
				name = col.ColumnName
			}
			if name == "" || obj[name] != nil {
				return nil, errors.New("invalid workspace column")
			}
			obj[name] = v[j]
		}
		raw, err := json.Marshal(obj)
		if err != nil {
			return nil, err
		}
		rows = append(rows, raw)
	}
	return rows, nil
}

func (c *Client) Preflight(ctx context.Context, s Scope, progress timeline.Progress) (Plan, error) {
	c.review = nil
	now := time.Now().UTC()
	// A new check always establishes its own boundary on the collector's clock.
	s.Boundary = 0
	p, err := s.Validate(now)
	if err != nil {
		return p, err
	}
	archive, archiveErr := c.prepare(ctx, s, p)
	if archiveErr != nil && (!errors.Is(archiveErr, errAccess) || errors.Is(archiveErr, winlogin.ErrAccount)) {
		return p, archiveErr
	}
	parts := s.checks(p, now)
	graph := &huntingSession{client: c, notify: progress}
	done := 0
	// Multiple history bands can share one provider. Do not send a fresh
	// set of requests after throttling or loss of that session.
	stopped := map[string]error{}
	for _, part := range parts {
		var r Reader = graph
		stop := stopped[part.provider]
		if part.provider != hunting {
			r = archive
			if archiveErr != nil {
				stop = archiveErr
			}
		}
		for _, t := range p.Tables {
			if ctx.Err() != nil {
				return p, ctx.Err()
			}
			graph.progress(t, done, len(p.Tables)*len(parts), 0)
			done++
			// Only split explicit Graph date errors. Never multiply requests
			// on permission denials, throttling, workspace errors or zeros.
			budget := maxProbeSplits
			checked := probe(ctx, r, s, t, part, &stop, &budget)
			p.Checks = append(p.Checks, groupDateGaps(checked)...)
		}
		stopped[part.provider] = stop
	}
	if err := ctx.Err(); err != nil {
		return p, err
	}
	s.Boundary = p.Boundary
	for _, check := range p.Checks {
		if durable(ctx) && check.retryable && check.Provider == hunting {
			p.CanQueue = true
		}
	}
	c.review = rememberPlan(s, p)
	if p.CanQueue {
		retryWindow(&c.review.policy, hunting, stopped[hunting], graph)
	}
	return p, nil
}

// Subtract committed, verified child windows from the original request.
// Failed and unattempted intervals remain eligible for a retry.
func pending(w worker.TimeChunk, table, provider string, ok []timeline.Source) []worker.TimeChunk {
	parts := []worker.TimeChunk{w}
	for _, v := range ok {
		if v.Supplement || v.Name != table || v.Provider != provider || v.Issue != "" {
			continue
		}
		a, e1 := time.Parse(time.RFC3339Nano, v.From)
		b, e2 := time.Parse(time.RFC3339Nano, v.To)
		if e1 != nil || e2 != nil || !a.Before(b) {
			continue
		}
		var left []worker.TimeChunk
		for _, p := range parts {
			if !a.Before(p.To) || !p.From.Before(b) {
				left = append(left, p)
				continue
			}
			if p.From.Before(a) {
				left = append(left, worker.TimeChunk{From: p.From, To: a})
			}
			if p.To.After(b) {
				left = append(left, worker.TimeChunk{From: b, To: p.To})
			}
		}
		parts = left
	}
	return parts
}
