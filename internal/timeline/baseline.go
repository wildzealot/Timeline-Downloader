package timeline

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

type networkDay struct {
	n       int
	targets map[string]destination
	first   int
	digest  string
}
type destination struct{ first, n int }
type baseline struct {
	start       time.Time
	devices     map[string]*[8]networkDay
	unavailable string
}

// Require the same provider and continuous verified windows covering eight
// full UTC days. Sparse imports cannot establish a comparable rate.
func newBaseline(info Report) *baseline {
	b := &baseline{unavailable: "Network baseline unavailable. Collect eight complete UTC days of DeviceNetworkEvents from one provider."}
	if info.Paused || info.CountIssue() || info.Mode != "Microsoft Graph" || info.End == 0 {
		return b
	}
	end := time.UnixMilli(info.End).UTC().Truncate(24 * time.Hour)
	b.start = end.AddDate(0, 0, -8)
	type span struct {
		from, to time.Time
		provider string
	}
	var parts []span
	for _, src := range info.Sources {
		if src.Supplement || src.Name != "DeviceNetworkEvents" {
			continue
		}
		a, ok := stamp(src.From)
		z, valid := stamp(src.To)
		if !ok || !valid || !a.Before(z) {
			return b
		}
		if !a.Before(end) || !z.After(b.start) {
			continue
		}
		if src.Issue != "" || src.Skipped > 0 || src.Undated > 0 {
			return b
		}
		parts = append(parts, span{a, z, src.Provider})
	}
	sort.Slice(parts, func(i, j int) bool { return parts[i].from.Before(parts[j].from) })
	cursor := b.start
	for n, p := range parts {
		if p.provider != parts[0].provider || p.from.After(cursor) || n != 0 && !p.from.Equal(cursor) {
			return b
		}
		cursor = p.to
	}
	if cursor.Before(end) {
		return b
	}
	b.unavailable = ""
	b.devices = map[string]*[8]networkDay{}
	return b
}

func (b *baseline) observe(e huntEvent, target, digest string) {
	if b.devices == nil || e.Source != "DeviceNetworkEvents" || e.host == "" || e.Time == "" {
		return
	}
	t := time.Unix(0, e.at).UTC()
	if t.Before(b.start) || !t.Before(b.start.AddDate(0, 0, 8)) {
		return
	}
	days := b.devices[e.host]
	if days == nil {
		days = &[8]networkDay{}
		b.devices[e.host] = days
	}
	d := &days[int(t.Sub(b.start)/(24*time.Hour))]
	d.n++
	if d.first == 0 {
		d.first = e.ID
		d.digest = digest
		d.targets = map[string]destination{}
	}
	if target != "" {
		key := strings.ToLower(target)
		hit := d.targets[key]
		if hit.first == 0 {
			hit.first = e.ID
		}
		hit.n++
		d.targets[key] = hit
	}
}

func (b *baseline) finish(r *ruleEngine) string {
	if b.unavailable != "" {
		return b.unavailable
	}
	compared := 0
	date := b.start.AddDate(0, 0, 7).Format(time.DateOnly)
	for _, days := range b.devices {
		history := map[string]bool{}
		var n, sum2 int
		ok := true
		for _, d := range days[:7] {
			if d.n < 5 {
				ok = false
				break
			}
			n += d.n
			sum2 += d.n * d.n
			for t := range d.targets {
				history[t] = true
			}
		}
		d := days[7]
		if !ok || d.n == 0 {
			continue
		}
		compared++
		mean := float64(n) / 7
		sd := math.Sqrt(math.Max(0, float64(sum2)/7-mean*mean))
		var unseen []string
		for t, count := range d.targets {
			if !history[t] && count.n >= 5 {
				unseen = append(unseen, t)
			}
		}
		sort.Strings(unseen)
		if float64(d.n) < math.Max(2*mean, mean+3*sd) && len(unseen) == 0 {
			continue
		}
		e := r.h.events[d.first]
		reason := fmt.Sprintf("%s UTC · %d network events vs %.1f per day over the prior seven days (σ %.1f). Flag at twice the mean and at least three standard deviations above it, or five events to a new destination.", date, d.n, mean, sd)
		if len(unseen) > 0 {
			reason += fmt.Sprintf(" %d new destinations reached five times or more, including %s.", len(unseen), unseen[0])
		}
		ids := []int{}
		for _, day := range days {
			ids = append(ids, day.first)
		}
		if len(unseen) > 0 {
			ids = append(ids, d.targets[unseen[0]].first)
		}
		r.add(Finding{Family: "Anomalies", Rule: "NET-01 v1", Title: "Network activity outside baseline", Context: join(e.Device, date), Reason: reason, Confidence: "Moderate", Score: 45, Factors: []string{"45 · device baseline deviation"}, Check: "Review the first event from each day and compare destinations with expected updates and business activity."}, d.digest, ids...)
	}
	if compared == 0 {
		return "Network baseline unavailable. Each device needs five or more events per day for seven full days and activity the following day."
	}
	return fmt.Sprintf("Compared %d device(s) on %s UTC with the previous seven complete days. %d devices lacked enough observations.", compared, date, len(b.devices)-compared)
}
