package timeline

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"time"
)

// Synthetic examples with a repeatable daily pattern. The sample is always
// its own workspace and is never mixed with collected or imported data.
func (s *Store) Sample(ctx context.Context) error {
	start := time.Date(2026, 6, 18, 0, 0, 0, 0, time.UTC)
	rng := rand.New(rand.NewPCG(7, 19))
	const count = 2184
	var cum [96]float64
	var total float64
	for i := range cum {
		x := float64(i) / 4
		peak := func(center, width float64) float64 { return math.Exp(-math.Pow((x-center)/width, 2)) }
		total += (3 + 20*peak(8.6, 2.5) + 55*peak(13.3, 3.1) + 19*peak(18.9, 1.8)) * (0.84 + 0.32*rng.Float64())
		cum[i] = total
	}
	err := s.Batch(ctx, func(add Insert) error {
		b := 0
		for i := 0; i < count; i++ {
			for b < 95 && cum[b] < (float64(i)+0.5)*total/count {
				b++
			}
			t := start.Add(time.Duration(b)*15*time.Minute + time.Duration(rng.IntN(900000))*time.Millisecond)
			if i == 0 {
				t = start.Add(3 * time.Second)
			}
			a := []string{"ProcessCreated", "ConnectionSuccess", "FileCreated", "LogonSuccess", "RegistryValueSet", "ProcessCreated", "ConnectionSuccess", "FileCreated", "ImageLoaded", "LogonSuccess", "ConnectionSuccess", "ProcessCreated", "DeviceInfoUpdated", "RegistryValueSet", "ScheduledTaskCreated", "ProcessCreated", "ConnectionSuccess", "FileModified", "ProcessCreated", "DeviceInfoUpdated", "LogonSuccess", "ConnectionSuccess"}
			k := rng.IntN(len(a))
			who := rng.IntN(4)
			if i >= count-8 {
				k = count - 1 - i
				t = start.Add(24*time.Hour - time.Duration(k*k*67+32)*time.Second + time.Duration(318+k*62)*time.Millisecond)
				who = 0
				if k == 7 {
					who = 1
				}
			}
			item := map[string]any{
				"Timestamp": t.Format(time.RFC3339Nano), "ActionType": a[k], "ReportId": i + 1,
				"AccountName":               []string{"a.chen", "r.singh", "m.ortiz", "j.taylor"}[who],
				"DeviceName":                []string{"WKSTN-042", "WKSTN-088", "LAPTOP-011", "FIN-024"}[who],
				"InitiatingProcessFileName": "explorer.exe", "InitiatingProcessId": 6840 + who,
				"Sample": true,
			}
			switch k {
			case 0:
				item["FileName"] = "msedge.exe"
				item["FolderPath"] = "C:\\Program Files (x86)\\Microsoft\\Edge\\Application"
			case 1, 6, 10, 16, 21:
				item["RemoteUrl"] = map[int]string{1: "login.microsoftonline.com", 6: "graph.microsoft.com", 10: "portal.office.com", 16: "teams.microsoft.com", 21: "office.com"}[k]
				item["RemotePort"] = 443
				item["InitiatingProcessFileName"] = "msedge.exe"
			case 2, 7, 17:
				item["FileName"] = map[int]string{2: "report.pdf", 7: "telemetry.log", 17: "budget.xlsx"}[k]
				item["FolderPath"] = "C:\\Users\\" + item["AccountName"].(string) + "\\Documents"
			case 4, 13:
				item["RegistryKey"] = "HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Explorer"
				item["RegistryValueName"] = "ViewMode"
			case 3, 9, 20:
				item["LogonType"] = "Interactive"
			case 8:
				item["FileName"] = "shell32.dll"
			case 12, 19:
				item["Description"] = "Inventory update"
			case 14:
				item["Description"] = "Daily sync"
			default:
				item["FileName"] = map[int]string{5: "powershell.exe", 11: "outlook.exe", 15: "teams.exe", 18: "notepad.exe"}[k]
			}
			if a[k] == "ProcessCreated" {
				item["ProcessUniqueId"] = 100000 + i
				item["InitiatingProcessUniqueId"] = 40000 + who
				if i == count-1 {
					item["InitiatingProcessUniqueId"] = 100000 + count - 6
					item["InitiatingProcessFileName"] = "powershell.exe"
				}
			}
			if i == count-120 || i == count-970 || i == count-420 {
				item["AlertId"] = "sample-" + fmt.Sprint(i)
				item["IncidentId"] = "2048"
				item["Title"] = "Unusual sign-in activity"
				item["Severity"] = "Medium"
				item["Status"] = "In progress"
				item["EvidenceRole"] = "Impacted"
				item["IncidentTitle"] = "Sign-in review across devices"
				item["AttackTechniques"] = "T1078"
				item["Description"] = "An example alert for reviewing a sign-in on a managed endpoint. This is a synthetic record."
				item["RecommendedActions"] = "Confirm the sign-in with the account owner and review nearby device activity."
				if i == count-420 {
					item["Title"] = "New location for this account"
					item["Severity"] = "Low"
				}
				if i == count-970 {
					item["IncidentId"] = "2046"
					item["IncidentTitle"] = "Device activity review"
					item["Status"] = "Resolved"
					item["Title"] = "Unusual application activity"
					item["Severity"] = "High"
				}
			}
			raw, err := json.Marshal(item)
			if err != nil {
				return err
			}
			row, err := Parse(raw, "Sample data")
			if err != nil {
				return err
			}
			if err = add(row); err != nil {
				return err
			}
		}
		return nil
	})
	if err == nil {
		s.Info.Start = start.UnixMilli()
		s.Info.End = start.Add(24 * time.Hour).UnixMilli()
		s.AddSource(Source{Name: "Synthetic events", Rows: count})
	}
	return err
}
