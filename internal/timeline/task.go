package timeline

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"regexp"
	"strings"
)

// ScheduledTask describes the definition recorded at this event. None of
// these fields establish that the task actually ran.
type ScheduledTask struct {
	Name, Path, URI, Description, RunAs string
	Actions                             []TaskAction
	Source, Warning                     string
}

type TaskAction struct {
	Kind, Command, Arguments, Directory string
	CommandLine, Script, ClassID, Data  string
}

const maxDefinition = 1 << 20
const unreadableTask = "The task definition is incomplete or unreadable. Check Raw JSON for the source fields."
const largeTask = "The task definition exceeds the 1 MiB display limit. Inspect the original record in Raw JSON."

type taskFields map[string]any

func (f taskFields) get(names ...string) any {
	for _, name := range names {
		if v := f[name]; v != nil {
			if s, ok := v.(string); !ok || strings.TrimSpace(s) != "" {
				return v
			}
		}
	}
	return nil
}

func (f taskFields) text(names ...string) string {
	s, _ := f.get(names...).(string)
	return s
}

// DeviceEvents can supply AdditionalFields as an object, an array or a
// string containing JSON. Also accept flattened CSV headings.
func normalizedTaskFields(obj map[string]any) taskFields {
	f := taskFields{}
	for k, v := range obj {
		n := key(k)
		if sub, ok := strings.CutPrefix(n, "additionalfields"); ok && sub != "" {
			if f[sub] == nil {
				f[sub] = v
			}
			continue
		}
		f[n] = v
	}
	return f
}

func decodeExtra(v any) any {
	for i := 0; i < 2; i++ {
		s, ok := v.(string)
		if !ok {
			break
		}
		s = strings.TrimSpace(s)
		if len(s) == 0 || len(s) > maxDefinition || !strings.ContainsRune("[{\"", rune(s[0])) {
			break
		}
		var decoded any
		d := json.NewDecoder(strings.NewReader(s))
		d.UseNumber()
		if d.Decode(&decoded) != nil || d.Decode(new(any)) != io.EOF {
			break
		}
		v = decoded
	}
	return v
}

func mergeTaskFields(fields taskFields, value any) {
	items, ok := value.([]any)
	if !ok {
		items = []any{value}
	}
	for _, item := range items {
		obj, ok := decodeExtra(item).(map[string]any)
		if !ok {
			continue
		}
		f := normalizedTaskFields(obj)
		if n := key(f.text("key", "name")); n != "" && f["value"] != nil {
			f = taskFields{n: f["value"]}
		}
		for name, v := range f {
			if fields.get(name) == nil {
				fields[name] = v
			}
		}
	}
}

func taskEvent(action string, fields map[string]string, obj map[string]any) (string, *ScheduledTask) {
	name := key(action)
	if name == "schtaskslaunch" || strings.HasPrefix(name, "scheduledtask") || strings.HasPrefix(name, "ascheduledtask") {
		return action, readScheduledTask(obj)
	}
	var activity string
	switch fields["eventid"] {
	case "4698":
		activity = "ScheduledTaskCreated"
	case "4699":
		activity = "ScheduledTaskDeleted"
	case "4700":
		activity = "ScheduledTaskEnabled"
	case "4701":
		activity = "ScheduledTaskDisabled"
	case "4702":
		activity = "ScheduledTaskUpdated"
	default:
		return action, nil
	}
	// Event IDs alone are ambiguous across providers. Check nested
	// EventData too, as its values may be objects rather than JSON strings.
	t := readScheduledTask(obj)
	if t.Name == "" && t.Source != "TaskContent" && t.Source != "TaskContentNew" &&
		!strings.EqualFold(fields["providername"], "Microsoft-Windows-Security-Auditing") {
		return action, nil
	}
	return activity, t
}

func readScheduledTask(obj map[string]any) *ScheduledTask {
	f := normalizedTaskFields(obj)
	t := &ScheduledTask{Actions: []TaskAction{}}
	groups := []string{"additionalfields", "eventdata"}
	switch portalAction(obj) {
	case "schtaskslaunch", "scheduledtaskcreated", "scheduledtaskupdated", "scheduledtaskmodified", "scheduledtaskdeleted", "scheduledtaskenabled", "scheduledtaskdisabled":
		groups = append(groups, "typeddetails")
	}
	for _, name := range groups {
		value := f[name]
		if s, ok := value.(string); ok && len(s) > maxDefinition {
			t.Warning = largeTask
			continue
		}
		decoded := decodeExtra(value)
		if s, ok := decoded.(string); ok && strings.HasPrefix(strings.TrimSpace(s), "{") {
			t.Warning = unreadableTask
		}
		if name == "typeddetails" {
			// A launch record may also describe the initiating command.
			// Promote only fields explicitly attributed to the task.
			typed := taskFields{}
			mergeTaskFields(typed, decoded)
			for k, v := range typed {
				if (strings.HasPrefix(k, "task") || strings.HasPrefix(k, "scheduledtask")) && f.get(k) == nil {
					f[k] = v
				}
			}
			continue
		}
		mergeTaskFields(f, decoded)
	}
	t.Name = f.text("taskname", "scheduledtaskname")
	t.Path = f.text("taskpath", "scheduledtaskpath")
	t.Description = f.text("taskdescription", "description")
	t.RunAs = f.text("taskrunas", "runas", "taskuserid")
	// New content wins on an update. Never substitute an old definition
	// when the updated one was supplied but is unreadable.
	for _, field := range []string{"TaskContentNew", "TaskContent", "TaskDefinition", "TaskXml", "ScheduledTaskContent", "ScheduledTaskXml", "ScheduledTaskDefinition"} {
		if v := f.get(key(field)); v != nil {
			t.Source = field
			if s, ok := v.(string); ok && len(s) > maxDefinition {
				t.Warning = largeTask
				return t
			}
			switch definition := decodeExtra(v).(type) {
			case string:
				if err := t.readXML(definition); err != nil {
					t.Warning = unreadableTask
				}
			case map[string]any:
				fields := normalizedTaskFields(definition)
				if task, ok := fields["task"].(map[string]any); ok {
					fields = normalizedTaskFields(task)
				}
				if t.Name == "" {
					t.Name = fields.text("taskname", "name")
				}
				if actions := fields.get("actions", "exec", "action"); actions != nil {
					t.readActions(actions)
				} else {
					t.readActions(map[string]any(fields))
				}
			default:
				t.Warning = unreadableTask
			}
			return t
		}
	}
	if actions := f.get("taskactions", "scheduledtaskactions", "actions"); actions != nil {
		t.Source = "Task actions"
		t.readActions(actions)
	} else {
		switch action := decodeExtra(f["taskaction"]).(type) {
		case map[string]any, []any:
			t.Source = "TaskAction"
			t.readActions(action)
		default:
			if a := actionFields(f); a.hasContent() {
				t.Source = "Task fields"
				t.Actions = append(t.Actions, a)
			}
		}
	}
	return t
}

// Only task-specific or explicit action fields can describe the target.
// ProcessCommandLine, FileName and InitiatingProcess* belong to event context.
func actionFields(f taskFields) TaskAction {
	return TaskAction{
		Kind:        "Exec",
		Command:     f.text("taskcommand", "taskexecutable", "taskexecutablepath", "scheduledtaskcommand", "command", "executable", "execute"),
		Arguments:   f.text("taskarguments", "taskcommandarguments", "arguments", "argument"),
		Directory:   f.text("taskworkingdirectory", "workingdirectory"),
		CommandLine: f.text("taskcommandline", "scheduledtaskcommandline", "taskaction"),
		Script:      f.text("taskscript", "taskscriptpath", "scriptpath", "script"),
	}
}

func (a TaskAction) hasContent() bool {
	return a.Command != "" || a.Arguments != "" || a.CommandLine != "" || a.Script != "" || a.Directory != ""
}

func (t *ScheduledTask) readActions(value any) {
	value = decodeExtra(value)
	if s, ok := value.(string); ok {
		s = strings.TrimSpace(s)
		if len(s) > maxDefinition {
			t.Warning = largeTask
			return
		}
		if strings.HasPrefix(s, "&lt;") {
			s = html.UnescapeString(s)
		}
		if strings.HasPrefix(s, "<") {
			if strings.HasPrefix(s, "<Actions") {
				s = "<Task>" + s + "</Task>"
			} else if strings.HasPrefix(s, "<Exec") {
				s = "<Task><Actions>" + s + "</Actions></Task>"
			}
			if err := t.readXML(s); err != nil {
				t.Warning = unreadableTask
			}
			return
		}
		if strings.HasPrefix(s, "[") || strings.HasPrefix(s, "{") {
			t.Warning = unreadableTask
			return
		}
	}
	if obj, ok := value.(map[string]any); ok {
		if exec := normalizedTaskFields(obj).get("exec"); exec != nil {
			value = exec
		}
	}
	entries, ok := value.([]any)
	if !ok {
		entries = []any{value}
	}
	for _, entry := range entries {
		var a TaskAction
		switch x := entry.(type) {
		case map[string]any:
			fields := normalizedTaskFields(x)
			if nested, ok := fields["exec"].(map[string]any); ok {
				fields = normalizedTaskFields(nested)
			}
			a = actionFields(fields)
			if a.CommandLine == "" {
				a.CommandLine = fields.text("commandline")
			}
		case string:
			a = TaskAction{Kind: "Exec", CommandLine: x}
		}
		if a.hasContent() {
			t.Actions = append(t.Actions, a)
		} else {
			t.Warning = unreadableTask
		}
	}
}

type taskDefinition struct {
	XMLName     xml.Name `xml:"Task"`
	URI         string   `xml:"RegistrationInfo>URI"`
	Description string   `xml:"RegistrationInfo>Description"`
	Principals  []struct {
		ID      string `xml:"id,attr"`
		UserID  string `xml:"UserId"`
		GroupID string `xml:"GroupId"`
	} `xml:"Principals>Principal"`
	Actions struct {
		Context string `xml:"Context,attr"`
		Items   []struct {
			XMLName                              xml.Name
			Command, Arguments, WorkingDirectory string
			ClassId, Data                        string
		} `xml:",any"`
	}
}

func (t *ScheduledTask) readXML(s string) error {
	s = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "\uFEFF"))
	if strings.HasPrefix(s, "&lt;") {
		s = html.UnescapeString(s)
	}
	d := xml.NewDecoder(strings.NewReader(s))
	// The JSON/CSV reader has already decoded the Windows Unicode text.
	d.CharsetReader = func(label string, input io.Reader) (io.Reader, error) {
		switch strings.ToLower(label) {
		case "utf-16", "utf-16le", "utf-16be":
			return input, nil
		}
		return nil, errors.New("unexpected task character set")
	}
	var def taskDefinition
	if err := d.Decode(&def); err != nil {
		return err
	}
	for {
		token, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		switch v := token.(type) {
		case xml.Comment:
			continue
		case xml.CharData:
			if strings.TrimSpace(string(v)) == "" {
				continue
			}
		}
		return errors.New("unexpected trailing task content")
	}
	t.URI = def.URI
	if def.Description != "" {
		t.Description = def.Description
	}
	for _, p := range def.Principals {
		if (def.Actions.Context != "" && p.ID == def.Actions.Context) || (def.Actions.Context == "" && len(def.Principals) == 1) {
			if p.UserID != "" {
				t.RunAs = p.UserID
			} else if p.GroupID != "" {
				t.RunAs = p.GroupID
			}
			break
		}
	}
	for _, x := range def.Actions.Items {
		a := TaskAction{Kind: x.XMLName.Local}
		switch a.Kind {
		case "Exec":
			a.Command, a.Arguments, a.Directory = x.Command, x.Arguments, x.WorkingDirectory
			if a.Command == "" {
				t.Warning = unreadableTask
			}
		case "ComHandler":
			a.ClassID, a.Data = x.ClassId, x.Data
		}
		t.Actions = append(t.Actions, a)
	}
	return nil
}

// Shorten file references only in the list. An argument can name a
// script without proving it ran. The inspector preserves the entire string.
var argumentToken = regexp.MustCompile(`"[^"\r\n]*"|'[^'\r\n]*'|[^\s"']+`)

func taskBase(s string) string {
	s = strings.Trim(s, "'\"")
	return s[strings.LastIndexAny(s, "\\/")+1:]
}

func scriptReference(args string) string {
	for _, token := range argumentToken.FindAllString(args, 32) {
		file := taskBase(token)
		if dot := strings.LastIndexByte(file, '.'); dot > 0 {
			switch strings.ToLower(file[dot:]) {
			case ".ps1", ".cmd", ".bat", ".vbs", ".vbe", ".js", ".jse", ".wsf", ".py", ".pyw", ".sh", ".rb", ".pl":
				return file
			}
		}
	}
	return ""
}

func (t *ScheduledTask) preview() (string, string) {
	name := t.Name
	if name == "" {
		name = t.URI
	}
	if name == "" {
		name = t.Path
	}
	if name == "" {
		name = "Task name not recorded"
	}
	target := "Action not recorded"
	if t.Warning != "" {
		target = "Review task definition"
	}
	if len(t.Actions) > 0 {
		a := t.Actions[0]
		switch {
		case a.Command != "":
			target = taskBase(a.Command)
			if script := scriptReference(a.Arguments); script != "" {
				target += " · " + script
			} else if a.Arguments != "" {
				target += " " + a.Arguments
			}
		case a.CommandLine != "":
			target = a.CommandLine
		case a.Script != "":
			target = a.Script
		case a.Kind == "ComHandler":
			target = "COM handler " + a.ClassID
		case a.Kind != "Exec":
			target = a.Kind
		}
		if len(t.Actions) > 1 {
			target = fmt.Sprintf("%d actions · %s", len(t.Actions), target)
		}
	}
	return display(name), display(target)
}

func (t *ScheduledTask) searchText() string {
	values := []string{t.Name, t.Path, t.URI, t.Description, t.RunAs}
	for _, a := range t.Actions {
		values = append(values, a.Command, a.Arguments, a.Directory, a.CommandLine, a.Script, a.ClassID, a.Data)
	}
	return strings.Join(values, "\n")
}
