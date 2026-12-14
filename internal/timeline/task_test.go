package timeline

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"html"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const sparseTask = `{"AccountName":"j.taylor","ActionType":"ScheduledTaskCreated","Description":"Daily sync","DeviceName":"FIN-024","InitiatingProcessFileName":"explorer.exe","InitiatingProcessId":6843,"ReportId":2175,"Sample":true,"Timestamp":"2026-06-18T23:18:56.566Z"}`

const taskXML = `<?xml version="1.0" encoding="UTF-16"?>
<Task xmlns="http://schemas.microsoft.com/windows/2004/02/mit/task">
 <RegistrationInfo><URI>\Reports\Daily</URI><Description>Report &amp; review</Description></RegistrationInfo>
 <Principals><Principal id="Reader"><UserId>EXAMPLE\analyst</UserId></Principal></Principals>
 <Actions Context="Reader">
  <Exec><Command>C:\Apps\Report Tools\runner.exe</Command><Arguments>"C:\Reports\A &amp; B.py" --team "Sales"</Arguments><WorkingDirectory>C:\Reports</WorkingDirectory></Exec>
  <ComHandler><ClassId>{example}</ClassId><Data>Local report</Data></ComHandler>
  <Exec><Command>viewer.exe</Command></Exec>
 </Actions>
</Task>`

func taskRecord(t *testing.T, extra any) Record {
	t.Helper()
	data, err := json.Marshal(map[string]any{
		"ActionType": "ScheduledTaskCreated", "AdditionalFields": extra,
		"InitiatingProcessFileName": "explorer.exe", "InitiatingProcessCommandLine": "creator.exe",
		"ProcessCommandLine": "registration.exe", "Timestamp": "2026-06-18T23:18:56.566Z",
	})
	if err != nil {
		t.Fatal(err)
	}
	rec, err := Parse(data, "DeviceEvents")
	if err != nil {
		t.Fatal(err)
	}
	return rec
}

func TestSparseTaskDoesNotInventAnAction(t *testing.T) {
	rec, err := Parse([]byte(sparseTask), "Sample data")
	if err != nil || rec.task == nil || rec.task.Name != "" || rec.task.Description != "Daily sync" ||
		len(rec.task.Actions) != 0 || strings.Contains(rec.Detail, "explorer") || rec.Raw != sparseTask {
		t.Fatal("description and initiating process must stay separate from the scheduled action", rec, err)
	}
}

func TestTaskDefinitions(t *testing.T) {
	obj := map[string]string{"TaskName": "\\Reports\\Daily", "TaskContent": taskXML}
	raw, _ := json.Marshal(obj)
	for _, extra := range []any{
		obj, string(raw), []any{obj},
		[]any{map[string]string{"Name": "TaskName", "Value": "\\Reports\\Daily"}, map[string]string{"Key": "TaskContent", "Value": html.EscapeString(taskXML)}},
	} {
		rec := taskRecord(t, extra)
		task := rec.task
		if task == nil || task.Name != "\\Reports\\Daily" || task.RunAs != "EXAMPLE\\analyst" || task.Description != "Report & review" || len(task.Actions) != 3 || task.Warning != "" {
			t.Fatalf("did not recover the task definition: %+v", task)
		}
		first := task.Actions[0]
		if first.Command != "C:\\Apps\\Report Tools\\runner.exe" || first.Arguments != "\"C:\\Reports\\A & B.py\" --team \"Sales\"" || first.Directory != "C:\\Reports" ||
			task.Actions[1].ClassID != "{example}" || task.Actions[1].Data != "Local report" || task.Actions[2].Command != "viewer.exe" ||
			!strings.Contains(rec.Detail, "runner.exe") || strings.Contains(rec.Detail, "creator.exe") {
			t.Fatal("action order or content lost", task.Actions, rec.Detail)
		}
	}
}

func TestTaskSearchAndEvidence(t *testing.T) {
	db := workspace(t)
	long := strings.Repeat("ab", 320) + " tail"
	rec := taskRecord(t, map[string]string{"TaskName": "\\Reports\\Daily", "TaskContent": strings.Replace(taskXML, "--team", long+" --team", 1)})
	ctx := t.Context()
	if err := db.Batch(ctx, func(add Insert) error { return add(rec) }); err != nil {
		t.Fatal(err)
	}
	db.AddSource(Source{Name: "DeviceEvents", Rows: 1})
	if err := db.SetBounds(); err != nil {
		t.Fatal(err)
	}
	verify := func(s *Store) {
		t.Helper()
		for _, q := range []string{"scheduled task created", "\\Reports\\Daily", "C:\\Apps\\Report Tools\\runner.exe", "C:\\Reports\\A & B.py", "viewer.exe", long} {
			p, err := s.Query(ctx, Filter{Search: q, Size: 20})
			if err != nil || len(p.Events) != 1 || p.Total != 1 || p.Events[0].TaskName != "\\Reports\\Daily" || !strings.Contains(p.Events[0].TaskAction, "runner.exe") || p.Events[0].SHA256 != fmt.Sprintf("%x", sha256.Sum256([]byte(rec.Raw))) {
				t.Fatal("task preview, search or hash changed", q, err, p.Events)
			}
		}
		got, err := s.Inspect(1)
		if err != nil || got.Raw != rec.Raw || got.Task == nil || len(got.Task.Actions) != 3 || !strings.Contains(got.Task.Actions[0].Arguments, long) {
			t.Fatal("missing evidence or truncated arguments", err)
		}
		if _, err = s.Inspect(2); err == nil {
			t.Fatal("missing event must report an error")
		}
	}
	verify(db)
	if runtime.GOOS == "windows" {
		path := filepath.Join(t.TempDir(), "task.tdcase")
		if err := db.Save(ctx, path); err != nil {
			t.Fatal(err)
		}
		reopened := workspace(t)
		if err := reopened.Load(ctx, path); err != nil {
			t.Fatal(err)
		}
		verify(reopened)
	}
}

func TestChangedTaskAndIncompleteDefinitions(t *testing.T) {
	r := taskRecord(t, map[string]string{"TaskName": "Daily", "TaskContent": taskXML, "TaskContentNew": "<Task><Actions><Exec><Command>new.exe</Command></Exec></Actions></Task>"})
	if len(r.task.Actions) != 1 || r.task.Actions[0].Command != "new.exe" || r.task.Source != "TaskContentNew" {
		t.Fatal("did not use the updated action", r.task)
	}
	for _, value := range []string{"<Task><Actions><Exec><Command>wrong.exe</Command>", taskXML + "<Task/>", "<Unrelated/>", strings.Repeat("x", maxDefinition+1)} {
		r := taskRecord(t, map[string]string{"TaskName": "Daily", "TaskContent": taskXML, "TaskContentNew": value})
		if r.task.Name != "Daily" || r.task.Warning == "" || len(r.task.Actions) != 0 {
			t.Fatal("bad definition must not be replaced by the old action", r.task)
		}
	}
	ordinary, err := Parse([]byte(`{"ActionType":"ProcessCreated","FileName":"test.exe","TaskName":"unrelated","Command":"example"}`), "DeviceProcessEvents")
	if err != nil || ordinary.task != nil || ordinary.Detail != "test.exe" {
		t.Fatal("non-task event changed", ordinary, err)
	}
}

func TestTaskSamples(t *testing.T) {
	db := workspace(t)
	if err := db.Sample(t.Context()); err != nil {
		t.Fatal(err)
	}
	sparse, err := db.Inspect(2175)
	if err != nil || sparse.Raw != sparseTask || sparse.Task == nil || sparse.Task.Name != "" || len(sparse.Task.Actions) != 0 {
		t.Fatal("original sparse sample changed", sparse.Raw, err)
	}
	script, err := db.Inspect(2176)
	if err != nil || script.Task == nil || script.Task.Name != "\\Contoso\\Inventory report" || len(script.Task.Actions) != 1 || !strings.Contains(script.Task.Actions[0].Arguments, "Inventory report.py") {
		t.Fatal("script sample missing", script, err)
	}
}

func TestDirectAndStructuredTaskActions(t *testing.T) {
	examples := []any{
		map[string]any{"TaskName": "Example", "TaskCommand": "runner.exe", "TaskArguments": "--daily"},
		map[string]any{"TaskName": "Example", "TaskActions": []any{map[string]any{"Execute": "runner.exe", "Argument": "--daily"}}},
		map[string]any{"TaskName": "Example", "TaskContent": map[string]any{"Actions": map[string]any{"Exec": map[string]any{"Command": "runner.exe", "Arguments": "--daily"}}}},
	}
	for _, fields := range examples {
		rec := taskRecord(t, fields)
		if rec.task.Name != "Example" || len(rec.task.Actions) != 1 || rec.task.Actions[0].Command != "runner.exe" || rec.task.Actions[0].Arguments != "--daily" {
			t.Fatal("missing structured action", rec.task)
		}
	}
}

func TestWindowsTaskImportAndUpdate(t *testing.T) {
	db := workspace(t)
	dir := t.TempDir()
	created := testFile(t, dir, "created.csv", "Time Generated,Event ID,Task Name,Task Content\n2026-06-18T22:00:00Z,4698,\\Finance\\Report,<Task><Actions><Exec><Command>old.exe</Command></Exec></Actions></Task>\n")
	updated := testFile(t, dir, "updated.jsonl", `{"Timestamp":"2026-06-18T22:05:00Z","EventID":4702,"EventData":{"TaskName":"\\Finance\\Report","TaskContent":"<Task><Actions><Exec><Command>old.exe</Command></Exec></Actions></Task>","TaskContentNew":"<Task><Actions><Exec><Command>updated.exe</Command><Arguments>--format csv</Arguments></Exec></Actions></Task>"}}`)
	if err := db.Import(t.Context(), []string{created, updated}, sink); err != nil {
		t.Fatal(err)
	}
	page, err := db.Query(t.Context(), Filter{Search: "\\Finance\\Report", Size: 10})
	if err != nil || page.Total != 2 || page.Events[0].Activity != "Scheduled task updated" || page.Events[0].TaskAction != "updated.exe --format csv" || page.Events[1].TaskAction != "old.exe" {
		t.Fatal("unexpected imported task history", page.Events, err)
	}
	other, err := Parse([]byte(`{"ActionType":"Unrelated","EventID":4698,"EventData":{"Command":"example"}}`), "custom")
	if err != nil || other.task != nil {
		t.Fatal("event ID collision", err)
	}
}

func TestTaskWindowAndRollback(t *testing.T) {
	db := workspace(t)
	rec := taskRecord(t, map[string]any{"TaskName": "\\Daily", "TaskAction": map[string]string{"CommandLine": "run report", "Script": "report.py"}})
	if rec.task == nil || len(rec.task.Actions) != 1 || rec.task.Actions[0].CommandLine != "run report" || rec.task.Actions[0].Script != "report.py" {
		t.Fatal(rec.task)
	}
	ctx := t.Context()
	from, _ := stamp("2026-06-18T23:00:00Z")
	to, _ := stamp("2026-06-19T00:00:00Z")
	if err := db.AddWindow(ctx, from, to, "DeviceEvents", [][]byte{[]byte(rec.Raw), []byte("{}")}); err == nil {
		t.Fatal("accepted invalid record")
	}
	if err := db.AddWindow(ctx, from, to, "DeviceEvents", [][]byte{[]byte(rec.Raw)}); err != nil {
		t.Fatal(err)
	}
	if err := db.AddWindow(ctx, from, to, "DeviceEvents", [][]byte{[]byte(rawSample)}); err == nil {
		t.Fatal("accepted out-of-window event")
	}
	event, err := db.Inspect(1)
	if err != nil || event.Task == nil || event.Task.Actions[0].Script != "report.py" || db.Info.Rows != 1 {
		t.Fatal(event, err)
	}
}

func TestTaskActionFormatsAndPartialFields(t *testing.T) {
	for _, v := range []string{"<Actions><Exec><Command>report.exe</Command></Exec></Actions>", "<Exec><Command>report.exe</Command></Exec>"} {
		r := taskRecord(t, map[string]any{"TaskName": "Daily", "TaskActions": v})
		if len(r.task.Actions) != 1 || r.task.Actions[0].Command != "report.exe" || r.task.Actions[0].CommandLine != "" {
			t.Fatal("XML was displayed as an executable", r.task)
		}
	}
	r := taskRecord(t, map[string]any{"TaskName": "Daily", "TaskActions": "[{"})
	if len(r.task.Actions) != 0 || r.task.Warning == "" {
		t.Fatal("malformed action shown as a command", r.task)
	}
	r = taskRecord(t, map[string]any{"TaskName": "Daily"})
	if len(r.task.Actions) != 0 || r.task.Name != "Daily" || r.TaskAction != "Action not recorded" {
		t.Fatal(r.task)
	}
	r = taskRecord(t, map[string]any{"TaskContent": taskXML})
	if r.task.Name != "" || r.task.URI != "\\Reports\\Daily" || !strings.Contains(r.TaskAction, "A & B.py") {
		t.Fatal(r.task, r.TaskAction)
	}
}
