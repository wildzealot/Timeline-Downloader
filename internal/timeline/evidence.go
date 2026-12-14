package timeline

import (
	"database/sql"
	"encoding/json"
	"sort"
	"strconv"
	"strings"
)

// SourceField keeps the original field name and exact integer/text values.
// The table normalizes only the lookup key, never the recorded value.
type SourceField struct {
	Key, Name, Value string
	Null             bool `json:",omitempty"`
}

type fieldList []SourceField

func (f fieldList) value(keys ...string) string {
	for _, k := range keys {
		for _, item := range f {
			if item.Key == k && item.Value != "" {
				return item.Value
			}
		}
	}
	return ""
}

func valueText(value any) string {
	switch v := value.(type) {
	case string:
		return v
	case json.Number:
		return v.String()
	case bool:
		return strconv.FormatBool(v)
	default:
		b, _ := json.Marshal(value)
		return string(b)
	}
}

func sourceField(k, path string, value any, eligible bool) SourceField {
	// Preserve unknown structures and nulls in Fields without treating
	// them as a command line, identity or reference in the overview.
	switch value.(type) {
	case nil, []any, map[string]any:
		eligible = false
	}
	if !eligible {
		k = ""
	}
	return SourceField{Key: k, Name: path, Value: valueText(value), Null: value == nil}
}

func propertyBag(k string) bool {
	return k == "additionalfields" || k == "eventdata" || k == "additionaleventdata" || k == "properties"
}

// Keep source paths visible. Helpers for the overview prefer a field on
// the event itself over the same name inside an extra property bag.
func sourceFields(obj map[string]any) fieldList {
	result := fieldList{}
	var portal bool
	var action string
	var walk func(map[string]any, string, int, bool)
	walk = func(m map[string]any, prefix string, depth int, eligible bool) {
		names := make([]string, 0, len(m))
		for name := range m {
			names = append(names, name)
		}
		sort.Strings(names)
		var nested fieldList
		for _, name := range names {
			v := m[name]
			k := key(name)
			path := prefix + name
			isPortal := depth == 0 && portalObject(k)
			if depth == 0 && !portal && (isPortal || strings.Contains(name, ".")) {
				portal, action = true, portalAction(obj)
			}
			if depth < 3 {
				if propertyBag(k) || isPortal {
					v = decodeExtra(v)
				}
				if child, ok := v.(map[string]any); ok && len(child) > 0 {
					walk(child, path+".", depth+1, eligible && propertyBag(k))
					continue
				}
				if list, ok := v.([]any); ok && len(list) > 0 && propertyBag(k) {
					for i, element := range list {
						item := path + "[" + strconv.Itoa(i) + "]"
						if child, ok := decodeExtra(element).(map[string]any); ok && len(child) > 0 {
							pair := normalizedTaskFields(child)
							if label := pair.text("key", "name"); label != "" && pair["value"] != nil && len(child) == 2 {
								nested = append(nested, sourceField(key(label), item+"."+label, pair["value"], eligible))
							} else {
								walk(child, item+".", depth+1, eligible)
							}
						} else {
							nested = append(nested, sourceField(k, item, element, eligible))
						}
					}
					continue
				}
			}
			if depth == 0 {
				for _, group := range []string{"additionalfields", "eventdata", "additionaleventdata"} {
					if sub, ok := strings.CutPrefix(k, group); ok && sub != "" {
						k = sub
						break
					}
				}
			}
			if portal && strings.Contains(path, ".") && (!eligible || depth == 0) {
				if mapped := portalFieldKey(path, action); mapped != "" {
					switch v.(type) {
					case string, json.Number:
						nested = append(nested, sourceField(mapped, path, v, true))
						continue
					}
				}
			}
			nested = append(nested, sourceField(k, path, v, eligible))
		}
		result = append(result, nested...)
	}
	walk(obj, "", 0, true)
	sort.SliceStable(result, func(i, j int) bool {
		return strings.Count(result[i].Name, ".") < strings.Count(result[j].Name, ".")
	})
	return result
}

func decodeFields(raw string) (fieldList, error) {
	var obj map[string]any
	d := json.NewDecoder(strings.NewReader(raw))
	d.UseNumber()
	if err := d.Decode(&obj); err != nil {
		return nil, err
	}
	return sourceFields(obj), nil
}

// A process reference is scoped to an exact device and a stable process
// identifier. PIDs, filenames and nearby timestamps never establish a link.
type eventRef struct{ kind, host, id string }

func eventHost(deviceID, name string) string {
	if usableID(deviceID) {
		return "id:" + strings.ToLower(deviceID)
	}
	if usableID(name) && len([]rune(name)) < 240 {
		return "name:" + strings.ToLower(name)
	}
	return ""
}

func usableID(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "0", "-", "unknown", "n/a", "null", "00000000-0000-0000-0000-000000000000", "{00000000-0000-0000-0000-000000000000}":
		return false
	}
	return true
}

var scriptKeys = []string{"scriptblocktext", "scriptblock", "powershellscriptblocktext", "powershellscriptblock", "scriptcontent", "scripttext", "amsiscriptcontent"}

func (r *Record) enrichContext(obj map[string]any, fields map[string]string) {
	action := key(r.Activity)
	host := eventHost(fields["deviceid"], r.Device)
	if r.Kind == "Process" && action == "processcreated" && host != "" && usableID(fields["processuniqueid"]) {
		r.ref = eventRef{"process", host, fields["processuniqueid"]}
	}
	if r.task != nil {
		return
	}
	initiator := fields["initiatingprocessfilename"]
	switch {
	// Process and script fields can describe the initiator of a different
	// activity. Keep that activity's category and event-specific context.
	case r.Kind == "Registry":
		r.Context = join(fields["registryvaluename"], fields["registryvaluedata"], initiator)
	case r.Kind == "Network":
		r.Context = join(fields["protocol"], fields["remoteport"], initiator)
	case r.Kind == "Sign-in":
		r.Context = join(fields["logontype"], fields["remoteip"], fields["failurereason"])
	case r.Kind == "File":
		r.Context = join(initiator, fields["folderpath"])
	case r.Kind == "Alert" || (r.Kind == "Other" && key(fields["category"]) == "other"):
		r.Context = initiator
	case action == "processcreated":
		if initiator == "" {
			initiator = fields["parentprocessname"]
		}
		if initiator != "" {
			r.Context = "Parent · " + initiator
		}
		if line := fields["processcommandline"]; line != "" {
			if r.Context != "" {
				r.Context += " · "
			}
			r.Context += line
		}
	case strings.Contains(action, "powershell") || strings.Contains(action, "script") || fields["eventid"] == "4104" ||
		fields["eventid"] == "4103" || fields["scriptblocktext"] != "" || fields["scriptblockid"] != "" ||
		fields["powershellcommand"] != "" || fields["powershellcommandline"] != "" || fields["amsiscriptcontent"] != "" ||
		fields["powershellscriptblocktext"] != "" || fields["powershellscriptblock"] != "" || fields["scriptblock"] != "":
		f := sourceFields(obj)
		block := f.value(scriptKeys...)
		command := f.value("powershellcommand", "powershellcommandline", "command", "commandline", "commandinvocation", "processcommandline")
		provider := strings.ToLower(f.value("providername", "provider", "channel"))
		if action == "powershellcommand" {
			r.Activity = "PowerShell command"
		} else if action == "powershellscriptblock" || fields["eventid"] == "4104" && ((provider == "" && block != "") || strings.Contains(provider, "powershell")) {
			r.Activity = "PowerShell script block"
		} else if fields["eventid"] == "4103" && strings.Contains(provider, "powershell") {
			r.Activity = "PowerShell module logging"
		}
		if block != "" || command != "" || strings.Contains(strings.ToLower(r.Activity), "powershell") {
			r.Kind = "Process"
			if command != "" {
				r.Detail = display(command)
			} else if action == "powershellcommand" {
				r.Detail = "Command not recorded"
			} else if payload := f.value("payload"); payload != "" {
				r.Detail = display(payload)
			}
			if block != "" {
				r.Detail = strings.Join(strings.Fields(display(block)), " ")
				if part := f.value("messagenumber"); part != "" && f.value("messagetotal") != "" {
					r.Context = "Part " + part + " of " + f.value("messagetotal")
				}
				id := f.value("scriptblockid")
				if usableID(id) && host != "" {
					r.ref = eventRef{"script", host, strings.ToLower(id)}
				}
			}
			if path := f.value("scriptpath", "path", "scriptname"); path != "" {
				r.Context = join(r.Context, path)
			}
			r.Context = join(r.Context, initiator)
		}
	default:
		if initiator != r.Detail {
			r.Context = initiator
		}
	}
	r.Context = display(r.Context)
}

type BlockAssembly struct {
	Text, Notice string
	Records      []int64
}

// Resolve the same parent for the timeline and the process tree. Keep
// only the few keys needed to resolve a page of process references.
type processReference struct{ host, unique, pid, image string }

func (f fieldList) processReference(device, activity string) processReference {
	ref := processReference{
		host:   eventHost(f.value("deviceid"), device),
		unique: f.value("initiatingprocessuniqueid"),
		pid:    f.value("initiatingprocessid"),
		image:  f.value("initiatingprocessfilename", "initiatingprocessname"),
	}
	if key(activity) == "processcreated" {
		if ref.unique == "" {
			ref.unique = f.value("parentprocessuniqueid")
			if guid := f.value("parentprocessguid"); ref.unique == "" && usableID(guid) {
				ref.unique = "guid:" + strings.ToLower(guid)
			}
		}
		if ref.pid == "" {
			ref.pid = f.value("parentprocessid", "parentid", "creatorprocessid")
			if ref.pid == "" && f.value("eventid") == "4688" {
				ref.pid = f.value("processid")
			}
		}
		if ref.image == "" {
			ref.image = f.value("parentprocessfilename", "parentprocessname", "parentimage", "creatorprocessname")
		}
	}
	return ref
}

func (s *Store) resolveProcess(id int64, ref processReference) (int64, error) {
	if ref.host == "" || !usableID(ref.unique) {
		return 0, nil
	}
	// Suppress ambiguous, self-referential, undated and later matches.
	var linked int64
	var raw string
	err := s.db.QueryRow(`SELECT p.id,p.raw FROM events p JOIN events e ON e.id=?
		WHERE p.id=(SELECT min(record_id) FROM event_refs
		WHERE ref_kind='process' AND host=? AND ref=? HAVING count(*)=1)
		AND p.id<>e.id AND p.stamp<=e.stamp`, id, ref.host, ref.unique).Scan(&linked, &raw)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	candidate, err := decodeFields(raw)
	if err != nil {
		return 0, err
	}
	pid := candidate.value("newprocessid", "processid")
	name := candidate.value("filename", "processfilename", "newprocessname", "image")
	if (ref.pid != "" && pid != "" && ref.pid != pid) ||
		(ref.image != "" && name != "" && !strings.EqualFold(taskBase(ref.image), taskBase(name))) {
		return 0, nil
	}
	return linked, nil
}

func (s *Store) inspectLinks(id int64, device, activity string, result *Inspection) error {
	f := fieldList(result.Fields)
	ref := f.processReference(device, activity)
	related, err := s.resolveProcess(id, ref)
	if err != nil {
		return err
	}
	result.RelatedID = related
	host := ref.host
	totalText, partText := f.value("messagetotal"), f.value("messagenumber")
	if totalText == "" && partText == "" {
		return nil
	}
	if f.value(scriptKeys...) == "" {
		return nil
	}
	if totalText == "1" && partText == "1" {
		return nil
	}
	out := &BlockAssembly{Notice: "Only this fragment is shown. A complete, unambiguous set of parts from the same device is required."}
	result.Assembly = out
	total, err := strconv.Atoi(totalText)
	block := strings.ToLower(f.value("scriptblockid"))
	if err != nil || total < 2 || total > 512 || !usableID(block) || host == "" {
		return nil
	}
	rows, err := s.db.Query("SELECT record_id,raw FROM event_refs JOIN events ON id=record_id WHERE ref_kind='script' AND host=? AND ref=? LIMIT ?", host, block, total+1)
	if err != nil {
		return err
	}
	defer rows.Close()
	parts, records := make([]string, total), make([]int64, total)
	count, size := 0, 0
	metadata := map[string]string{}
	found := false
	for rows.Next() {
		var rid int64
		var raw string
		if err := rows.Scan(&rid, &raw); err != nil {
			return err
		}
		one, err := decodeFields(raw)
		if err != nil {
			return err
		}
		n, err := strconv.Atoi(one.value("messagenumber"))
		if err != nil || n < 1 || n > total || records[n-1] != 0 || one.value("messagetotal") != totalText {
			return nil
		}
		// Do not combine separate captures which disagree on the origin
		// or type of the text, even if they reused a block identifier.
		for label, v := range map[string]string{
			"path":     one.value("scriptpath", "path", "scriptname"),
			"provider": one.value("providername", "provider"),
			"runspace": one.value("runspaceid"),
			"process":  one.value("initiatingprocessuniqueid"),
		} {
			if v != "" {
				if old := metadata[label]; old != "" && !strings.EqualFold(old, v) {
					return nil
				}
				metadata[label] = v
			}
		}
		for _, k := range scriptKeys {
			if one.value(k) != "" {
				if old := metadata["field"]; old != "" && old != k {
					return nil
				}
				metadata["field"] = k
				break
			}
		}
		text := one.value(scriptKeys...)
		size += len(text)
		if text == "" || size > 2<<20 {
			return nil
		}
		parts[n-1], records[n-1] = text, rid
		count++
		found = found || rid == id
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if found && count == total {
		out.Text = strings.Join(parts, "")
		out.Records = records
		out.Notice = ""
	}
	return nil
}
