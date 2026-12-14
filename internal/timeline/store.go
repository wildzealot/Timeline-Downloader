package timeline

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// Keep working records in memory. Only encrypted case saves persist them.
// Keep a single connection so every operation sees the same workspace.
type Store struct {
	db   *sql.DB
	Info Report
	Work Work
	// Query and Mark are serialized by the desktop app. Reuse an immutable
	// aggregate when only sort direction or the requested page changes.
	last  *aggregate
	hunts *HuntIndex
}

type aggregate struct {
	filter Filter
	page   Page
}

type Source struct {
	// Additional evidence appended to an already collected interval. Its
	// ID range describes only the new rows. It never proves time coverage.
	Supplement                    bool `json:",omitempty"`
	Retryable                     bool `json:",omitempty"`
	Name, From, To, Issue         string
	Provider, SHA256, First, Last string
	Rows, Skipped, Undated        int
	FirstID, LastID               int
}

type Report struct {
	CollectionPasses               int             `json:",omitempty"`
	GraphRecovery                  []GraphWindow   `json:",omitempty"`
	RecoveryID                     string          `json:",omitempty"`
	Comparison                     *Reconciliation `json:",omitempty"`
	Recheck                        *Reconciliation `json:",omitempty"`
	CategoryCounts                 map[string]int
	Mode                           string
	Captured, Tenant, Workspace    string
	Warnings                       []string
	Paused                         bool
	Duplicates                     int
	Scope                          string
	Unmatched                      []string
	Sources                        []Source
	Rows, Skipped, Undated, Issues int
	Start, End                     int64 // milliseconds UTC, end exclusive
}

func New(mode string) (*Store, error) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`PRAGMA temp_store=MEMORY; CREATE TABLE events(
 id INTEGER PRIMARY KEY, stamp INTEGER, time TEXT NOT NULL, activity TEXT NOT NULL, kind TEXT NOT NULL,
 detail TEXT NOT NULL, device TEXT NOT NULL, account TEXT NOT NULL, source TEXT NOT NULL, summary TEXT NOT NULL,
 raw TEXT NOT NULL, marked INTEGER DEFAULT 0, note TEXT NOT NULL DEFAULT '', hash TEXT NOT NULL, alert TEXT NOT NULL, dupe INTEGER NOT NULL);
 CREATE INDEX byhash ON events(hash); CREATE INDEX byalert ON events(alert) WHERE alert<>'';
 CREATE INDEX bytime ON events(stamp,id);
 CREATE TABLE event_refs(record_id INTEGER PRIMARY KEY,ref_kind TEXT NOT NULL, host TEXT NOT NULL, ref TEXT NOT NULL);
 CREATE INDEX byref ON event_refs(ref_kind,host,ref);
 CREATE TABLE scheduled_tasks(event_id INTEGER PRIMARY KEY, task_name TEXT NOT NULL,
 task_action TEXT NOT NULL, search_text TEXT NOT NULL, definition TEXT NOT NULL);`)
	if err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db, Work: Work{Searches: map[string]Filter{}, Enrichment: map[string]Detail{}}, Info: Report{Mode: mode, Captured: time.Now().UTC().Format(time.RFC3339), Sources: []Source{}}}, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) AddSource(src Source) {
	if src.Rows > 0 {
		src.FirstID = s.Info.Rows + 1
		src.LastID = s.Info.Rows + src.Rows
	}
	s.Info.Sources = append(s.Info.Sources, src)
	s.Info.Rows += src.Rows
	s.Info.Skipped += src.Skipped
	s.Info.Undated += src.Undated
	if src.Issue != "" {
		s.Info.Issues++
	}
}

type Insert func(Record) error

func (s *Store) Batch(ctx context.Context, fn func(Insert) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stmt, err := tx.Prepare("INSERT INTO events(stamp,time,activity,kind,detail,device,account,source,raw,marked,note,hash,alert,summary,dupe) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,EXISTS(SELECT 1 FROM events WHERE hash=?))")
	if err != nil {
		return err
	}
	defer stmt.Close()
	counts := make(map[string]int)
	err = fn(func(r Record) error {
		var ts any
		if r.Time != "" {
			ts = r.ticks
		}
		sum := sha256.Sum256([]byte(r.Raw))
		digest := hex.EncodeToString(sum[:])
		if r.SHA256 != "" && r.SHA256 != digest {
			return errors.New("record integrity check failed")
		}
		result, err := stmt.ExecContext(ctx, ts, r.Time, r.Activity, r.Kind, r.Detail, r.Device, r.Account, r.Source, r.Raw, r.Bookmarked, r.Note, digest, r.AlertID, r.Context, digest)
		if err != nil {
			return err
		}
		counts[r.Kind]++
		if r.task == nil && r.ref.kind == "" {
			return nil
		}
		// Index facts separately. Only send full evidence for the selected event.
		id, err := result.LastInsertId()
		if err != nil {
			return err
		}
		if r.ref.kind != "" {
			_, err = tx.ExecContext(ctx, "INSERT INTO event_refs(record_id,ref_kind,host,ref) VALUES(?,?,?,?)", id, r.ref.kind, r.ref.host, r.ref.id)
			if err != nil || r.task == nil {
				return err
			}
		}
		definition, err := json.Marshal(r.task)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "INSERT INTO scheduled_tasks(event_id,task_name,task_action,search_text,definition) VALUES(?,?,?,?,?)", id, r.TaskName, r.TaskAction, r.task.searchText(), string(definition))
		return err
	})
	if err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	// A corrupt file or canceled window must never contribute to Coverage.
	if s.Info.CategoryCounts == nil {
		s.Info.CategoryCounts = make(map[string]int)
	}
	for kind, count := range counts {
		s.Info.CategoryCounts[kind] += count
	}
	s.last = nil
	s.hunts = nil
	return nil
}

func (s *Store) SetBounds() error {
	var start, end sql.NullInt64
	if err := s.db.QueryRow("SELECT min(stamp),max(stamp) FROM events").Scan(&start, &end); err != nil {
		return err
	}
	if start.Valid {
		s.Info.Start = start.Int64 / 1e6
		s.Info.End = end.Int64/1e6 + 1
	}
	return nil
}

type Filter struct {
	Search, Kind, Device, Account string
	Marked, Noted, Unique         bool
	ID                            int64
	From, To                      int64
	Ascending                     bool
	Page, Size                    int
}

func (f Filter) clauses() (string, []any) {
	where := " WHERE 1=1"
	var args []any
	for _, p := range []struct{ field, value string }{{"raw", f.Search}, {"device", f.Device}, {"account", f.Account}} {
		if v := strings.TrimSpace(p.value); v != "" {
			if p.field == "raw" {
				where += " AND (instr(lower(raw),lower(?))>0 OR instr(lower(activity),lower(?))>0 OR instr(lower(source),lower(?))>0 OR id IN (SELECT event_id FROM scheduled_tasks WHERE instr(lower(search_text),lower(?))>0)"
				args = append(args, v, v, v, v)
				// Also match literal paths, script text and quotes that have
				// been escaped once in JSON or twice in AdditionalFields.
				for i := 0; i < 2; i++ {
					encoded, _ := json.Marshal(v)
					escaped := string(encoded[1 : len(encoded)-1])
					if escaped == v {
						break
					}
					where += " OR instr(lower(raw),lower(?))>0"
					args = append(args, escaped)
					v = escaped
				}
				where += ")"
			} else {
				where += " AND instr(lower(" + p.field + "),lower(?))>0"
				args = append(args, v)
			}
		}
	}
	if f.Kind != "" {
		where += " AND kind=?"
		args = append(args, f.Kind)
	}
	if f.Noted {
		where += " AND note<>''"
	}
	if f.Unique {
		where += " AND dupe=0"
	}
	if f.ID > 0 {
		where += " AND id=?"
		args = append(args, f.ID)
	}
	if f.Marked {
		where += " AND marked=1"
	}
	if f.From > 0 {
		where += " AND stamp>=?"
		args = append(args, f.From*1e6)
	}
	if f.To > 0 {
		where += " AND stamp<?"
		args = append(args, f.To*1e6)
	}
	return where, args
}

func (f Filter) order() string {
	if f.Ascending {
		return " ORDER BY stamp ASC NULLS LAST,id ASC"
	}
	return " ORDER BY stamp DESC NULLS LAST,id DESC"
}

type Page struct {
	Events               []Event
	Total, Number, Pages int
	CategoryCounts       map[string]int
	Start, End, Step     int64
	Bins                 []map[string]int
}

func (s *Store) histogram(ctx context.Context, f Filter) (Page, error) {
	f.Page, f.Size, f.Ascending = 0, 0, false
	// One aggregate supplies all category buttons for this search, time
	// range and set of filters, including records without a timestamp.
	f.Kind = ""
	if s.last != nil && s.last.filter == f {
		return s.last.page, nil
	}
	p := Page{Events: []Event{}, Bins: []map[string]int{}, Start: s.Info.Start, End: s.Info.End}
	p.CategoryCounts = make(map[string]int)
	if f.From > 0 {
		p.Start = f.From
	}
	if f.To > 0 {
		p.End = f.To
	}
	where, args := f.clauses()
	if p.End > p.Start {
		const n = 96
		p.Step = (p.End - p.Start + n - 1) / n
		for i := int64(0); i*p.Step < p.End-p.Start; i++ {
			p.Bins = append(p.Bins, map[string]int{})
		}
	} else {
		p.Step = 1
	}
	// Count undated records in the list but never put them in a made-up time bin.
	q := "SELECT (stamp/1000000-?)/?,kind,count(*) FROM events" + where + " GROUP BY 1,2"
	bins, err := s.db.QueryContext(ctx, q, append([]any{p.Start, p.Step}, args...)...)
	if err != nil {
		return p, err
	}
	defer bins.Close()
	for bins.Next() {
		var b sql.NullInt64
		var k string
		var count int
		if err := bins.Scan(&b, &k, &count); err != nil {
			return p, err
		}
		if b.Valid && b.Int64 >= 0 && b.Int64 < int64(len(p.Bins)) {
			p.Bins[b.Int64][k] = count
		}
		p.Total += count
		p.CategoryCounts[k] += count
	}
	if err = bins.Err(); err != nil {
		return p, err
	}
	s.last = &aggregate{filter: f, page: p}
	return p, nil
}

// Count uses the same half-open time range as the viewer without loading
// events or building a histogram.
func (s *Store) Count(ctx context.Context, f Filter) (int, error) {
	where, args := f.clauses()
	var n int
	err := s.db.QueryRowContext(ctx, "SELECT count(*) FROM events"+where, args...).Scan(&n)
	return n, err
}

// ImportedDevices returns a draft for local review only. Never silently
// truncate to a subset of the devices or use the currently filtered page.
func (s *Store) ImportedDevices(ctx context.Context) ([]string, error) {
	if s.Info.Mode != "Imported files" {
		return nil, errors.New("open an imported timeline first")
	}
	rows, err := s.db.QueryContext(ctx, "SELECT DISTINCT device COLLATE NOCASE FROM events WHERE device<>'' ORDER BY 1 LIMIT 101")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	devices := []string{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		devices = append(devices, name)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(devices) > 100 {
		return nil, errors.New("more than 100 devices in this import. Use New collection to choose up to 100 targets")
	}
	return devices, nil
}

func (s *Store) Query(ctx context.Context, f Filter) (Page, error) {
	p, err := s.histogram(ctx, f)
	if err != nil {
		return Page{}, err
	}
	if f.Kind != "" {
		// Keep the chart and pagination scoped to the selected category.
		// Never mutate bins shared with the cached all-category histogram.
		p.Total = p.CategoryCounts[f.Kind]
		visible := make([]map[string]int, len(p.Bins))
		for i, bin := range p.Bins {
			visible[i] = map[string]int{}
			if n := bin[f.Kind]; n > 0 {
				visible[i][f.Kind] = n
			}
		}
		p.Bins = visible
	}
	where, args := f.clauses()
	size := max(1, min(100, f.Size))
	p.Pages = max(1, (p.Total+size-1)/size)
	p.Number = max(1, min(f.Page, p.Pages))
	rows, err := s.db.QueryContext(ctx, `SELECT id,time,activity,kind,detail,device,account,source,marked,note,hash,alert,dupe,summary,
		coalesce(task_name,''),coalesce(task_action,'') FROM events LEFT JOIN scheduled_tasks ON event_id=id`+where+f.order()+" LIMIT ? OFFSET ?", append(args, size, (p.Number-1)*size)...)
	if err != nil {
		return p, err
	}
	defer rows.Close()
	for rows.Next() {
		var e Event
		if err = rows.Scan(&e.ID, &e.Time, &e.Activity, &e.Kind, &e.Detail, &e.Device, &e.Account, &e.Source, &e.Bookmarked, &e.Note, &e.SHA256, &e.AlertID, &e.Duplicate, &e.Context, &e.TaskName, &e.TaskAction); err != nil {
			return p, err
		}
		p.Events = append(p.Events, e)
	}
	return p, rows.Err()
}

type Inspection struct {
	Fields    []SourceField
	RelatedID int64
	Assembly  *BlockAssembly `json:",omitempty"`
	Raw       string
	Task      *ScheduledTask `json:",omitempty"`
}

func (s *Store) Inspect(id int64) (Inspection, error) {
	var result Inspection
	var definition sql.NullString
	var device, activity string
	err := s.db.QueryRow("SELECT raw,definition,device,activity FROM events LEFT JOIN scheduled_tasks ON event_id=id WHERE id=?", id).Scan(&result.Raw, &definition, &device, &activity)
	if err == nil && definition.Valid {
		err = json.Unmarshal([]byte(definition.String), &result.Task)
	}
	if err == nil {
		result.Fields, err = decodeFields(result.Raw)
	}
	if err == nil {
		err = s.inspectLinks(id, device, activity, &result)
	}
	return result, err
}

func (s *Store) Raw(id int64) (string, error) {
	var raw string
	err := s.db.QueryRow("SELECT raw FROM events WHERE id=?", id).Scan(&raw)
	return raw, err
}

func (s *Store) Mark(id int64, on bool) error {
	if s.last != nil && s.last.filter.Marked {
		s.last = nil
	}
	r, err := s.db.Exec("UPDATE events SET marked=? WHERE id=?", on, id)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n != 1 {
		return errors.New("event no longer available")
	}
	return nil
}

// AddWindow commits only a fully verified batch. A failed insert rolls back
// the whole window so the report never counts unsaved records.
func (s *Store) AddWindow(ctx context.Context, from, to time.Time, table string, rows [][]byte) error {
	seen := make(map[string]bool)
	var first, last int64
	var firstTime, lastTime string
	err := s.Batch(ctx, func(add Insert) error {
		for _, raw := range rows {
			r, err := Parse(raw, table)
			if err != nil || r.Time == "" || r.ticks < from.UnixNano() || r.ticks >= to.UnixNano() {
				return fmt.Errorf("%s returned an invalid or out-of-window event", table)
			}
			if firstTime == "" || r.ticks < first {
				first, firstTime = r.ticks, r.Time
			}
			if lastTime == "" || r.ticks > last {
				last, lastTime = r.ticks, r.Time
			}
			if len(s.Info.Unmatched) > 0 {
				for _, v := range r.identifiers {
					if v != "" {
						seen[strings.ToLower(v)] = true
					}
				}
			}
			if err = add(r); err != nil {
				return err
			}
		}
		return nil
	})
	if err == nil {
		remaining := s.Info.Unmatched[:0]
		for _, id := range s.Info.Unmatched {
			if !seen[strings.ToLower(id)] {
				remaining = append(remaining, id)
			}
		}
		s.Info.Unmatched = remaining
		s.AddSource(Source{Name: table, First: firstTime, Last: lastTime, From: from.Format(time.RFC3339Nano), To: to.Format(time.RFC3339Nano), Rows: len(rows)})
	}
	return err
}
