package timeline

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Explicit opt-in. Build records in bounded batches, use the normal parser,
// verify indexing, encryption and data after reopening. Never use real telemetry.
func TestLargeInvestigation(t *testing.T) {
	if os.Getenv("TIMELINE_SCALE_TEST") != "1" {
		t.Skip("set TIMELINE_SCALE_TEST=1 for the 2 million row rehearsal")
	}
	const n = 2_000_000
	ctx := t.Context()
	checkpoint := time.Now()
	mark := func(what string) { t.Logf("%s %.3fs", what, time.Since(checkpoint).Seconds()); checkpoint = time.Now() }
	db, err := New("Synthetic scale test")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if db != nil {
			db.Close()
		}
	}()
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	step := 180 * 24 * time.Hour / n
	db.Info.Start = start.UnixMilli()
	db.Info.End = start.Add(n * step).UnixMilli()
	const batch = 5000
	var last, first string
	for i := 0; i < n; i += batch {
		rows := make([][]byte, batch)
		for j := range rows {
			id := i + j
			rows[j] = fmt.Appendf(nil, `{"Timestamp":"%s","ActionType":"%s","DeviceName":"host-%03d.example.invalid","AccountUpn":"user-%d@example.invalid","ReportId":%d,"FileName":"sample-%d.log"}`, isoScale(start.Add(time.Duration(id)*step)), []string{"ProcessCreated", "FileCreated", "ConnectionSuccess", "LogonSuccess"}[id%4], id%100, id%11, id, id%900)
		}
		if i == 0 {
			first = string(rows[0])
		}
		if i+batch == n {
			last = string(rows[batch-1])
		}
		if err = db.AddWindow(ctx, start.Add(time.Duration(i)*step), start.Add(time.Duration(i+batch)*step), "DeviceEvents", rows); err != nil {
			t.Fatal(err)
		}
		if (i+batch)%500000 == 0 {
			mark(fmt.Sprintf("ingested through %d", i+batch))
		}
	}
	if db.Info.Rows != n || len(db.Info.Sources) != n/batch {
		t.Fatal("lost batch")
	}
	verify := func(f Filter, want int) Page {
		p, err := db.Query(ctx, f)
		if err != nil || p.Total != want {
			t.Fatalf("count %d, expected %d, err %v", p.Total, want, err)
		}
		total := 0
		for _, bin := range p.Bins {
			for _, v := range bin {
				total += v
			}
		}
		if total != want {
			t.Fatalf("histogram lost records: %d", total)
		}
		return p
	}
	if firstPage := verify(Filter{Size: 50}, n); firstPage.Events[0].ID != n {
		t.Fatal("newest mismatch")
	}
	mark("full histogram and first page")
	if verify(Filter{Size: 50, Page: 2}, n).Events[0].ID != n-50 {
		t.Fatal("paging mismatch")
	}
	mark("next page")
	if verify(Filter{Size: 50, Page: n / 50}, n).Events[49].ID != 1 {
		t.Fatal("oldest mismatch")
	}
	mark("last page")
	verify(Filter{Kind: "Process", Size: 20}, n/4)
	mark("category")
	verify(Filter{Search: "host-081.example.invalid", Size: 20}, n/100)
	mark("raw substring search")
	verify(Filter{From: db.Info.Start, To: db.Info.Start + 86400000, Size: 50}, (n+179)/180)
	mark("one day")
	if err = db.Mark(n, true); err != nil {
		t.Fatal(err)
	}
	if err = db.Note(n, "End of sample"); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "scale.tdcase")
	if err = db.Save(ctx, path); err != nil {
		t.Fatal(err)
	}
	mark("encrypted save")
	if db.Info.Duplicates != 0 {
		t.Fatal(db.Info.Duplicates)
	}
	if s, err := os.Stat(path); err == nil {
		t.Logf("encrypted bytes %d", s.Size())
	}
	db.Close()
	db, err = New("Reopen")
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Load(ctx, path); err != nil {
		t.Fatal(err)
	}
	mark("encrypted reopen")
	if db.Info.Rows != n || db.Info.Duplicates != 0 || db.Info.Issues != 0 {
		t.Fatal("metadata mismatch")
	}
	p := verify(Filter{Marked: true, Noted: true, Size: 10}, 1)
	if p.Events[0].ID != n || p.Events[0].Note != "End of sample" {
		t.Fatal("bookmark or note mismatch")
	}
	for id, want := range map[int64]string{1: first, n: last} {
		if got, err := db.Raw(id); err != nil || got != want {
			t.Fatal("evidence mismatch", id, err)
		}
	}
	mark("reopened annotations and evidence")
	// Opening a real case also builds the full-case hunting index.
	if err = db.AnalyzeHunts(ctx); err != nil {
		t.Fatal(err)
	}
	for _, tab := range []string{"process", "network", "signin"} {
		page := db.Hunts(HuntQuery{Tab: tab, Page: n/4/25 - 1})
		if page.Count != n/4 || len(page.Rows) != 25 {
			t.Fatalf("%s lost rows on its last page: %d of %d", tab, len(page.Rows), page.Count)
		}
	}
	if chain := db.Hunts(HuntQuery{Tab: "chain", Anchor: n}); chain.Count < 1 || chain.Anchor == nil || chain.Anchor.ID != n {
		t.Fatal("missing chain anchor")
	}
	mark("whole-case hunts, final pages and activity chain")
}

func isoScale(t time.Time) string { return t.Format(time.RFC3339Nano) }
