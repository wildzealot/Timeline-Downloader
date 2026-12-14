package timeline

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
)

type huntEvent struct {
	ID                                              int
	Time, Activity, Device, Account, Source, Detail string
	Parent                                          int
	host, account, alert                            string
	at                                              int64
}
type bookSummary struct {
	Coverage                                       string
	Key, Name, Source, Needs, First, Last, Example string
	Count, Devices, Missing, Linked, Issues        int
}
type book struct {
	bookSummary
	ids     []int
	devices map[string]bool
}
type huntMatch struct {
	id int
	indicatorHit
}
type HuntIndex struct {
	events          []huntEvent
	ordered         []int
	books           []*book
	findings        []*Finding
	groups          map[string]*Finding
	matches         []huntMatch
	feeds           map[string][]int
	conflicts       map[string]bool
	baseline, scope string
}

func newHunts(info Report, indicators []Indicator) *HuntIndex {
	h := &HuntIndex{events: make([]huntEvent, info.Rows+1), feeds: map[string][]int{}, conflicts: map[string]bool{}, groups: map[string]*Finding{}}
	verdicts := map[string]string{}
	for j, i := range indicators {
		h.feeds[i.Value] = append(h.feeds[i.Value], j)
		if i.Assessment == "unknown" {
			continue
		}
		if prev := verdicts[i.Value]; prev != "" && (prev == "benign") != (i.Assessment == "benign") {
			h.conflicts[i.Value] = true
		}
		verdicts[i.Value] = i.Assessment
	}
	for _, b := range []bookSummary{
		{Key: "process", Name: "Process ancestry", Source: "DeviceProcessEvents", Needs: "Image, parent image and a stable parent ID on the same device"},
		{Key: "tasks", Name: "Scheduled task changes", Source: "DeviceEvents", Needs: "Task name and recorded action or script"},
		{Key: "signin", Name: "Sign-in activity", Source: "DeviceLogonEvents / EntraIdSignInEvents / IdentityLogonEvents", Needs: "Account, device and explicit success or failure"},
		{Key: "network", Name: "Process connections", Source: "DeviceNetworkEvents + DeviceProcessEvents", Needs: "Destination and a stable initiating process ID on the same device"},
	} {
		checked := map[string]bool{}
		for _, src := range info.Sources {
			if src.Name == "" || !strings.Contains(b.Source, src.Name) {
				continue
			}
			if src.Issue != "" {
				b.Issues++
				continue
			}
			if src.From != "" && src.To != "" {
				checked[src.Name] = true
			}
		}
		switch {
		case info.Mode != "Microsoft Graph":
			b.Coverage = "Source coverage unverified"
		case b.Issues == 1:
			b.Coverage = "1 source gap"
		case b.Issues > 1:
			b.Coverage = fmt.Sprintf("%d source gaps", b.Issues)
		case len(checked) == 0:
			b.Coverage = "Source not collected"
		case b.Key == "network" && (!checked["DeviceNetworkEvents"] || !checked["DeviceProcessEvents"]):
			b.Coverage = "Missing a required table"
		case info.Paused:
			b.Coverage = "Collection paused"
		case info.CountIssue():
			b.Coverage = "Review final counts in Coverage"
		default:
			b.Coverage = "No reported gaps in queried windows"
		}
		h.books = append(h.books, &book{bookSummary: b, devices: map[string]bool{}})
	}
	h.scope = fmt.Sprintf("Records reviewed · %d", info.Rows)
	if info.Issues > 0 {
		h.scope += fmt.Sprintf(" · Failed or skipped windows · %d", info.Issues)
	}
	if info.Skipped > 0 {
		h.scope += fmt.Sprintf(" · %d skipped rows", info.Skipped)
	}
	if info.Undated > 0 {
		h.scope += fmt.Sprintf(" · %d undated", info.Undated)
	}
	if info.Duplicates > 0 {
		h.scope += fmt.Sprintf(" · %d repeated", info.Duplicates)
	}
	if len(info.Unmatched) > 0 {
		h.scope += fmt.Sprintf(" · %d unmatched targets", len(info.Unmatched))
	}
	if info.Comparison != nil && (info.Comparison.Different > 0 || info.Comparison.Unavailable > 0) {
		h.scope += " · review source counts"
	}
	if info.Paused {
		h.scope += " · collection paused"
	}
	if info.Mode != "Microsoft Graph" {
		h.scope += " · source coverage unverified"
	}
	return h
}
func (b *book) add(e *huntEvent, missing bool) {
	b.ids = append(b.ids, e.ID)
	b.Count++
	if e.Time != "" {
		if b.First == "" {
			b.First = e.Time
		}
		b.Last = e.Time
	}
	if e.host != "" && !b.devices[e.host] {
		b.devices[e.host] = true
		b.Devices++
		if b.Devices <= 3 {
			b.Example = join(b.Example, firstNonempty(e.Device, e.host))
		}
	}
	if missing || e.host == "" || e.Time == "" {
		b.Missing++
	}
}

func firstNonempty(v ...string) string {
	for _, x := range v {
		if x != "" {
			return x
		}
	}
	return ""
}

type processKey struct{ host, id string }
type processCandidate struct {
	id         int
	pid, image string
}
type processEdge struct {
	id  int
	ref processReference
}

func (h *HuntIndex) resolve(candidates map[processKey]processCandidate, edges []processEdge) {
	for _, edge := range edges {
		r := edge.ref
		c := candidates[processKey{r.host, r.unique}]
		e, p := &h.events[edge.id], &h.events[c.id]
		if c.id == 0 || e.ID == c.id || p.Time == "" || e.Time == "" || p.at > e.at {
			continue
		}
		if r.pid != "" && c.pid != "" && r.pid != c.pid || r.image != "" && c.image != "" && !strings.EqualFold(taskBase(r.image), taskBase(c.image)) {
			continue
		}
		e.Parent = c.id
	}
}

func (s *Store) AnalyzeHunts(ctx context.Context) error {
	h, err := s.BuildHunts(ctx, s.Work.Indicators)
	if err == nil {
		s.hunts = h
	}
	return err
}

func (s *Store) SetHunts(h *HuntIndex, feed []Indicator) { s.hunts = h; s.Work.Indicators = feed }

// Read the entire case in event order, independently of the timeline filter.
// Stage the index until all reads succeed so cancellation leaves prior results intact.
func (s *Store) BuildHunts(ctx context.Context, indicators []Indicator) (*HuntIndex, error) {
	h := newHunts(s.Info, indicators)
	rules := newRules(h)
	procs := map[processKey]processCandidate{}
	var edges []processEdge
	stats := newBaseline(s.Info)
	// Identical JSON from different tables can describe different activity.
	// Collapse a repeat only when the classified event kind also agrees.
	rows, err := s.db.QueryContext(ctx, `SELECT id,stamp,time,activity,kind,detail,device,account,source,alert,raw,hash,
 CASE WHEN dupe=0 THEN 0 ELSE EXISTS(SELECT 1 FROM events prev WHERE prev.hash=e.hash AND prev.kind=e.kind AND prev.id<e.id) END,
 coalesce(ref,''),coalesce(definition,'') FROM events e
 LEFT JOIN event_refs ON record_id=id AND ref_kind='process'
 LEFT JOIN scheduled_tasks ON event_id=id ORDER BY stamp ASC NULLS LAST,id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var stamp sql.NullInt64
		var e huntEvent
		var kind, raw, digest, ref, task string
		var repeat bool
		if err = rows.Scan(&e.ID, &stamp, &e.Time, &e.Activity, &kind, &e.Detail, &e.Device, &e.Account, &e.Source, &e.alert, &raw, &digest, &repeat, &ref, &task); err != nil {
			return nil, err
		}
		if e.ID >= len(h.events) {
			return nil, fmt.Errorf("missing source counts for record %d", e.ID)
		}
		if repeat {
			if ref != "" {
				f, err := decodeFields(raw)
				if err != nil {
					return nil, err
				}
				procs[processKey{eventHost(f.value("deviceid"), e.Device), ref}] = processCandidate{}
			}
			continue
		}
		e.at = stamp.Int64
		f, err := decodeFields(raw)
		if err != nil {
			return nil, err
		}
		r := f.processReference(e.Device, e.Activity)
		e.host = r.host
		user := firstNonempty(f.value("accountupn", "accountsid", "targetaccountupn"), e.Account)
		if usableID(user) {
			if domain := f.value("accountdomain"); domain != "" && user == e.Account && !strings.ContainsAny(user, "@\\") {
				user = domain + "\\" + user
			}
			e.account = strings.ToLower(user)
		}
		if r.host != "" && usableID(r.unique) {
			edges = append(edges, processEdge{e.ID, r})
		}
		image := f.value("filename", "processfilename", "newprocessname", "image")
		if ref != "" {
			k := processKey{r.host, ref}
			if _, ok := procs[k]; ok {
				procs[k] = processCandidate{}
			} else {
				procs[k] = processCandidate{e.ID, f.value("newprocessid", "processid"), image}
			}
		}
		var b *book
		var missing bool
		// Rules use both source names when scoring a sequence, including
		// the current event before its playbook detail is formatted.
		h.events[e.ID] = e
		switch {
		case task != "":
			b = h.books[1]
			var t ScheduledTask
			_ = json.Unmarshal([]byte(task), &t)
			name, action := t.preview()
			e.Detail = join(name, action)
			missing = t.Warning != "" || len(t.Actions) == 0 || name == "Task name not recorded"
			rules.task(e, digest, t)
		case kind == "Process":
			b = h.books[0]
			e.Detail = firstNonempty(r.image, "Parent unknown") + " → " + firstNonempty(image, e.Detail, "Image unknown")
			missing = r.image == "" || image == "" || !usableID(r.unique)
			if key(e.Activity) == "processcreated" && usableID(image) && usableID(r.image) {
				rules.parent(e, digest, image, r.image)
			}
		case kind == "Sign-in":
			b = h.books[2]
			outcome := signInOutcome(e.Activity, f)
			e.Detail = join(firstNonempty(outcome, "Outcome unknown"), f.value("logontype", "application", "applicationname"), f.value("remoteip", "ipaddress", "sourceipaddress"))
			missing = outcome == "" || e.account == ""
			rules.logon(e, digest, outcome)
		case kind == "Network":
			b = h.books[3]
			target := f.value("remoteurl", "remoteip", "destinationipaddress", "destinationip", "url", "domainname", "ipaddress")
			missing = target == "" || !usableID(r.unique)
			e.Detail = join(firstNonempty(r.image, "Process unknown"), target, f.value("remoteport"))
			stats.observe(e, target, digest)
		}
		h.events[e.ID] = e
		h.ordered = append(h.ordered, e.ID)
		if b != nil {
			b.add(&e, missing)
		}
		for _, hit := range indicatorHits(f, h.feeds) {
			h.matches = append(h.matches, huntMatch{e.ID, hit})
			rules.indicator(e, digest, hit, indicators)
		}
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	if err = rows.Close(); err != nil {
		return nil, err
	}
	h.resolve(procs, edges)
	for _, b := range h.books {
		for _, id := range b.ids {
			if h.events[id].Parent > 0 {
				b.Linked++
			}
		}
	}
	h.baseline = stats.finish(rules)
	alerts, err := s.Alerts(ctx)
	if err != nil {
		return nil, err
	}
	for _, a := range alerts {
		rules.alert(a)
	}
	rules.rank()
	return h, ctx.Err()
}

type HuntQuery struct {
	Tab, Search, State string
	Page, Anchor       int
}
type HuntRow struct {
	huntEvent
	Relation, Indicator, Field string
}
type FeedEntry struct {
	Indicator
	Conflict bool
}
type HuntPage struct {
	Scope, Baseline                                             string
	Books                                                       []bookSummary
	Findings                                                    []Finding
	Rows                                                        []HuntRow
	Feed                                                        []FeedEntry
	Count, Total, Active, Expected, Matches, Entries, Conflicts int
	Anchor                                                      *huntEvent
	Selection                                                   []string
	Expert                                                      *ExpertRun
}

func (s *Store) Hunts(q HuntQuery) HuntPage {
	h := s.hunts
	var p HuntPage
	if h == nil {
		return p
	}
	p.Scope, p.Baseline = h.scope, h.baseline
	p.Selection = s.Work.HuntSelection
	if q.Tab == "expert" {
		p.Expert = s.Work.Expert
	}
	p.Matches, p.Entries, p.Conflicts = len(h.matches), len(s.Work.Indicators), len(h.conflicts)
	for _, b := range h.books {
		p.Books = append(p.Books, b.bookSummary)
	}
	search := strings.ToLower(strings.TrimSpace(q.Search))
	matches := func(v ...string) bool {
		if search == "" {
			return true
		}
		for _, x := range v {
			if strings.Contains(strings.ToLower(x), search) {
				return true
			}
		}
		return false
	}
	take := func() bool { p.Count++; return (p.Count-1)/25 == q.Page }
	for _, f := range h.findings {
		state := s.Work.Dispositions[f.Key]
		if state == "" {
			state = "Open"
		}
		p.Total++
		if state == "Expected" {
			p.Expected++
		} else {
			p.Active++
		}
		if q.Tab != "findings" || (q.State == "Expected") != (state == "Expected") || q.State == "Investigating" && state != q.State || !matches(f.Title, f.Context, f.Rule, f.Reason, f.Mapping, f.Priority) {
			continue
		}
		if take() {
			copy := *f
			copy.State = state
			p.Findings = append(p.Findings, copy)
		}
	}
	if q.Anchor > 0 && q.Anchor < len(h.events) && h.events[q.Anchor].ID != 0 {
		p.Anchor = &h.events[q.Anchor]
	}
	add := func(id int, relation, value, field string) {
		e := h.events[id]
		if matches(e.Account, e.Device, e.Activity, e.Detail, e.Source, value, relation, field) && take() {
			p.Rows = append(p.Rows, HuntRow{e, relation, value, field})
		}
	}
	switch q.Tab {
	case "feed":
		for _, i := range s.Work.Indicators {
			if matches(i.Value, i.Assessment, i.Source, i.Original) && take() {
				p.Feed = append(p.Feed, FeedEntry{i, h.conflicts[i.Value]})
			}
		}
	case "matches":
		for _, m := range h.matches {
			add(m.id, "", m.value, m.field)
		}
	case "chain":
		if p.Anchor != nil {
			h.chain(*p.Anchor, func(id int, why string) { add(id, why, "", "") })
		}
	default:
		for _, b := range h.books {
			if b.Key == q.Tab {
				for j := len(b.ids) - 1; j >= 0; j-- {
					id := b.ids[j]
					e := h.events[id]
					if q.Tab == "network" && q.Anchor > 0 && e.Parent != q.Anchor {
						continue
					}
					add(id, "", "", "")
				}
			}
		}
	}
	return p
}

// Follow only verified edges transitively. Context is always relative to the
// selected event, never a bridge into another device's unrelated activity.
func (h *HuntIndex) chain(a huntEvent, add func(int, string)) {
	linked := map[int]string{a.ID: "Selected record"}
	for id := a.Parent; id != 0 && linked[id] == ""; id = h.events[id].Parent {
		linked[id] = "Recorded process ancestry"
	}
	for _, id := range h.ordered {
		e := h.events[id]
		if linked[id] == "" && a.alert != "" && e.alert == a.alert {
			linked[id] = "Same Defender alert ID"
		}
	}
	for _, id := range h.ordered {
		if e := h.events[id]; linked[id] == "" && linked[e.Parent] != "" {
			linked[id] = "Recorded process link"
		}
	}
	for _, id := range h.ordered {
		e := h.events[id]
		reason := linked[id]
		if reason == "" && a.Time != "" && e.Time != "" {
			lo, hi := min(a.at, e.at), max(a.at, e.at)
			delta := uint64(hi) - uint64(lo)
			switch {
			case a.host != "" && a.host == e.host && a.account != "" && a.account == e.account && delta <= uint64(15*time.Minute):
				reason = "Context · same device and account within 15 min"
			case a.host != "" && a.host == e.host && delta <= uint64(time.Minute):
				reason = "Time only · same device within 1 min"
			}
		}
		if reason != "" {
			add(id, reason)
		}
	}
}

func (s *Store) Disposition(id, state string) error {
	if s.hunts == nil || s.hunts.groups[id] == nil {
		return fmt.Errorf("finding is no longer available")
	}
	if state != "Open" && state != "Expected" && state != "Investigating" {
		return fmt.Errorf("choose a disposition")
	}
	if s.Work.Dispositions == nil {
		s.Work.Dispositions = map[string]string{}
	}
	s.Work.Dispositions[id] = state
	return nil
}

var huntFamilies = []string{"Behavior", "Indicators", "Defender", "Anomalies"}

func (s *Store) SelectHunts(families []string) error {
	selected := []string{}
	for _, v := range huntFamilies {
		for _, f := range families {
			if f == v {
				selected = append(selected, v)
				break
			}
		}
	}
	if len(selected) == 0 || len(selected) != len(families) {
		return fmt.Errorf("choose at least one hunting category")
	}
	s.Work.HuntSelection = selected
	return nil
}
func (s *Store) HuntKeys() []string {
	var keys []string
	if s.hunts == nil {
		return nil
	}
	for _, f := range s.hunts.findings {
		if s.Work.Dispositions[f.Key] == "Expected" {
			continue
		}
		if len(s.Work.HuntSelection) == 0 {
			keys = append(keys, f.Key)
			continue
		}
		for _, v := range s.Work.HuntSelection {
			if f.Family == v {
				keys = append(keys, f.Key)
				break
			}
		}
	}
	sort.Strings(keys)
	return keys
}
