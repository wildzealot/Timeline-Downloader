package timeline

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Keep the original manifest Version for consumers that use it as a format
// identifier. ApplicationVersion identifies the portable build that exported it.
const ApplicationVersion = "0.8.4"

type reportData struct {
	Info                                   Report
	Title, Findings, Generated, Start, End string
	Alerts                                 []Alert
	Accounts, Devices, Bookmarks, Notes    int
	Technical                              bool
}

var intro = template.Must(template.New("report").Parse(`<!doctype html><html lang="en"><meta charset="utf-8">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'">
<title>{{.Title}} · Timeline Downloader</title>
<style>body{margin:48px auto;padding:0 4%;max-width:1200px;color:#192942;font:15px/1.55 Segoe UI,Arial,sans-serif;overflow-wrap:anywhere}h1{font-size:32px;margin:4px 0}h2{margin:28px 0 6px;color:#116665;font-size:19px}b{font-weight:600}small{color:#526681}table{border-collapse:collapse;width:100%;table-layout:fixed;font-size:13px}th,td{border-bottom:1px solid #ced9e4;padding:8px 5px;vertical-align:top;text-align:left}th{background:#eff4f7}article{border-left:3px solid #238682;padding:6px 16px;margin:12px 0;break-inside:avoid}section{white-space:pre-wrap}tr{break-inside:avoid}@media print{body{margin:0;padding:0}table{font-size:10px}}</style>
<small>TIMELINE DOWNLOADER &nbsp; / &nbsp; {{if .Technical}}TECHNICAL REPORT{{else}}EXECUTIVE SUMMARY{{end}} &nbsp; / &nbsp; {{.Info.Mode}}</small>
<h1>{{.Title}}</h1>
<div>{{.Start}} – {{.End}} · UTC, end exclusive</div>
<small>Captured {{.Info.Captured}} · Generated {{.Generated}}</small>
<h2>Scope and observations</h2>
<div>{{.Info.Scope}}</div><b>{{.Info.Rows}} records · {{.Devices}} devices · {{.Accounts}} accounts · {{len .Alerts}} alerts</b>
<div>These counts describe observed activity. They do not establish compromise or business impact.</div>
<h2>Analyst assessment</h2>
<section>{{if .Findings}}{{.Findings}}{{else}}No assessment recorded. Impact and response require analyst review.{{end}}</section>
<h2>Coverage</h2>
<div>{{.Info.Issues}} incomplete sources · {{.Info.Skipped}} skipped · {{.Info.Undated}} undated · {{.Info.Duplicates}} repeated records · {{.Bookmarks}} bookmarks · {{.Notes}} notes</div>
{{if .Info.Paused}}<b>Collection or verification is pending. Treat this snapshot as partial.</b>{{end}}
{{if .Info.CollectionPasses}}<div>Collection passes · {{.Info.CollectionPasses}}</div>{{end}}
{{with .Info.Comparison}}
<h3>{{if .Automatic}}Final count check{{else}}Daily count comparison{{end}} · {{.State}}</h3>
{{if .From}}<div>{{.From}} – {{.To}} · UTC, end exclusive</div>{{end}}
<div>{{.Reason}}</div>
{{if .Checked}}<div>Updated {{.Checked}} · {{.Matched}} matched · {{.Empty}} both empty · {{.Different}} different · {{.Unavailable}} unavailable</div>{{end}}
{{if .Automatic}}<div>Final check passes · {{.Passes}} · Additional records saved · {{.Recovered}}</div>{{end}}
<small>Counts apply to the selected tables and accessible data at check time. Equal counts cannot establish event identity, sensor coverage or retention.</small>
{{if $.Technical}}{{range .Intervals}}<div>{{.Table}} · {{.Provider}} · {{.From}} – {{.To}} · {{.Saved}} saved · {{if .Issue}}{{.Issue}}{{else}}{{.Service}} at source{{end}}{{if .Recovered}} · {{.Recovered}} recovered{{end}}</div>{{end}}{{end}}
{{end}}
{{with .Info.Recheck}}<div>Later read-only comparison · {{.State}} · {{.Checked}} · {{.Different}} different · {{.Unavailable}} unavailable</div>{{end}}
{{if .Info.GraphRecovery}}<h3>Microsoft Graph recovery</h3>
<div>Ranges affected by rate limits · {{len .Info.GraphRecovery}}. Deferred ranges waited for another request. Only passes that revisited a range count as retries.</div>
{{if .Technical}}{{range .Info.GraphRecovery}}<div>{{.Table}} · {{.Phase}} · {{.From}} – {{.To}} · {{.Limited}} rate limits · {{.Deferred}} deferrals · {{.Retries}} retries · {{.State}} · {{.Saved}} saved</div>{{end}}{{end}}{{end}}
{{range .Info.Warnings}}<div>{{.}}</div>{{end}}
{{range .Info.Unmatched}}<div>No matching records for {{.}}</div>{{end}}
<h2>Alerts and linked incidents</h2>
{{range .Alerts}}<article><b>{{.Title}}</b> · {{.Severity}} · {{.Status}}<br>
<small>{{.Time}} · Alert {{.ID}}</small>
{{if .IncidentID}}<div>Incident {{.IncidentID}} · {{.Incident}} · {{.IncidentStatus}}</div>{{end}}
{{if $.Technical}}<div>{{.Description}}</div>
{{range .Techniques}}<small>{{.}}</small> {{end}}
{{range .Evidence}}<div>{{.}}</div>{{end}}
{{if .RecommendedActions}}<section>Provider guidance · {{.RecommendedActions}}</section>{{end}}{{end}}
{{if .Issue}}<div>Incomplete details · {{.Issue}}</div>{{end}}</article>
{{else}}<div>No alert records in this investigation.</div>{{end}}
{{if .Technical}}<h2>Collection sources</h2>{{range .Info.Sources}}<div>{{.Provider}} {{.Name}}{{if .Supplement}} · additional evidence{{end}} · {{.Rows}} rows · {{.From}} {{.To}} {{.Issue}} <small>{{.SHA256}}</small></div>{{end}}
<h2>Chronology</h2><table><thead><tr><th>Record / UTC</th><th>Activity</th><th>Device / account</th><th>Source / notes</th></tr></thead><tbody>{{end}}`))
var line = template.Must(template.New("row").Parse(`<tr><td>#{{.ID}} {{if .Bookmarked}}· Bookmarked{{end}}<br>{{.Time}}</td><td>{{.Activity}}<br>{{.Detail}}</td><td>{{.Device}}<br>{{.Account}}</td><td>{{.Source}}<section>{{.Note}}</section></td></tr>`))

func (s *Store) html(ctx context.Context, w io.Writer, technical bool) error {
	d := reportData{Info: s.Info, Title: s.Work.Name, Findings: s.Work.Findings, Generated: time.Now().UTC().Format(time.RFC3339), Technical: technical}
	if d.Title == "" {
		d.Title = "Timeline investigation"
	}
	if s.Info.End != 0 {
		d.Start = time.UnixMilli(s.Info.Start).UTC().Format(time.RFC3339Nano)
		d.End = time.UnixMilli(s.Info.End).UTC().Format(time.RFC3339Nano)
	} else {
		d.Start = "Undated"
	}
	var err error
	d.Alerts, err = s.Alerts(ctx)
	if err != nil {
		return err
	}
	if err = s.db.QueryRowContext(ctx, "SELECT count(DISTINCT nullif(device,'')),count(DISTINCT nullif(account,'')),count(*) FILTER(WHERE marked),count(*) FILTER(WHERE note<>'') FROM events").Scan(&d.Devices, &d.Accounts, &d.Bookmarks, &d.Notes); err != nil {
		return err
	}
	if err = intro.Execute(w, d); err != nil {
		return err
	}
	if technical {
		rows, err := s.db.QueryContext(ctx, "SELECT id,time,activity,detail,device,account,source,marked,note FROM events ORDER BY stamp ASC NULLS LAST,id")
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var e Event
			if err = rows.Scan(&e.ID, &e.Time, &e.Activity, &e.Detail, &e.Device, &e.Account, &e.Source, &e.Bookmarked, &e.Note); err != nil {
				return err
			}
			if err = line.Execute(w, e); err != nil {
				return err
			}
		}
		if err = rows.Err(); err != nil {
			return err
		}
		if _, err = io.WriteString(w, "</tbody></table>"); err != nil {
			return err
		}
	}
	_, err = io.WriteString(w, "</html>")
	return err
}
func (s *Store) bundle(ctx context.Context, w io.Writer) error {
	z := zip.NewWriter(w)
	var sums strings.Builder
	add := func(name string, write func(io.Writer) error) error {
		dst, err := z.Create(name)
		if err != nil {
			return err
		}
		h := sha256.New()
		if err = write(io.MultiWriter(dst, h)); err != nil {
			return err
		}
		fmt.Fprintf(&sums, "%x  %s\n", h.Sum(nil), name)
		return nil
	}
	data := func(name string, v any) error {
		return add(name, func(w io.Writer) error { return json.NewEncoder(w).Encode(v) })
	}
	if err := data("manifest.json", struct {
		Version, ApplicationVersion, Generated, HashBasis string
		Collection                                        Report
		Request                                           json.RawMessage
	}{
		Version:            "0.2.0",
		ApplicationVersion: ApplicationVersion,
		Generated:          time.Now().UTC().Format(time.RFC3339),
		HashBasis:          "SHA-256 of UTF-8 Raw string after JSON decoding. File hashes cover original input bytes. CSV and workspace rows are reconstructed JSON.",
		Collection:         s.Info,
		Request:            s.Work.Request,
	}); err != nil {
		return err
	}
	if err := data("defender.json", s.Work.Enrichment); err != nil {
		return err
	}
	if err := data("assessment.json", map[string]string{"Title": s.Work.Name, "Findings": s.Work.Findings}); err != nil {
		return err
	}
	for _, name := range []string{"records.jsonl", "annotations.jsonl"} {
		if err := add(name, func(out io.Writer) error {
			enc := json.NewEncoder(out)
			q := "SELECT id,source,raw,hash FROM events ORDER BY id"
			if name == "annotations.jsonl" {
				q = "SELECT id,note,marked FROM events WHERE marked OR note<>'' ORDER BY id"
			}
			rows, err := s.db.QueryContext(ctx, q)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				if name == "annotations.jsonl" {
					var r struct {
						ID         int64
						Note       string
						Bookmarked bool
					}
					if err = rows.Scan(&r.ID, &r.Note, &r.Bookmarked); err != nil {
						return err
					}
					err = enc.Encode(r)
				} else {
					var r struct {
						ID                  int64
						Source, Raw, SHA256 string
					}
					if err = rows.Scan(&r.ID, &r.Source, &r.Raw, &r.SHA256); err != nil {
						return err
					}
					if fmt.Sprintf("%x", sha256.Sum256([]byte(r.Raw))) != r.SHA256 {
						return errors.New("record integrity check failed")
					}
					err = enc.Encode(r)
				}
				if err != nil {
					return err
				}
			}
			return rows.Err()
		}); err != nil {
			return err
		}
	}
	if err := add("technical.html", func(dst io.Writer) error { return s.html(ctx, dst, true) }); err != nil {
		return err
	}
	dst, err := z.Create("SHA256SUMS.txt")
	if err != nil {
		return err
	}
	if _, err = io.WriteString(dst, sums.String()); err != nil {
		return err
	}
	return z.Close()
}
func (s *Store) ReportFile(ctx context.Context, path, kind string) error {
	ext := ".html"
	if kind == "evidence" {
		ext = ".zip"
	} else if kind != "technical" && kind != "executive" {
		return errors.New("choose a report")
	}
	if !strings.HasSuffix(strings.ToLower(path), ext) {
		return errors.New("use the " + ext + " extension")
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".report-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if kind == "evidence" {
		err = s.bundle(ctx, f)
	} else {
		err = s.html(ctx, f, kind == "technical")
	}
	if err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return os.Rename(f.Name(), path)
}
