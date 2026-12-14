package timeline

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

type Alert struct {
	ID, Time, Title, Severity, Status, Description, RecommendedActions, IncidentID, Incident, IncidentStatus, Issue string
	Techniques                                                                                                      []string
	Evidence                                                                                                        []string
	Records                                                                                                         []int64
}

func (s *Store) Alerts(ctx context.Context) ([]Alert, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id,alert,time,activity,device,account,raw FROM events WHERE alert<>'' ORDER BY stamp DESC,id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Alert{}
	index := map[string]int{}
	for rows.Next() {
		var id int64
		var key, ts, title, device, account, raw string
		if err = rows.Scan(&id, &key, &ts, &title, &device, &account, &raw); err != nil {
			return nil, err
		}
		var r struct{ Severity, Status, IncidentId, IncidentTitle, Description, RecommendedActions, AttackTechniques, EvidenceRole, EntityType, FileName, RemoteIP string }
		_ = json.Unmarshal([]byte(raw), &r)
		i, ok := index[key]
		if !ok {
			i = len(out)
			index[key] = i
			a := Alert{ID: key, Time: ts, Title: title, Severity: r.Severity, Status: r.Status, IncidentID: r.IncidentId, Incident: r.IncidentTitle, Description: r.Description, RecommendedActions: r.RecommendedActions}
			if r.AttackTechniques != "" {
				a.Techniques = []string{r.AttackTechniques}
			}
			if extra, found := s.Work.Enrichment[key]; found {
				a.Issue = extra.Issue
				var g struct {
					Title, Severity, Status, IncidentId, Description, RecommendedActions string
					MitreTechniques                                                      []string
					Evidence                                                             []struct {
						Roles                                  []string
						DeviceDnsName, IpAddress, Url, Verdict string
						UserAccount                            struct{ UserPrincipalName string }
						FileDetails                            struct{ FileName string }
					}
				}
				if json.Unmarshal(extra.Alert, &g) == nil {
					if g.Title != "" {
						a.Title = g.Title
					}
					a.Severity, a.Status, a.IncidentID, a.Description, a.RecommendedActions = g.Severity, g.Status, g.IncidentId, g.Description, g.RecommendedActions
					if len(g.MitreTechniques) > 0 {
						a.Techniques = g.MitreTechniques
					}
					for _, e := range g.Evidence {
						if v := join(strings.Join(e.Roles, ", "), e.DeviceDnsName, e.UserAccount.UserPrincipalName, e.FileDetails.FileName, e.IpAddress, e.Url, e.Verdict); v != "" {
							a.Evidence = append(a.Evidence, v)
						}
					}
				}
				var inc struct{ DisplayName, Status string }
				if json.Unmarshal(extra.Incident, &inc) == nil {
					a.Incident, a.IncidentStatus = inc.DisplayName, inc.Status
				}
			}
			out = append(out, a)
		}
		a := &out[i]
		a.Records = append(a.Records, id)
		a.Evidence = append(a.Evidence, join(fmt.Sprintf("#%d", id), r.EvidenceRole, r.EntityType, device, account, r.FileName, r.RemoteIP))
	}
	return out, rows.Err()
}
func join(parts ...string) string {
	out := []string{}
	for _, v := range parts {
		if v != "" {
			out = append(out, v)
		}
	}
	return strings.Join(out, " · ")
}

type Entity struct {
	Kind, Name, Device, Account, Parent, ParentID, ProcessID, Time string
	ParentRecord                                                   int64
	Count                                                          int
	ID                                                             int64
}
type Comparison struct {
	Kind          string
	Before, After int
}
type Analysis struct {
	Entities         []Entity
	Comparison       []Comparison
	Bookmarks, Notes int
	Limited          bool
}

// Keep associations as observed pairs. A common file or device does not
// imply that Defender linked two activities to the same incident.
func (s *Store) Analyze(ctx context.Context, kind, search string, cut int64) (Analysis, error) {
	a := Analysis{Entities: []Entity{}, Comparison: []Comparison{}}
	if err := s.db.QueryRowContext(ctx, "SELECT count(*) FILTER(WHERE marked),count(*) FILTER(WHERE note<>'') FROM events").Scan(&a.Bookmarks, &a.Notes); err != nil {
		return a, err
	}
	rows, err := s.db.QueryContext(ctx, "SELECT kind,count(*) FILTER(WHERE stamp<?),count(*) FILTER(WHERE stamp>=?) FROM events WHERE stamp IS NOT NULL GROUP BY kind ORDER BY kind", cut*1e6, cut*1e6)
	if err != nil {
		return a, err
	}
	for rows.Next() {
		var c Comparison
		if err = rows.Scan(&c.Kind, &c.Before, &c.After); err != nil {
			rows.Close()
			return a, err
		}
		a.Comparison = append(a.Comparison, c)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return a, err
	}
	name := map[string]string{"Devices": "device", "Accounts": "account", "Files": "detail", "Network": "detail", "Processes": "detail"}[kind]
	if name == "" {
		return a, nil
	}
	q := "SELECT " + name + ",device,account,count(*),max(id) FROM events WHERE " + name + "<>''"
	if kind == "Processes" {
		// Commands and script blocks appear in the timeline's Process
		// category, but their text does not name a process in the tree.
		q = "SELECT detail,device,account,1,id,time,raw,activity FROM events WHERE kind='Process' AND detail<>'' AND instr(lower(activity),'process')>0"
	}
	if kind == "Files" {
		q += " AND kind='File'"
	} else if kind == "Network" {
		q += " AND kind='Network'"
	}
	q += " AND instr(lower(" + name + "||' '||device||' '||account),lower(?))>0"
	if kind == "Processes" {
		q += " ORDER BY stamp DESC,id DESC"
	} else {
		q += " GROUP BY 1,2,3 ORDER BY 4 DESC,1,2,3"
	}
	rows, err = s.db.QueryContext(ctx, q+" LIMIT 1001", search)
	if err != nil {
		return a, err
	}
	defer rows.Close()
	var refs []processReference
	for rows.Next() {
		if len(a.Entities) == 1000 {
			a.Limited = true
			break
		}
		e := Entity{Kind: kind}
		var raw, activity string
		scan := []any{&e.Name, &e.Device, &e.Account, &e.Count, &e.ID}
		if kind == "Processes" {
			scan = append(scan, &e.Time, &raw, &activity)
		}
		if err = rows.Scan(scan...); err != nil {
			return a, err
		}
		if raw != "" {
			f, err := decodeFields(raw)
			if err != nil {
				return a, err
			}
			ref := f.processReference(e.Device, activity)
			e.Parent, e.ParentID = ref.image, ref.unique
			e.ProcessID = f.value("processuniqueid", "processguid")
			refs = append(refs, ref)
		}
		a.Entities = append(a.Entities, e)
	}
	if err = rows.Close(); err != nil {
		return a, err
	}
	if err = rows.Err(); err != nil {
		return a, err
	}
	for i, ref := range refs {
		if err = ctx.Err(); err != nil {
			return a, err
		}
		a.Entities[i].ParentRecord, err = s.resolveProcess(a.Entities[i].ID, ref)
		if err != nil {
			return a, err
		}
	}
	return a, nil
}
