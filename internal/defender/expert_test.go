package defender

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"
	"timeline-downloader/internal/timeline"
)

func TestReadOnlyExpert(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		session := &reviewSession{}
		c, scope := reviewFixture(t, session)
		scope.From = scope.To - time.Hour.Milliseconds()
		s, err := timeline.New("Microsoft Graph")
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		s.Work.Request, _ = json.Marshal(scope)
		s.Info.Start, s.Info.End, s.Info.Tenant = scope.From, scope.To, c.Tenant
		s.Work.OwnerBinding = c.caseOwner()
		for _, input := range []string{"DeviceNetworkEvents", "DeviceEvents | union DeviceInfo", "DeviceEvents; DeviceNetworkEvents", "DeviceEvents | join DeviceNetworkEvents on DeviceId", "DeviceEvents | where ActionType == 'abc' or true", "DeviceEvents | take 1234", "DeviceEvents | evaluate test()"} {
			if _, err := ExpertPlan(s, input, scope.From, scope.To, time.Now()); err == nil {
				t.Fatal("accepted", input)
			}
		}
		if _, err := ExpertPlan(s, "DeviceEvents", scope.From-1, scope.To, time.Now()); err == nil {
			t.Fatal("accepted out-of-scope dates")
		}
		plan, err := ExpertPlan(s, "DeviceEvents\n | where ActionType == 'Example' | summarize count() by DeviceName | order by count_ desc", scope.From, scope.To, time.Now())
		if err != nil || !strings.Contains(plan.Query, scope.Devices[0]) || !strings.Contains(plan.Query, "Timestamp <") || !strings.HasSuffix(plan.Query, "| take 101") {
			t.Fatal(plan, err)
		}
		calls := 0
		session.transport = func(req *http.Request) (*http.Response, error) {
			calls++
			var body map[string]string
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil || body["Query"] != plan.Query {
				t.Fatal("query changed", err)
			}
			if calls == 1 {
				return limitedResponse(req, "3")
			}
			res, _ := counts(req, 200)
			data := `{"schema":[{"Name":"count_","Type":"Int64"}],"results":[` + strings.Repeat(`{"count_":1},`, 100) + `{"count_":2}]}`
			if calls == 3 {
				data = `{"schema":[],"results":[],"isPartial":true}`
			}
			if calls == 4 {
				res.StatusCode = 403
			}
			res.Body = io.NopCloser(strings.NewReader(data))
			return res, nil
		}
		start := time.Now()
		r, err := c.RunExpert(t.Context(), s, plan, nop)
		if err != nil || len(r.Rows) != 100 || !r.Limited || r.Schema[0].Type != "Int64" || calls != 2 || time.Since(start) < 3*time.Second || s.Info.Rows != 0 || len(s.Info.Sources) != 0 {
			t.Fatal(err, calls, len(r.Rows))
		}
		if _, err = c.RunExpert(t.Context(), s, plan, nop); !errors.Is(err, errLimit) {
			t.Fatal("partial result", err)
		}
		if _, err = c.RunExpert(t.Context(), s, plan, nop); err == nil {
			t.Fatal("access denied")
		}
		ctx, stop := context.WithCancel(t.Context())
		stop()
		if _, err = c.RunExpert(ctx, s, plan, nop); !errors.Is(err, context.Canceled) || calls != 4 {
			t.Fatal(err, calls)
		}
		s.Info.Tenant = "wrong"
		if _, err = c.RunExpert(t.Context(), s, plan, nop); err == nil || calls != 4 {
			t.Fatal("changed tenant")
		}
	})
}
