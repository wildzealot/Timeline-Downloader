package timeline

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestOneCyberSubtypeCoverage(t *testing.T) {
	groups := map[string][]string{
		"Network":  {"IngressFileTrasfer", "IngressFileTransfer", "PotentialIngressToolTransfer", "HttpDataExfiltration", "StandardEncodingC2", "RemoteAccessSoftware", "NdrZeekSsh", "ConnectionSuccess"},
		"Registry": {"AsepByRegistryModification"},
		"Other":    {"DpapiCryptDataOperation", "SchTasksLaunch", "ScmConfigChangeBinaryPathName", "FileTypeAssociationSet", "PrintMonitorRegistration", "CreateWindowsLocalAccount", "UserAccountAddedToLocalGroup", "UserAccountRemovedFromLocalGroup", "UnmappedFileAction"},
	}
	for want, names := range groups {
		for _, name := range names {
			t.Run(name, func(t *testing.T) {
				row := fmt.Sprintf(`{"ActionTime":"2026-06-01T14:00:00Z","ActionType":"OneCyber","CyberActionType":{"TypeName":%q},"TypedDetails":{"RemoteIP":"192.0.2.9","RegistryKey":"Example"},"InitiatingProcess":{"ImageFile":{"FileName":"viewer.exe"},"CommandLine":"viewer.exe report"}}`, name)
				r, err := Parse([]byte(row), "sample.jsonl")
				if err != nil || r.Time == "" || r.Kind != want || key(r.Activity) != key(name) || r.Raw != row {
					t.Fatal(err, r.Event)
				}
				f, err := decodeFields(row)
				if err != nil || f.value("initiatingprocessfilename") != "viewer.exe" || f.value("initiatingprocesscommandline") != "viewer.exe report" || f.value("filename") != "" {
					t.Fatal(err, f)
				}
				if (want == "Network") != (f.value("remoteip") == "192.0.2.9") || (want == "Registry") != (f.value("registrykey") == "Example") {
					t.Fatal("leaked unrelated typed values", f)
				}
			})
		}
	}
}

func TestNestedImportAcrossCaseViews(t *testing.T) {
	ctx := t.Context()
	raw := []string{
		`{"ActionTime":"2026-06-01T14:00:00Z","ActionType":"ProcessCreated","DeviceName":"desk","Process":{"ProcessUniqueId":9007199254740993,"ProcessId":40,"ImageFile":{"FileName":"report.exe","FolderPath":"C:/Reports"},"CommandLine":"report.exe sample"},"InitiatingProcess":{"ImageFile":{"FileName":"viewer.exe"},"CommandLine":"viewer.exe report"}}`,
		`{"ActionTime":"2026-06-01T14:00:01Z","ActionType":"OneCyber","DeviceName":"desk","CyberActionType":{"TypeName":"ConnectionSuccess"},"TypedDetails":{"RemoteIP":"192.0.2.9","RemotePort":443,"Protocol":"Tcp"},"InitiatingProcess":{"ProcessUniqueId":9007199254740993,"ProcessId":40,"ImageFile":{"FileName":"report.exe"}}}`,
		`{"ActionTime":"2026-06-01T14:00:02Z","ActionType":"PowerShellCommand","DeviceName":"desk","Process":{"CommandLine":"Write-Output example","ImageFile":{"FileName":"pwsh.exe"}}}`,
		`{"ActionTime":"2026-06-01T14:00:03Z","ActionType":"OneCyber","DeviceName":"desk","CyberActionType":{"TypeName":"SchTasksLaunch"},"TypedDetails":{"TaskName":"Daily report","TaskCommand":"summary.exe","TaskArguments":"--daily"}}`,
		`{"ActionTime":"2026-06-01T14:00:04Z","ActionType":"OneCyber","CyberActionType":{"TypeName":"AsepByRegistryModification"},"TypedDetails":{"RegistryKey":"Example","RegistryValueName":"Mode","RegistryValueData":"Daily"}}`,
		`{"ActionTime":"2026-06-01T14:00:05Z","ActionType":"OneCyber","CyberActionType":{"TypeName":"DpapiCryptDataOperation"},"TypedDetails":{"RemoteIP":"192.0.2.9"}}`,
	}
	s := huntCase(t, raw...)
	s.Work.Indicators = []Indicator{{Kind: "IP", Value: "192.0.2.9", Source: "local", Original: "192.0.2.9"}}
	if err := s.Mark(2, true); err != nil {
		t.Fatal(err)
	}
	if err := s.Note(2, "keep"); err != nil {
		t.Fatal(err)
	}
	check := func(s *Store) {
		t.Helper()
		if err := s.AnalyzeHunts(ctx); err != nil {
			t.Fatal(err)
		}
		if s.Info.Rows != len(raw) || s.Info.CategoryCounts["Process"] != 2 || s.Info.CategoryCounts["Network"] != 1 || s.Info.CategoryCounts["Other"] != 2 || s.Info.CategoryCounts["Registry"] != 1 {
			t.Fatal(s.Info.CategoryCounts)
		}
		p, err := s.Query(ctx, Filter{Size: 10, Ascending: true})
		if err != nil || len(p.Events) != len(raw) {
			t.Fatal(err, p)
		}
		for i, event := range p.Events {
			stored, err := s.Raw(event.ID)
			if err != nil || stored != raw[i] || event.SHA256 != fmt.Sprintf("%x", sha256.Sum256([]byte(raw[i]))) {
				t.Fatal("changed evidence", event.ID, err)
			}
		}
		if p.Events[0].Detail != "report.exe" || !strings.Contains(p.Events[0].Context, "viewer.exe") || !strings.Contains(p.Events[0].Context, "report.exe sample") || p.Events[2].Detail != "Write-Output example" || p.Events[4].Detail != "Example" {
			t.Fatal(p.Events)
		}
		if !p.Events[1].Bookmarked || p.Events[1].Note != "keep" || p.Events[1].Detail != "192.0.2.9" {
			t.Fatal(p.Events[1])
		}
		inspection, err := s.Inspect(2)
		if err != nil || inspection.RelatedID != 1 {
			t.Fatal("missing parent", err, inspection)
		}
		task, err := s.Inspect(4)
		if err != nil || task.Task == nil || task.Task.Name != "Daily report" || len(task.Task.Actions) != 1 || task.Task.Actions[0].Command != "summary.exe" {
			t.Fatal(err, task)
		}
		m := s.Hunts(HuntQuery{Tab: "matches"})
		if m.Count != 1 || m.Rows[0].Field != "TypedDetails.RemoteIP" || m.Rows[0].ID != 2 || m.Total != 1 {
			t.Fatal(m)
		}
		if q := s.Hunts(HuntQuery{Tab: "network", Anchor: 1}); q.Count != 1 || q.Rows[0].ID != 2 {
			t.Fatal(q)
		}
		entities, err := s.Analyze(ctx, "Processes", "report", 0)
		if err != nil || len(entities.Entities) != 1 || entities.Entities[0].Parent != "viewer.exe" {
			t.Fatal(entities, err)
		}
		path := filepath.Join(t.TempDir(), "results.csv")
		if count, err := s.Export(ctx, path, "matches", Filter{}); err != nil || count != 1 {
			t.Fatal(count, err)
		}
		if data, err := os.ReadFile(path); err != nil || !strings.Contains(string(data), "TypedDetails.RemoteIP") {
			t.Fatal(err, string(data))
		}
	}
	check(s)
	if runtime.GOOS != "windows" {
		return
	}
	name := filepath.Join(t.TempDir(), "reopen.tdcase")
	s.Info.CategoryCounts = map[string]int{"Other": len(raw)}
	if err := s.Save(ctx, name); err != nil {
		t.Fatal(err)
	}
	reopened := workspace(t)
	if err := reopened.Load(ctx, name); err != nil {
		t.Fatal(err)
	}
	check(reopened)
}

func TestNestedEvidenceBoundary(t *testing.T) {
	launch, err := Parse([]byte(`{"ActionType":"OneCyber","CyberActionType":{"TypeName":"SchTasksLaunch"},"TypedDetails":{"TaskName":"Report","Command":"unrelated","Arguments":"--other","Script":"unrelated"}}`), "case.jsonl")
	if err != nil || launch.task == nil || launch.task.Name != "Report" || len(launch.task.Actions) != 0 {
		t.Fatal("unrelated command attributed to a task", err, launch.task)
	}
	for _, tc := range []struct{ row, want string }{
		{`{"ActionType":"PowerShellCommand","Process":{"CommandLine":"nested"},"ProcessCommandLine":"flat"}`, "flat"},
		{`{"ActionType":"PowerShellCommand","Process":{"CommandLine":"launcher"},"TypedDetails":{"Command":"recorded command"}}`, "recorded command"},
		{`{"ActionType":"PowerShellCommand","InitiatingProcess":{"CommandLine":"unrelated"},"Foreign":{"Process":{"CommandLine":"other"}}}`, "Command not recorded"},
		{`{"ActionType":"PowerShellCommand","Process":{"CommandLine":null}}`, "Command not recorded"},
		{`{"ActionType":"PowerShellCommand","Process":{"CommandLine":["not","text"]}}`, "Command not recorded"},
		{`{"ActionType":"PowerShellCommand","Process":{"CommandLine":{"Data":"unrelated"}}}`, "Command not recorded"},
		{`{"ActionType":"PowerShellCommand","Process.CommandLine":"flattened"}`, "flattened"},
		{`{"ActionType":"PowerShellCommand","Process":"{\"CommandLine\":\"serialized\"}"}`, "serialized"},
	} {
		row, err := Parse([]byte(tc.row), "case.jsonl")
		if err != nil || row.Detail != tc.want {
			t.Errorf("%s: expected %q got %q (%v)", tc.row, tc.want, row.Detail, err)
		}
	}
	for _, r := range []string{`{"ActionType":"OneCyber","CyberActionType":null}`, `{"ActionType":"OneCyber","CyberActionType":{"TypeName":{}}}`, `{"ActionType":"OneCyber","CyberActionType":"{broken","TypedDetails":{"RemoteIP":"192.0.2.9"}}`} {
		rec, err := Parse([]byte(r), "case.jsonl")
		if err != nil || rec.Kind != "Other" || key(rec.Activity) != "onecyber" {
			t.Fatal(rec, err)
		}
	}
	obj := map[string]any{"ActionType": "OneCyber", "CyberActionType": map[string]any{"TypeName": "ConnectionSuccess"}, "RemoteIP": "192.0.2.1", "TypedDetails": map[string]any{"RemoteIP": "192.0.2.2"}}
	b, _ := json.Marshal(obj)
	rec, err := Parse(b, "case.jsonl")
	if err != nil || rec.Detail != "192.0.2.1" || sourceFields(obj).value("remoteip") != "192.0.2.1" {
		t.Fatal(rec, err)
	}
}
