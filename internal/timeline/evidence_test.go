package timeline

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func evidenceRecords(t *testing.T, events ...map[string]any) *Store {
	t.Helper()
	db := workspace(t)
	err := db.Batch(t.Context(), func(add Insert) error {
		for i, obj := range events {
			if obj["Timestamp"] == nil {
				obj["Timestamp"] = fmt.Sprintf("2026-06-18T01:00:%02dZ", i)
			}
			raw, err := json.Marshal(obj)
			if err != nil {
				return err
			}
			row, err := Parse(raw, "DeviceEvents")
			if err != nil {
				return err
			}
			if err = add(row); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	db.AddSource(Source{Name: "DeviceEvents", Rows: len(events)})
	if err = db.SetBounds(); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestProcessReferenceRequiresUniqueDeviceAndTime(t *testing.T) {
	parent := func(host, at string) map[string]any {
		return map[string]any{"Timestamp": at, "DeviceName": host, "ActionType": "ProcessCreated", "FileName": "parent.exe", "ProcessId": 42, "ProcessUniqueId": json.Number("9200000000000000123")}
	}
	child := map[string]any{"Timestamp": "2026-06-18T01:20:00Z", "DeviceName": "client.example", "ActionType": "ProcessCreated", "FileName": "reader.exe", "InitiatingProcessId": 42, "InitiatingProcessFileName": "parent.exe", "InitiatingProcessUniqueId": "9200000000000000123"}
	before, after := "2026-06-18T01:00:00Z", "2026-06-18T01:30:00Z"
	host := "CLIENT.EXAMPLE"
	for _, tc := range []struct {
		name string
		want int64
		rows []map[string]any
	}{
		{"match", 1, []map[string]any{parent(host, before), parent("different", before), child}},
		{"later", 0, []map[string]any{parent(host, after), child}},
		{"ambiguous", 0, []map[string]any{parent(host, before), parent(host, before), child}},
		{"same PID on different device", 0, []map[string]any{parent("client", before), child}},
	} {
		db := evidenceRecords(t, tc.rows...)
		d, err := db.Inspect(int64(len(tc.rows)))
		if err != nil || d.RelatedID != tc.want {
			t.Fatal(tc.name, d.RelatedID, err)
		}
	}
	delete(child, "InitiatingProcessUniqueId")
	db := evidenceRecords(t, parent(host, before), child)
	d, err := db.Inspect(2)
	if err != nil || d.RelatedID != 0 {
		t.Fatal("PID alone linked a process", err)
	}
}

func TestPowerShellFragments(t *testing.T) {
	fragment := func(host string, n, total int, script string) map[string]any {
		return map[string]any{"DeviceName": host, "EventID": 4104, "EventData": map[string]any{"ScriptBlockId": "example-block", "MessageNumber": n, "MessageTotal": total, "ScriptBlockText": script}}
	}
	a, b := fragment("one", 1, 2, "  Write-Output "), fragment("one", 2, 2, "'example'\r\n")
	for _, tc := range []struct {
		name string
		rows []map[string]any
		ok   bool
	}{
		{"out of order", []map[string]any{b, a}, true},
		{"other device ignored", []map[string]any{a, fragment("two", 1, 2, "bad"), b}, true},
		{"other device missing", []map[string]any{a, fragment("two", 2, 2, "bad")}, false},
		{"missing", []map[string]any{a}, false},
		{"duplicate", []map[string]any{a, b, a}, false},
		{"conflict", []map[string]any{a, b, fragment("one", 1, 2, "different")}, false},
		{"inconsistent totals", []map[string]any{a, fragment("one", 2, 3, "bad")}, false},
		{"invalid number", []map[string]any{a, fragment("one", 3, 2, "bad")}, false},
		{"no device", []map[string]any{fragment("", 1, 2, "One"), fragment("", 2, 2, "Two")}, false},
	} {
		db := evidenceRecords(t, tc.rows...)
		got, err := db.Inspect(1)
		if err != nil || got.Assembly == nil {
			t.Fatal(tc.name, err)
		}
		if tc.ok {
			if got.Assembly.Text != "  Write-Output 'example'\r\n" || got.Assembly.Notice != "" || len(got.Assembly.Records) != 2 {
				t.Fatal(tc.name, got.Assembly)
			}
			if tc.name == "out of order" && got.Assembly.Records[0] != 2 {
				t.Fatal("incorrect source order")
			}
		} else if got.Assembly.Notice == "" || got.Assembly.Text != "" {
			t.Fatal("unexpected combined block", tc.name)
		}
	}
}

func TestAdditionalFieldsKeepCommandAndBlockSeparate(t *testing.T) {
	const command = "Write-Output \"quarterly\""
	const block = "  $label = 'quarterly'\r\nWrite-Output $label\n"
	metadata, _ := json.Marshal(map[string]any{"Command": command, "ScriptBlockText": block, "ScriptBlockId": "single", "Path": "C:\\Reports\\Review.ps1", "JobId": json.Number("9100000000000222333"), "TestFlag": false, "ErrorCount": 0})
	db := evidenceRecords(t, map[string]any{"ActionType": "PowerShellCommand", "AdditionalFields": string(metadata), "InitiatingProcessFileName": "pwsh.exe", "ProcessCommandLine": "pwsh.exe -File Review.ps1"})
	got, err := db.Inspect(1)
	f := fieldList(got.Fields)
	if err != nil || f.value("command") != command || f.value("scriptblocktext") != block || f.value("jobid") != "9100000000000222333" || f.value("testflag") != "false" || f.value("errorcount") != "0" || got.Assembly != nil {
		t.Fatal(f, err)
	}
	for _, q := range []string{command, block, "C:\\Reports\\Review.ps1"} {
		page, err := db.Query(t.Context(), Filter{Search: q, Size: 5})
		if err != nil || page.Total != 1 || !strings.Contains(page.Events[0].Context, "Review.ps1") {
			t.Fatal(q, err, page.Events)
		}
	}
}

func TestFieldsPreserveMissingValuesAndSeparateOtherObjects(t *testing.T) {
	data := map[string]any{
		"DeviceName": "case-host", "ActionType": "PowerShellCommand", "ProcessCommandLine": nil,
		"Foreign":  map[string]any{"InitiatingProcessUniqueId": 51, "ScriptBlockText": "unrelated", "FileName": "foreign.exe"},
		"FileName": "host.exe", "Description": "",
		"AdditionalFields": []any{
			map[string]any{"Key": "Command", "Value": "Write-Output 'kept'"},
			map[string]any{"Name": "ChildPid", "Value": 0},
			map[string]any{"Name": "Flag", "Value": false},
			map[string]any{"FileName": "fallback.exe"},
		},
	}
	db := evidenceRecords(t, map[string]any{"DeviceName": "case-host", "ActionType": "ProcessCreated", "ProcessUniqueId": 51}, data)
	got, err := db.Inspect(2)
	f := fieldList(got.Fields)
	if err != nil || got.RelatedID != 0 || f.value("scriptblocktext", "processcommandline") != "" || f.value("filename") != "host.exe" ||
		f.value("command") != "Write-Output 'kept'" || f.value("childpid") != "0" || f.value("flag") != "false" {
		t.Fatal(got, err)
	}
	seen := map[string]SourceField{}
	for _, v := range f {
		seen[v.Name] = v
	}
	if !seen["ProcessCommandLine"].Null || seen["Foreign.FileName"].Value != "foreign.exe" || seen["Description"].Name == "" {
		t.Fatal("lost fields", f)
	}
}

func TestProcessIdentityConflicts(t *testing.T) {
	parent := map[string]any{"DeviceName": "host", "DeviceID": "one", "ActionType": "ProcessCreated", "FileName": "app.exe", "ProcessId": 99, "ProcessUniqueId": 5101}
	child := map[string]any{"DeviceName": "host", "DeviceID": "one", "ActionType": "FileCreated", "InitiatingProcessFileName": "app.exe", "InitiatingProcessId": 99, "InitiatingProcessUniqueId": 5101}
	for name, value := range map[string]any{"DeviceID": "two", "InitiatingProcessFileName": "something-else.exe", "InitiatingProcessId": 104, "Timestamp": "bad"} {
		original := child[name]
		child[name] = value
		db := evidenceRecords(t, parent, child)
		got, err := db.Inspect(2)
		if err != nil || got.RelatedID != 0 {
			t.Fatal("conflicting process", name, got.RelatedID, err)
		}
		child[name] = original
	}
}

func TestProcessCreationImports(t *testing.T) {
	db := workspace(t)
	dir := t.TempDir()
	a := testFile(t, dir, "win.csv", "TimeCreated,EventID,Computer,NewProcessName,NewProcessId,ParentProcessName,ProcessId,CommandLine\n2026-05-01T06:00:00Z,4688,example,reader.exe,0xabc,launcher.exe,0x120,reader.exe report.pdf\n")
	b := testFile(t, dir, "sysmon.jsonl", `{"TimeCreated":"2026-05-01T06:01:00Z","EventID":1,"Computer":"example","ProviderName":"Microsoft-Windows-Sysmon","EventData":{"ProcessGuid":"guid-a","Image":"launcher.exe","ProcessId":102}}
{"TimeCreated":"2026-05-01T06:02:00Z","EventID":1,"Computer":"example","ProviderName":"Microsoft-Windows-Sysmon","EventData":{"ProcessGuid":"guid-b","Image":"reader.exe","ParentProcessGuid":"guid-a","ParentProcessId":102,"ParentImage":"launcher.exe","CommandLine":"reader.exe report.pdf"}}`)
	if err := db.Import(t.Context(), []string{a, b}, sink); err != nil {
		t.Fatal(err)
	}
	page, err := db.Query(t.Context(), Filter{Kind: "Process", Size: 10})
	if err != nil || page.Total != 3 || page.Events[0].Detail != "reader.exe" || !strings.Contains(page.Events[2].Context, "Parent · launcher.exe") || page.Events[2].Time == "" {
		t.Fatal(page.Events, err)
	}
	detail, err := db.Inspect(3)
	if err != nil || detail.RelatedID != 2 {
		t.Fatal(detail, err)
	}
	audit, err := db.Inspect(1)
	if err != nil || audit.RelatedID != 0 || fieldList(audit.Fields).value("processid") != "0x120" || fieldList(audit.Fields).value("newprocessid") != "0xabc" {
		t.Fatal(audit, err)
	}
}

func TestSplitScriptsRequireConsistentMetadata(t *testing.T) {
	for _, key := range []string{"Path", "RunspaceId", "InitiatingProcessUniqueId", "ProviderName"} {
		rows := []map[string]any{}
		for i := 1; i < 3; i++ {
			rows = append(rows, map[string]any{"Computer": "host", "EventID": 4104, "ScriptBlockText": "part", "ScriptBlockId": "shared", "MessageNumber": i, "MessageTotal": 2, key: fmt.Sprintf("value%d", i)})
		}
		db := evidenceRecords(t, rows...)
		got, err := db.Inspect(1)
		if err != nil || got.Assembly == nil || got.Assembly.Text != "" || got.Assembly.Notice == "" {
			t.Fatal(key, got, err)
		}
	}
}

func TestProcessTreeUsesSameEvidenceAsInspector(t *testing.T) {
	parent := map[string]any{"DeviceName": "host", "ActionType": "ProcessCreated", "FileName": "report.exe", "ProcessUniqueId": 51}
	child := map[string]any{"DeviceName": "host", "ActionType": "ProcessCreated", "FileName": "report-reader.exe", "InitiatingProcessUniqueId": 51, "InitiatingProcessFileName": "report.exe"}
	script := map[string]any{"DeviceName": "host", "EventID": 4104, "ScriptBlockText": "Write-Output 'report'", "InitiatingProcessFileName": "report.exe"}
	other := map[string]any{"DeviceName": "host", "ActionType": "ProcessCreated", "FileName": "unrelated.exe", "ProcessUniqueId": 51}
	for _, withConflict := range []bool{false, true} {
		rows := []map[string]any{parent, child, script}
		want := int64(1)
		if withConflict {
			rows = append(rows, other)
			want = 0
		}
		db := evidenceRecords(t, rows...)
		tree, err := db.Analyze(t.Context(), "Processes", "report", 0)
		if err != nil || len(tree.Entities) != 2 || tree.Entities[0].ID != 2 || tree.Entities[0].ParentRecord != want {
			t.Fatal(tree.Entities, err)
		}
		info, err := db.Inspect(2)
		if err != nil || info.RelatedID != want {
			t.Fatal(info, err)
		}
	}
}
