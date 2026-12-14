package defender

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"timeline-downloader/internal/timeline"
)

func TestEncryptedFinalCheckSurvivesServiceHold(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		session := &reviewSession{}
		c, _ := reviewFixture(t, session)
		s := scopeFor(time.Hour)
		s.Tables = []string{"DeviceNetworkEvents"}
		path := filepath.Join(t.TempDir(), "synthetic.tdcase")
		calls := 0
		session.transport = func(req *http.Request) (*http.Response, error) {
			calls++
			q, a, _ := requestWindow(t, req)
			if calls == 1 || calls == 5 || calls == 7 {
				return limitedResponse(req, "60")
			}
			if calls == 6 && strings.Contains(q, "summarize") {
				t.Fatal("retry should resume the interrupted evidence read")
			}
			if calls <= 3 {
				return finalReply(req, q, a, 1)
			}
			if calls > 7 && !strings.Contains(q, "summarize") {
				t.Fatal("unnecessary event transfer")
			}
			return finalReply(req, q, a, 1, 2)
		}
		var current *timeline.Store
		for pass := 0; pass < 4; pass++ {
			if pass > 0 {
				time.Sleep(time.Until(time.UnixMilli(current.Work.Recovery.Due())))
			}
			c, _ = reviewFixture(t, session)
			if current == nil {
				current = workspace(t)
			}
			if err := c.Download(Queued(t.Context(), pass > 0), s, current, nop, current.Checkpointer(t.Context(), path)); err != nil {
				t.Fatal(err)
			}
			current = workspace(t)
			if err := current.LoadCheckpoint(t.Context(), path); err != nil {
				t.Fatal(err)
			}
			if pass < 3 && (current.Info.Comparison.State != timeline.Recovering || current.Work.Recovery.Due() == 0) {
				t.Fatal(current.Info, pass)
			}
		}
		if current.Info.CountIssue() || current.Info.Rows != 2 || current.Info.Comparison.Recovered != 1 || len(current.Info.GraphRecovery) != 2 || !current.Info.Sources[1].Supplement || calls != 8 {
			t.Fatal(current.Info, calls)
		}
		for _, kind := range []string{"technical", "executive"} {
			report := filepath.Join(t.TempDir(), kind+".html")
			if err := current.ReportFile(t.Context(), report, kind); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(report)
			if err != nil {
				t.Fatal(err)
			}
			for _, snippet := range []string{"Final count check · Complete", "Additional records saved · 1", "Microsoft Graph recovery"} {
				if !strings.Contains(string(data), snippet) {
					t.Fatal("missing report status", kind, snippet)
				}
			}
			if kind == "technical" && (!strings.Contains(string(data), "2 at source") || !strings.Contains(string(data), "additional evidence")) {
				t.Fatal("missing range information")
			}
		}
	})
}
