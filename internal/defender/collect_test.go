package defender

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/runtime"
	"timeline-downloader/internal/timeline"
)

type fakeReader func(context.Context, string, time.Time, time.Time) ([][]byte, error)

func (f fakeReader) Query(ctx context.Context, q string, a, b time.Time) ([][]byte, error) {
	return f(ctx, q, a, b)
}
func workspace(t *testing.T) *timeline.Store {
	t.Helper()
	s, err := timeline.New("Microsoft Graph")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}
func scopeFor(d time.Duration) Scope {
	end := time.Now().Add(-time.Minute)
	return Scope{Devices: []string{"host.example.org"}, From: end.Add(-d).UnixMilli(), To: end.UnixMilli()}
}
func record(t time.Time) []byte {
	return fmt.Appendf(nil, `{"DeviceName":"host.example.org","Timestamp":"%s","ActionType":"ProcessCreated"}`, iso(t))
}
func nop(string, int, int, int) {}

func TestScope(t *testing.T) {
	s := scopeFor(8 * 24 * time.Hour)
	s.Accounts = []string{"test@example.org"}
	s.Devices = append(s.Devices, "laptop", strings.Repeat("a", 40))
	plan, err := s.Validate(time.Now())
	if err != nil || plan.Windows != 24 || len(plan.Tables) != 12 {
		t.Fatal(plan, err)
	}
	for table, part := range map[string]string{
		"DeviceLogonEvents": "DeviceId =~", "DeviceFileEvents": "split(DeviceName", "IdentityDirectoryEvents": "TargetAccountUpn",
		"IdentityLogonEvents": "AccountUpn =~", "EntraIdSignInEvents": "AccountUpn =~", "CloudAppEvents": "AccountId =~"} {
		if !strings.Contains(s.predicate(table), part) {
			t.Fatal(table, s.predicate(table))
		}
	}
	for _, bad := range []string{"", "invalid host", "*", "query | take 10", "a'b"} {
		s.Devices = []string{bad}
		if _, err = s.Validate(time.Now()); err == nil {
			t.Errorf("bad device %q", bad)
		}
	}
	s = scopeFor(100 * 24 * time.Hour)
	if _, err = s.Validate(time.Now()); err == nil {
		t.Error("accepted old range")
	}
	s = scopeFor(time.Hour)
	s.Devices = nil
	if _, err = s.Validate(time.Now()); err == nil {
		t.Error("accepted empty targets")
	}
	if _, err := Connect(t.Context(), "bad", "bad"); err == nil {
		t.Fatal("accepted invalid IDs")
	}
}

func TestSplitRecountAndBoundaries(t *testing.T) {
	for _, want := range []string{"count", "truncated", "size error"} {
		t.Run(want, func(t *testing.T) {
			store := workspace(t)
			from, to := scopeFor(time.Hour).times()
			calls := 0
			client := fakeReader(func(_ context.Context, q string, a, b time.Time) ([][]byte, error) {
				calls++
				if !strings.Contains(q, "Timestamp >= datetime("+iso(a)+") and Timestamp < datetime("+iso(b)+")") {
					t.Fatal(q)
				}
				counting := strings.Contains(q, "summarize Expected=count()")
				if b.Sub(a) == time.Hour {
					if want == "count" {
						return [][]byte{[]byte(`{"Expected":5001}`)}, nil
					}
					if counting {
						return [][]byte{[]byte(`{"Expected":"2"}`)}, nil
					}
					if want == "size error" {
						return nil, errLimit
					}
					return [][]byte{record(a)}, nil
				}
				if counting {
					return [][]byte{[]byte(`{"Expected":1}`)}, nil
				}
				return [][]byte{record(a)}, nil
			})
			r := collector{Reader: client, store: store, table: "DeviceProcessEvents", predicate: "DeviceName =~ 'host.example.org'", emit: func() {}}
			err := r.fetch(t.Context(), from, to)
			if err != nil || store.Info.Rows != 2 || store.Info.Issues != 0 || len(store.Info.Sources) != 2 || calls < 5 {
				t.Fatal(err, store.Info, calls)
			}
			a, b := store.Info.Sources[0], store.Info.Sources[1]
			if a.From != iso(from) || a.To != b.From || b.To != iso(to) {
				t.Fatal(a, b)
			}
		})
	}
}

func TestBadWindowRollsBack(t *testing.T) {
	s := workspace(t)
	a, b := scopeFor(time.Second).times()
	err := s.AddWindow(t.Context(), a, b, "DeviceProcessEvents", [][]byte{record(a), record(b)})
	if err == nil {
		t.Fatal("included excluded upper bound")
	}
	p, err := s.Query(t.Context(), timeline.Filter{})
	if err != nil || p.Total != 0 || s.Info.Rows != 0 {
		t.Fatal(err, p)
	}
}

func TestDeniedTableAndEmptyAreDifferent(t *testing.T) {
	s := workspace(t)
	calls := 0
	r := fakeReader(func(_ context.Context, q string, a, b time.Time) ([][]byte, error) {
		calls++
		if strings.HasPrefix(q, "DeviceFileEvents ") {
			return nil, errTableAccess
		}
		return [][]byte{[]byte(`{"Expected":0}`)}, nil
	})
	err := Collect(t.Context(), scopeFor(8*24*time.Hour), r, s, nop)
	if err != nil || s.Info.Issues != 2 || len(s.Info.Sources) != 14 || s.Info.Rows != 0 || calls != 13 {
		t.Fatal(s.Info, calls, err)
	}
}

func TestCancelAndThrottle(t *testing.T) {
	for _, cause := range []error{errThrottled, errAccess, context.Canceled} {
		ctx, cancel := context.WithCancel(t.Context())
		s := workspace(t)
		calls := 0
		r := fakeReader(func(context.Context, string, time.Time, time.Time) ([][]byte, error) {
			calls++
			if cause == context.Canceled {
				cancel()
			}
			return nil, cause
		})
		err := Collect(ctx, scopeFor(time.Hour), r, s, nop)
		cancel()
		if err == nil || calls != 1 {
			t.Fatal(err, calls)
		}
	}
}

func TestRepeatedLimitsStop(t *testing.T) {
	s := workspace(t)
	from, to := scopeFor(time.Hour).times()
	calls := 0
	r := collector{store: s, table: "DeviceEvents", emit: func() {}, Reader: fakeReader(func(context.Context, string, time.Time, time.Time) ([][]byte, error) {
		calls++
		return nil, errLimit
	})}
	if err := r.fetch(t.Context(), from, to); err == nil || s.Info.Issues == 0 || calls > 12 {
		t.Fatal(err, s.Info, calls)
	}
}

type transport func(*http.Request) (*http.Response, error)

func (f transport) Do(r *http.Request) (*http.Response, error) { return f(r) }
func TestGraphContractAndRetry(t *testing.T) {
	calls := 0
	a, b := scopeFor(time.Hour).times()
	mock := transport(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.Method != "POST" || req.URL.String() != endpoint {
			t.Fatal(req.Method, req.URL)
		}
		var body map[string]string
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil || body["Timespan"] != iso(a)+"/"+iso(b) || body["Query"] != "DeviceEvents | count" {
			t.Fatal(body, err)
		}
		status, answer := 200, `{"schema":[],"results":[{"Count":1}]}`
		if calls == 1 {
			status, answer = 429, "{}"
		}
		return &http.Response{StatusCode: status, Header: http.Header{}, Request: req, Body: io.NopCloser(strings.NewReader(answer))}, nil
	})
	cl := Client{pipe: runtime.NewPipeline("timeline-downloader", "v0.1.0", runtime.PipelineOptions{}, &policy.ClientOptions{Transport: mock, Retry: policy.RetryOptions{MaxRetries: 1, RetryDelay: time.Millisecond}})}
	rows, err := cl.Query(t.Context(), "DeviceEvents | count", a, b)
	if err != nil || calls != 2 || len(rows) != 1 {
		t.Fatal(rows, calls, err)
	}
	for _, answer := range []string{`{}`, `{"results":[],"error":{}}`, `{"results":[],"isPartial":true}`, `{"results":[],"@odata.nextLink":"more"}`} {
		_, err := decode(&http.Response{Body: io.NopCloser(strings.NewReader(answer))})
		if err == nil {
			t.Fatal("accepted incomplete response")
		}
		if strings.Contains(answer, "Partial") && !errors.Is(err, errLimit) {
			t.Fatal(err)
		}
	}
}

func TestMatchOnlyTargetsWithCommittedRows(t *testing.T) {
	s := workspace(t)
	sc := scopeFor(time.Hour)
	sc.Devices = []string{"host", "HOST.EXAMPLE.ORG", "empty.example.org"}
	sc.Accounts = []string{"user@example.org", "nobody@example.org"}
	r := fakeReader(func(_ context.Context, q string, a, b time.Time) ([][]byte, error) {
		if strings.Contains(q, "summarize") {
			return [][]byte{[]byte(`{"Expected":1}`)}, nil
		}
		if strings.HasPrefix(q, "Device") {
			return [][]byte{record(a)}, nil
		}
		if strings.HasPrefix(q, "IdentityDirectoryEvents") {
			return [][]byte{fmt.Appendf(nil, `{"Timestamp":"%s","TargetAccountUpn":"USER@EXAMPLE.ORG"}`, iso(a))}, nil
		}
		return [][]byte{fmt.Appendf(nil, `{"Timestamp":"%s","AccountUpn":"nobody@example.org"}`, iso(b))}, nil
	})
	if err := Collect(t.Context(), sc, r, s, nop); err != nil {
		t.Fatal(err)
	}
	if strings.Join(s.Info.Unmatched, ",") != "empty.example.org,nobody@example.org" || s.Info.Rows != 8 || s.Info.Issues != 4 {
		t.Fatalf("%+v", s.Info)
	}
}
