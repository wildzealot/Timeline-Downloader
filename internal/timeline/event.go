// Package timeline turns Defender records into a searchable local timeline.
// The original JSON travels separately so display decisions never rewrite evidence.
package timeline

import (
	"bytes"
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type Event struct {
	ID                                              int64
	Time                                            string
	Activity, Kind, Detail, Device, Account, Source string
	Bookmarked, Duplicate                           bool
	SHA256, Note, AlertID                           string
	TaskName                                        string `json:",omitempty"`
	TaskAction                                      string `json:",omitempty"`
	Context                                         string `json:",omitempty"`
}

type Record struct {
	Event
	Raw         string
	ticks       int64
	identifiers []string
	task        *ScheduledTask
	ref         eventRef
}

var capitals = regexp.MustCompile("([a-z0-9])([A-Z])")
var separators = strings.NewReplacer(" ", "", "_", "", "-", "", ".", "", "(", "", ")", "")

func key(s string) string { return strings.ToLower(separators.Replace(s)) }

func stamp(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	for _, format := range []string{time.RFC3339Nano, "2006-01-02 15:04:05Z07:00", "2006-01-02 15:04:05 -0700",
		"2006-01-02 15:04:05 UTC", "2006-01-02 15:04:05", "2006-01-02T15:04:05", "1/2/2006 3:04:05 PM", "1/2/2006 15:04:05", "Jan 2, 2006 3:04:05 PM", "Jan 2, 2006 15:04:05"} {
		if t, err := time.Parse(format, s); err == nil && t.Year() >= 1970 && t.Year() < 2200 {
			return t.UTC(), true
		}
	}
	if n, err := strconv.ParseInt(s, 10, 64); err == nil && (len(s) == 10 || len(s) == 13) {
		if len(s) == 10 {
			n *= 1000
		}
		t := time.UnixMilli(n).UTC()
		if t.Year() >= 1970 && t.Year() < 2200 {
			return t, true
		}
	}
	return time.Time{}, false
}

func classify(name string) string {
	s := key(name)
	if s == "alert" || s == "alertevidence" || s == "alertinfo" {
		return "Alert"
	}
	for _, cat := range []struct {
		name string
		keys []string
	}{
		{"Registry", []string{"registry", "regkey"}},
		{"Sign-in", []string{"logon", "login", "signin", "authentication", "logoff", "logout"}},
		{"Network", []string{"connection", "network", "dns", "http", "socket"}},
		{"File", []string{"file", "folder", "imageload", "download"}},
		{"Process", []string{"process", "command", "script"}},
	} {
		for _, part := range cat.keys {
			if strings.Contains(s, part) {
				return cat.name
			}
		}
	}
	return "Other"
}

// Only single-purpose tables identify a category. DeviceEvents and other
// mixed sources still need the per-event action.
func tableKind(table string) string {
	switch key(table) {
	case "deviceprocessevents":
		return "Process"
	case "devicenetworkevents":
		return "Network"
	case "devicefileevents", "deviceimageloadevents":
		return "File"
	case "devicelogonevents", "identitylogonevents", "entraidsigninevents":
		return "Sign-in"
	case "deviceregistryevents":
		return "Registry"
	case "alertevidence", "alertinfo":
		return "Alert"
	}
	return ""
}

var categoryNames = map[string]string{
	"process": "Process", "network": "Network", "file": "File", "signin": "Sign-in",
	"registry": "Registry", "other": "Other", "alert": "Alert",
}

func eventKind(action, source string, fields map[string]string) string {
	// A direct collection supplies its table independently of the record.
	// Imported spreadsheets instead carry our explicit Category column.
	if !strings.Contains(source, ".") {
		if kind := tableKind(source); kind != "" {
			return kind
		}
	} else {
		if kind := categoryNames[key(fields["category"])]; kind != "" {
			return kind
		}
		for _, column := range []string{"$table", "tablename", "sourcetable", "table", "type", "source", "category"} {
			if v := fields[column]; v != "" {
				if kind := tableKind(v); kind != "" {
					return kind
				}
			}
		}
	}
	if kind := classify(action); kind != "Other" {
		return kind
	}
	// A filename is a weak hint. Match only a complete table name, and
	// never let it override a recognized action in a mixed export.
	name := strings.TrimSuffix(strings.ToLower(source), ".gz")
	if base, ext, ok := strings.Cut(name, "."); ok && !strings.Contains(ext, ".") {
		if kind := tableKind(base); kind != "" {
			return kind
		}
	}
	return "Other"
}

func display(s string) string {
	r := []rune(s)
	if len(r) > 240 {
		return string(r[:239]) + "…"
	}
	return s
}

func Parse(raw []byte, source string) (Record, error) {
	var obj map[string]any
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	if !utf8.Valid(raw) || !json.Valid(raw) || d.Decode(&obj) != nil || len(obj) == 0 {
		return Record{}, errors.New("expected a JSON event object")
	}
	// The outer time is when Defender received the record. Use the event
	// properties for analysis and preserve the entire original envelope.
	if category, ok := obj["category"].(string); ok && strings.HasPrefix(category, "AdvancedHunting-") {
		body, ok := obj["properties"].(map[string]any)
		if !ok || len(body) == 0 {
			return Record{}, errors.New("missing Defender event properties")
		}
		source = strings.TrimPrefix(category, "AdvancedHunting-")
		obj = body
	}
	fields := map[string]string{}
	var portal bool
	for k, v := range obj {
		name := key(k)
		if portalObject(name) || strings.Contains(k, ".") {
			portal = true
		}
		switch x := v.(type) {
		case string:
			fields[name] = strings.TrimSpace(x)
		case json.Number:
			fields[name] = x.String()
		}
	}
	if portal {
		for _, field := range sourceFields(obj) {
			if field.Key != "" && fields[field.Key] == "" && strings.Contains(field.Name, ".") &&
				portalObject(key(strings.SplitN(field.Name, ".", 2)[0])) {
				fields[field.Key] = strings.TrimSpace(field.Value)
			}
		}
	}
	pick := func(names ...string) string {
		for _, k := range names {
			if v := fields[k]; v != "" {
				return display(v)
			}
		}
		return ""
	}
	var r Record
	r.Raw = string(raw)
	r.Source = source
	for _, k := range []string{"actiontimeisostring", "timestamp", "timestamputc", "timegenerated", "eventtime", "eventtimeutc", "actiontime", "actiontimeutc", "time", "datetime", "datetimeutc", "date", "timeutc", "createddatetime", "timecreated", "utctime"} {
		if fields[k] == "" {
			continue
		}
		if t, ok := stamp(fields[k]); ok {
			r.ticks = t.UnixNano()
			r.Time = t.Format(time.RFC3339Nano)
			break
		}
	}
	// Only the fields used by each table's scope predicate count as matches.
	if source == "AlertEvidence" {
		host, _, _ := strings.Cut(fields["devicename"], ".")
		r.identifiers = []string{host, fields["devicename"], fields["deviceid"], fields["accountupn"], fields["accountobjectid"]}
	} else if strings.HasPrefix(source, "Device") {
		host, _, _ := strings.Cut(fields["devicename"], ".")
		r.identifiers = []string{host, fields["devicename"], fields["deviceid"]}
	} else if source == "CloudAppEvents" {
		r.identifiers = []string{fields["accountid"], fields["accountobjectid"]}
	} else if strings.HasPrefix(source, "Identity") || source == "EntraIdSignInEvents" {
		r.identifiers = []string{fields["accountupn"], fields["accountobjectid"], fields["targetaccountupn"], fields["targetaccountobjectid"]}
	}
	r.Device = pick("devicename", "computerdnsname", "machinename", "hostname", "device", "computername", "computer", "devicednsname", "machine", "deviceid", "machineid")
	r.Account = pick("accountupn", "accountid", "userprincipalname", "upn", "accountname", "username", "user", "account", "initiatingprocessaccountupn", "initiatingprocessaccountname", "targetaccountupn", "targetaccountname", "accountdisplayname", "userid", "accountobjectid")
	action := pick("actiontype", "activitytype", "eventtype", "action", "activity", "eventname", "operationname", "operation", "type", "title", "event")
	// Our spreadsheet contains display text only. A readable label such as
	// "Scheduled task created" is not a task definition or a command line.
	if len(obj) == 8 && action != "" && tableKind(source) == "" && categoryNames[key(fields["category"])] != "" && isSpreadsheetSummary(fields) {
		r.Activity, r.Kind, r.Detail = action, categoryNames[key(fields["category"])], pick("details")
		return r, nil
	}
	wrapped := key(action) == "onecyber"
	if wrapped && fields["cyberactiontypetypename"] != "" {
		action = pick("cyberactiontypetypename")
	}
	action, r.task = taskEvent(action, fields, obj)
	if r.task == nil && (fields["eventid"] == "4688" || fields["eventid"] == "1") {
		f := sourceFields(obj)
		audit := fields["eventid"] == "4688" && f.value("newprocessname") != ""
		sysmon := fields["eventid"] == "1" && f.value("image") != "" && strings.Contains(strings.ToLower(f.value("providername", "provider", "channel")), "sysmon")
		if audit || sysmon {
			action = "ProcessCreated"
			fields["filename"] = f.value("newprocessname", "image")
			fields["parentprocessname"] = f.value("parentprocessname", "parentimage")
			fields["processcommandline"] = f.value("commandline")
			if sysmon && usableID(f.value("processguid")) {
				fields["processuniqueid"] = "guid:" + strings.ToLower(f.value("processguid"))
			}
			if r.Account == "" {
				r.Account = display(f.value("subjectusername", "user"))
			}
		}
	}
	if action == "" && source == "EntraIdSignInEvents" {
		action = "Entra sign-in"
	}
	if action == "" && (fields["eventid"] == "4104" || fields["eventid"] == "4103") {
		action = "Event " + fields["eventid"]
	}
	if action == "" && r.Time == "" && r.Device == "" && r.Account == "" {
		return Record{}, errors.New("no recognized event fields")
	}
	if action == "" {
		action = "Unspecified event"
	}
	r.Kind = eventKind(action, source, fields)
	if wrapped && tableKind(source) == "" && categoryNames[key(fields["category"])] == "" {
		r.Kind = portalCategory(action)
	}
	r.Activity = action
	if !strings.Contains(action, " ") && !strings.ContainsAny(action, "._-") {
		words := []rune(strings.ToLower(capitals.ReplaceAllString(action, "$1 $2")))
		words[0] = unicode.ToUpper(words[0])
		r.Activity = string(words)
	}
	switch r.Kind {
	case "Network":
		r.Detail = pick("remoteurl", "remoteip", "destinationipaddress", "destinationip", "url", "domainname", "ipaddress")
	case "Registry":
		r.Detail = pick("registrykey", "registryvaluename", "registryvaluedata")
	case "Sign-in":
		r.Detail = r.Account
	case "File", "Process":
		r.Detail = pick("filename", "processfilename", "targetfilename", "processname", "filepath", "folderpath")
	}
	if r.Detail == "" {
		r.Detail = pick("details", "description", "activitydetails", "eventdescription", "actiondescription", "eventdetails", "filename", "application", "objectname", "initiatingprocessfilename", "remoteip", "ipaddress", "targetaccountupn", "url", "processcommandline")
	}
	if r.task != nil {
		r.TaskName, r.TaskAction = r.task.preview()
		r.Detail = display(r.TaskName + " · " + r.TaskAction)
	}
	r.enrichContext(obj, fields)
	r.AlertID = pick("alertid")
	if r.AlertID != "" {
		r.Kind = "Alert"
		if title := pick("title", "alerttitle"); title != "" {
			r.Activity = title
		}
		r.Detail = pick("severity", "evidencerole", "entitytype")
	}
	return r, nil
}

func isSpreadsheetSummary(fields map[string]string) bool {
	for _, k := range []string{"timestamp", "actiontype", "category", "details", "devicename", "accountname", "source", "bookmarked"} {
		if _, ok := fields[k]; !ok {
			return false
		}
	}
	return true
}
