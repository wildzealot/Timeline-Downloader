// Package defender collects only authorized, explicitly scoped event records
// through Microsoft Graph. The webview never handles sign-in credentials.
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
	"timeline-downloader/internal/access"
	"timeline-downloader/internal/timeline"
	"timeline-downloader/internal/winlogin"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/runtime"
	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"
)

var guid = regexp.MustCompile("(?i)^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$")

const endpoint = "https://graph.microsoft.com/v1.0/security/runHuntingQuery"
const scope = "https://graph.microsoft.com/ThreatHunting.Read.All"

type Client struct {
	pipe         runtime.Pipeline
	User, Tenant string
	Details      bool
	cred         *azidentity.InteractiveBrowserCredential
	account, app string
	archive      *workspaceReader
	native       windowsSession
	review       *reviewedPlan
	pace         huntingPace
}

type windowsSession interface {
	policy.Transporter
	Binding() string
	Prepare(context.Context, string, string, string) error
	Close()
}

func (c *Client) Close() {
	if c != nil && c.native != nil {
		c.native.Close()
	}
}

func NativeSignIn(ctx context.Context, tenant, app string, details, choose bool) (*Client, error) {
	if (tenant != "organizations" && !guid.MatchString(tenant)) || !guid.MatchString(app) {
		return nil, errors.New("enter an approved Microsoft Entra desktop application and directory")
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	session, user, tid, err := winlogin.Connect(ctx, tenant, app, details, choose)
	if err != nil {
		return nil, identityIssue(access.Login(access.Windows, details), err, false)
	}
	return fromWindows(session, user, tid, tenant, app, details)
}

// DailyIdentity contains public registration identifiers and an account
// fingerprint. Only the Windows broker can authorize subsequent requests.
type DailyIdentity struct{ Tenant, App, Binding string }

func (c *Client) DailyIdentity() (DailyIdentity, bool) {
	if c == nil || c.native == nil {
		return DailyIdentity{}, false
	}
	binding := c.native.Binding()
	if len(binding) != 64 {
		return DailyIdentity{}, false
	}
	return DailyIdentity{c.Tenant, c.app, binding}, true
}

func ConnectDaily(ctx context.Context, identity DailyIdentity, details bool) (*Client, error) {
	if !guid.MatchString(identity.Tenant) || !guid.MatchString(identity.App) || len(identity.Binding) != 64 {
		return nil, winlogin.ErrAccount
	}
	session, user, tid, err := winlogin.ConnectDaily(ctx, identity.Tenant, identity.App, identity.Binding, details)
	if err != nil {
		return nil, identityIssue(access.Login(access.Windows, details), err, false)
	}
	return fromWindows(session, user, tid, identity.Tenant, identity.App, details)
}

func fromWindows(s windowsSession, user, tid, tenant, app string, details bool) (*Client, error) {
	if len(s.Binding()) != 64 || !guid.MatchString(tid) || (tenant != "organizations" && !strings.EqualFold(tenant, tid)) {
		s.Close()
		return nil, access.New(access.Login(access.Windows, details), access.Mismatch, nil)
	}
	if user == "" {
		user = "Connected work account"
	}
	p := runtime.NewPipeline("timeline-downloader", "v"+timeline.ApplicationVersion, runtime.PipelineOptions{}, &policy.ClientOptions{
		Transport: s, Retry: retryOptions(),
	})
	return &Client{pipe: p, native: s, User: user, Tenant: tid, app: app, Details: details}, nil
}
func retryOptions() policy.RetryOptions {
	return policy.RetryOptions{MaxRetries: 3, RetryDelay: 2 * time.Second, MaxRetryDelay: 2 * time.Minute, TryTimeout: 4 * time.Minute}
}
func Connect(ctx context.Context, tenant, app string) (*Client, error) {
	return SignIn(ctx, tenant, app, false)
}
func SignIn(ctx context.Context, tenant, app string, details bool) (*Client, error) {
	if (tenant != "organizations" && !guid.MatchString(tenant)) || !guid.MatchString(app) {
		return nil, errors.New("enter both IDs from your Microsoft Entra app registration")
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	cred, err := azidentity.NewInteractiveBrowserCredential(&azidentity.InteractiveBrowserCredentialOptions{
		TenantID: tenant, ClientID: app, DisableAutomaticAuthentication: true,
	})
	if err != nil {
		return nil, errors.New("could not start Microsoft sign-in. Check your tenant and app registration")
	}
	scopes := []string{scope}
	if details {
		scopes = append(scopes, "https://graph.microsoft.com/SecurityAlert.Read.All", "https://graph.microsoft.com/SecurityIncident.Read.All")
	}
	record, err := cred.Authenticate(ctx, &policy.TokenRequestOptions{Scopes: scopes})
	if ctx.Err() != nil {
		return nil, errors.New("sign-in canceled or timed out")
	}
	if err != nil {
		return nil, identityIssue(access.Login(access.Browser, details), err, true)
	}
	if record.HomeAccountID == "" || !guid.MatchString(record.TenantID) || (tenant != "organizations" && !strings.EqualFold(record.TenantID, tenant)) {
		return nil, access.New(access.Login(access.Browser, details), access.Mismatch, nil)
	}
	user := record.Username
	if user == "" {
		user = "Work or school account"
	}
	return &Client{pipe: pipeline(cred, scopes), User: user, Tenant: record.TenantID, cred: cred, app: app, account: record.HomeAccountID, Details: details}, nil
}
func pipeline(cred azcore.TokenCredential, scopes []string) runtime.Pipeline {
	return runtime.NewPipeline("timeline-downloader", "v"+timeline.ApplicationVersion, runtime.PipelineOptions{
		PerRetry: []policy.Policy{runtime.NewBearerTokenPolicy(cred, scopes, nil)},
	}, &policy.ClientOptions{
		Transport: &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		Retry:     retryOptions(),
	})
}

var errDateRange = errors.New("Graph rejected this date range. Check the available history for this table")
var errLimit = errors.New("response exceeded the service limit")
var errTableAccess = errors.New("access denied (403). Check your hunting permissions and table access")
var errAccess = errors.New("access denied or expired. Check delegated permissions, Defender roles and licensing, then reconnect")
var errThrottled = errors.New("Microsoft Graph is throttling requests. Wait for the service retry time")

func authIssue(err error) bool {
	return errors.Is(err, winlogin.ErrAuth) || errors.Is(err, winlogin.ErrEnded)
}
func (c *Client) Query(ctx context.Context, kql string, from, to time.Time) ([][]byte, error) {
	return c.querySchema(ctx, kql, from, to, nil)
}

func (c *Client) querySchema(ctx context.Context, kql string, from, to time.Time, schema *[]timeline.ExpertColumn) ([][]byte, error) {
	req, err := runtime.NewRequest(ctx, http.MethodPost, endpoint)
	if err != nil {
		return nil, err
	}
	err = runtime.MarshalAsJSON(req, map[string]string{"Query": kql, "Timespan": iso(from) + "/" + iso(to)})
	if err != nil {
		return nil, err
	}
	response, err := c.pipe.Do(req)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, serviceIssue(access.Hunting, err, "could not reach Microsoft Graph after retries. Check your connection or sign in again")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		switch response.StatusCode {
		case 401, 403:
			return nil, denied(access.Hunting, response.StatusCode)
		case 413, 504:
			return nil, errLimit
		case 429:
			return nil, &rateLimit{retryAfter: response.Header.Get("Retry-After")}
		case 408, 500, 502, 503:
			return nil, temporaryHTTP(ctx, response, fmt.Sprintf("Microsoft Graph returned HTTP %d", response.StatusCode))
		case 400:
			var body struct{ Error struct{ Message string } }
			_ = json.NewDecoder(response.Body).Decode(&body)
			msg := strings.ToLower(body.Error.Message)
			if strings.Contains(msg, "result") && (strings.Contains(msg, "exceed") || strings.Contains(msg, "too large") || strings.Contains(msg, "truncat")) {
				return nil, errLimit
			}
			if strings.Contains(msg, "retention") || strings.Contains(msg, "time range") || strings.Contains(msg, "date range") || strings.Contains(msg, "timespan") {
				return nil, errDateRange
			}
			return nil, errors.New("query rejected (400). Check table availability, licensing and date range")
		}
		return nil, fmt.Errorf("Microsoft Graph returned HTTP %d", response.StatusCode)
	}
	return decodeGraph(response, schema)
}

func decode(resp *http.Response) ([][]byte, error) {
	return decodeGraph(resp, nil)
}
func decodeGraph(resp *http.Response, schema *[]timeline.ExpertColumn) ([][]byte, error) {
	var body struct {
		Schema  []timeline.ExpertColumn
		Results []json.RawMessage
		Error   *json.RawMessage
		Next    string `json:"@odata.nextLink"`
		Partial bool   `json:"isPartial"`
	}
	if err := decodeResponse(json.NewDecoder(resp.Body), &body, "incomplete Microsoft Graph response"); err != nil {
		return nil, err
	}
	if body.Results == nil || body.Error != nil {
		return nil, errors.New("incomplete Microsoft Graph response")
	}
	if body.Next != "" || body.Partial {
		return nil, errLimit
	}
	if schema != nil {
		if len(body.Schema) == 0 {
			return nil, errors.New("Graph did not return a result schema. The last completed query was kept")
		}
		*schema = body.Schema
	}
	rows := make([][]byte, len(body.Results))
	for i, r := range body.Results {
		rows[i] = r
	}
	return rows, nil
}
