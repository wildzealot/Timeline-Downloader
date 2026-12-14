package timeline

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
)

// Mapping references are a reviewed subset of Enterprise ATT&CK v19.2.
// They describe behaviors to investigate, never a determination of intent.
const taskMapping = "Local · ATT&CK v19.2 · T1053.005 Scheduled Task"
const loginMapping = "Local · ATT&CK v19.2 · T1078 Valid Accounts (possible)"

type Finding struct {
	Key, Family, Rule, Title, Context, Reason, Mapping, Check, Confidence, Priority, State string
	Factors                                                                                []string
	Evidence                                                                               []int
	Count, Score                                                                           int
	sources                                                                                map[string]bool
}

type observation struct {
	id    int
	at    int64
	value string
}
type ruleEngine struct {
	h              *HuntIndex
	failures       map[[2]string][]observation
	tasks, parents map[[2]string]observation
}

func newRules(h *HuntIndex) *ruleEngine {
	return &ruleEngine{h: h, failures: map[[2]string][]observation{}, tasks: map[[2]string]observation{}, parents: map[[2]string]observation{}}
}

func (r *ruleEngine) add(f Finding, group string, ids ...int) {
	f.Key = fmt.Sprintf("%x", sha256.Sum256([]byte(f.Rule+"\x00"+group)))
	rec := r.h.groups[f.Key]
	if rec == nil {
		rec = &f
		rec.sources = map[string]bool{}
		r.h.groups[f.Key] = rec
		r.h.findings = append(r.h.findings, rec)
	}
	for _, id := range ids {
		if id <= 0 || id >= len(r.h.events) {
			continue
		}
		if rec.Count < 25 {
			seen := false
			for _, n := range rec.Evidence {
				if n == id {
					seen = true
					break
				}
			}
			if seen {
				continue
			}
			rec.Evidence = append(rec.Evidence, id)
		}
		rec.Count++
		if src := r.h.events[id].Source; src != "" {
			rec.sources[src] = true
		}
	}
}
func signInOutcome(activity string, f fieldList) string {
	switch key(activity) {
	case "logonsuccess", "logonsucceeded", "signinsuccess", "signinsucceeded", "loginsuccess", "accountlogonsuccess":
		return "Success"
	case "logonfailed", "logonfailure", "signinfailed", "signinfailure", "loginfailed", "accountlogonfailed":
		return "Failure"
	}
	switch f.value("eventid") {
	case "4624":
		return "Success"
	case "4625":
		return "Failure"
	}
	switch f.value("errorcode", "resulttype") {
	case "0":
		return "Success"
	case "50126", "50053", "50056":
		return "Failure"
	}
	return ""
}

func (r *ruleEngine) logon(e huntEvent, digest, outcome string) {
	if e.Time == "" || e.account == "" || e.host == "" {
		return
	}
	k := [2]string{e.host, e.account}
	seq := r.failures[k]
	for len(seq) > 0 && e.at-seq[0].at > int64(10*time.Minute) {
		seq = seq[1:]
	}
	if outcome == "Failure" {
		if len(seq) == 3 {
			seq = seq[1:]
		}
		r.failures[k] = append(seq, observation{id: e.ID, at: e.at})
		return
	}
	delete(r.failures, k)
	if outcome != "Success" || len(seq) != 3 || seq[2].at >= e.at {
		return
	}
	r.add(Finding{Rule: "SIGNIN-01 v1", Family: "Behavior", Title: "Success after repeated sign-in failures", Context: join(e.Device, e.Account),
		Reason: "Three recorded failures followed by a successful sign-in for the same account and device within ten minutes.", Mapping: loginMapping,
		Check: "Verify the user, remote address and sign-in method. Check for typing errors or a recent password change.", Confidence: "Moderate", Score: 55, Factors: []string{"55 · sign-in sequence"}}, digest, seq[0].id, seq[1].id, seq[2].id, e.ID)
}

func (r *ruleEngine) task(e huntEvent, digest string, t ScheduledTask) {
	if e.Time == "" || e.host == "" {
		return
	}
	name := firstNonempty(t.URI, t.Name, t.Path)
	if !usableID(name) {
		return
	}
	k := [2]string{e.host, strings.ToLower(join(t.Path, name))}
	if t.Warning != "" || len(t.Actions) == 0 {
		delete(r.tasks, k)
		return
	}
	actions, _ := json.Marshal(t.Actions)
	old, ok := r.tasks[k]
	switch key(e.Activity) {
	case "scheduledtaskcreated", "taskcreated", "scheduledtaskregistered":
		r.tasks[k] = observation{e.ID, e.at, string(actions)}
	case "scheduledtaskupdated", "scheduledtaskmodified", "taskupdated", "scheduledtaskchanged":
		if !ok {
			return
		}
		if old.at < e.at && e.at-old.at <= int64(24*time.Hour) && old.value != string(actions) {
			r.add(Finding{Rule: "TASK-01 v1", Family: "Behavior", Title: "New task action changed", Context: join(e.Device, name), Reason: "The recorded action changed within 24 hours of task creation on this device.", Mapping: taskMapping, Check: "Compare both task definitions, run-as accounts, scripts and approved change records.", Confidence: "High", Score: 65, Factors: []string{"65 · recorded task change"}}, digest, old.id, e.ID)
			delete(r.tasks, k)
		}
	case "scheduledtaskdeleted", "taskdeleted":
		delete(r.tasks, k)
	}
}
func (r *ruleEngine) parent(e huntEvent, digest, image, parent string) {
	if e.host == "" || e.Time == "" {
		return
	}
	k := [2]string{e.host, strings.ToLower(image)}
	if prev, ok := r.parents[k]; ok && e.at > prev.at && e.at-prev.at <= int64(24*time.Hour) && !strings.EqualFold(taskBase(parent), taskBase(prev.value)) {
		r.add(Finding{Rule: "PARENT-01 v1", Family: "Behavior", Title: "Different parent for the same image", Context: join(e.Device, image),
			Reason: fmt.Sprintf("Two launches within 24 hours have different recorded parent names (%s and %s). This can be routine.", prev.value, parent),
			Check:  "Compare image paths, signatures, user context and command lines in both records.", Confidence: "Low", Score: 25, Factors: []string{"25 · parent name change"}}, digest, prev.id, e.ID)
	}
	r.parents[k] = observation{e.ID, e.at, parent}
}

func (r *ruleEngine) indicator(e huntEvent, digest string, hit indicatorHit, feed []Indicator) {
	refs := r.h.feeds[hit.value]
	i := feed[refs[0]]
	group := firstNonempty(e.host, digest) + "\x00" + hit.value
	score, confidence := 35, "Moderate"
	if i.Kind == "SHA256" || i.Kind == "SHA1" || i.Kind == "MD5" || i.Kind == "URL" {
		score, confidence = 55, "High"
	}
	factors := []string{fmt.Sprintf("%d · exact %s match", score, i.Kind)}
	if r.h.conflicts[hit.value] {
		score -= 15
		confidence = "Low"
		factors = append(factors, "−15 · conflicting assessments")
	} else {
		malicious, benign := false, false
		for _, idx := range refs {
			malicious = malicious || feed[idx].Assessment == "malicious"
			benign = benign || feed[idx].Assessment == "benign"
		}
		if malicious {
			score += 10
			factors = append(factors, "+10 · feed reports malicious")
		}
		if benign {
			score -= 20
			confidence = "Low"
			factors = append(factors, "−20 · feed reports benign")
		}
	}
	r.add(Finding{Rule: "IOC-01 v1", Family: "Indicators", Title: "Exact " + i.Kind + " match", Context: join(e.Device, hit.value),
		Reason: fmt.Sprintf("A recorded field matches an indicator from %s. Review the source and date in Indicators.", i.Source),
		Check:  "Check feed freshness, shared infrastructure and the initiating process before acting.", Confidence: confidence, Score: score, Factors: factors}, group, e.ID)
}

func (r *ruleEngine) alert(a Alert) {
	var ids []int
	for _, id := range a.Records {
		if id > 0 && id < int64(len(r.h.events)) && r.h.events[id].ID != 0 {
			ids = append(ids, int(id))
		}
	}
	if len(ids) == 0 {
		return
	}
	score := map[string]int{"high": 85, "medium": 60, "low": 35, "informational": 15}[strings.ToLower(a.Severity)]
	if score == 0 {
		score = 30
	}
	mapping := ""
	if len(a.Techniques) > 0 {
		mapping = "Microsoft · " + strings.Join(a.Techniques, ", ")
	}
	e := r.h.events[ids[0]]
	r.add(Finding{Rule: "ALERT-01 v1", Family: "Defender", Title: firstNonempty(a.Title, "Defender alert"), Context: join(e.Device, e.Account, a.ID), Reason: join("Defender alert "+a.ID, a.Status, a.Description, a.Issue),
		Mapping: mapping, Check: firstNonempty(a.RecommendedActions, "Review the alert evidence and incident in Alerts."), Confidence: "Source reported", Score: score, Factors: []string{fmt.Sprintf("%d · Defender severity %s", score, firstNonempty(a.Severity, "unknown"))}}, a.ID, ids...)
}
func (r *ruleEngine) rank() {
	for _, f := range r.h.findings {
		if len(f.sources) > 1 {
			f.Score += 10
			f.Factors = append(f.Factors, "+10 · multiple event sources")
		}
		f.Priority = "Low"
		if f.Score >= 70 {
			f.Priority = "High"
		} else if f.Score >= 40 {
			f.Priority = "Medium"
		}
		f.sources = nil
	}
	sort.Slice(r.h.findings, func(i, j int) bool {
		a, b := r.h.findings[i], r.h.findings[j]
		if a.Score != b.Score {
			return a.Score > b.Score
		}
		return a.Key < b.Key
	})
}
