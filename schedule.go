package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"timeline-downloader/internal/defender"
	"timeline-downloader/internal/timeline"
	"timeline-downloader/internal/vault"
)

var errSchedule = errors.New("invalid daily update reference")

// Public panel data is separate from the encrypted local account binding.
type DailyStatus struct {
	ID, Name, At, State, Message string
	Through, Last                int64
	RetryAt, DetailsAt           int64
	PendingRows                  int
	Added                        int
	NewFindings                  int
	TotalFindings                int
}
type dailyJob struct {
	DailyStatus
	Identity   defender.DailyIdentity
	Scope      [32]byte
	Executable string
}

func validSchedule(id string) bool        { return localName.MatchString(id + ".tdcase") }
func taskName(id string) string           { return "Timeline Downloader " + id }
func (j dailyJob) name(dir string) string { return filepath.Join(dir, j.ID) }
func (j dailyJob) save(dir string) error {
	if !validSchedule(j.ID) {
		return errSchedule
	}
	return vault.Save(context.Background(), j.name(dir)+".schedule", func(w io.Writer) error { return json.NewEncoder(w).Encode(j) })
}
func readJob(dir, id string) (dailyJob, error) {
	var j dailyJob
	if !validSchedule(id) {
		return j, errSchedule
	}
	filename := filepath.Join(dir, id+".schedule")
	info, err := os.Lstat(filename)
	if err != nil || !info.Mode().IsRegular() {
		return j, errSchedule
	}
	if err = vault.Load(filename, func(r io.Reader) error { return json.NewDecoder(io.LimitReader(r, 65536)).Decode(&j) }); err != nil || j.ID != id {
		return dailyJob{}, errors.New("cannot read the schedule with this Windows profile. Check Task Scheduler and the encrypted case")
	}
	return j, nil
}

func (j dailyJob) paused(dir string) bool {
	_, err := os.Lstat(j.name(dir) + ".stop")
	return !os.IsNotExist(err)
}

func jobIDs(dir string) ([]string, error) {
	list, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	ids := []string{}
	for _, file := range list {
		if id, ok := strings.CutSuffix(file.Name(), ".schedule"); ok && validSchedule(id) && file.Type().IsRegular() {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

func (a *App) Schedules() ([]DailyStatus, error) {
	dir, err := library()
	if err != nil {
		return nil, err
	}
	ids, err := jobIDs(dir)
	if err != nil {
		return nil, err
	}
	exe, _ := os.Executable()
	statuses := []DailyStatus{}
	for _, id := range ids {
		j, err := readJob(dir, id)
		if err != nil {
			statuses = append(statuses, DailyStatus{ID: id, Name: taskName(id), State: "Review", Message: err.Error()})
			continue
		}
		if j.paused(dir) {
			j.State = "Paused"
			if j.Message == "" {
				j.Message = "Open the saved case and set up a new schedule after reconnecting."
			}
		} else if !strings.EqualFold(exe, j.Executable) {
			j.State, j.Message = "Review", "The application location changed. Stop this schedule and set it up again from the saved case."
		} else if unlock, err := claim(j.name(dir) + ".run"); err != nil {
			j.State = "Updating"
		} else {
			unlock()
			if time.Since(time.UnixMilli(j.Through)) > 49*time.Hour && j.State == "Scheduled" {
				j.State, j.Message = "Overdue", "Check the Windows task, device availability and your sign-in."
			}
		}
		statuses = append(statuses, j.DailyStatus)
	}
	return statuses, nil
}

// Never schedule a different tenant, a browser login or a case whose original
// account cannot be verified. Old case files remain readable in the viewer.
func scheduleScope(s *timeline.Store, who defender.DailyIdentity, now time.Time) (defender.Scope, error) {
	var req defender.Scope
	if s == nil || s.Info.Paused || s.Info.Issues != 0 || s.Info.CountIssue() || json.Unmarshal(s.Work.Request, &req) != nil || req.To != s.Info.End {
		return req, errors.New("finish a live collection and resolve missing intervals before scheduling")
	}
	if len(who.Binding) != 64 || s.Work.OwnerBinding != who.Binding || !strings.EqualFold(s.Info.Tenant, who.Tenant) {
		return req, errors.New("schedule a case collected by this Windows sign-in, application and directory")
	}
	if err := checkRegistration(who.Tenant, who.App); err != nil {
		return req, err
	}
	if req.To > now.UnixMilli() || req.To < now.Add(-28*24*time.Hour).UnixMilli() {
		return req, errors.New("review the missing dates and collect recent activity before scheduling")
	}
	return req, nil
}

func scopeHash(s defender.Scope) [32]byte {
	s.From, s.To, s.Boundary = 0, 0, 0
	b, _ := json.Marshal(s)
	return sha256.Sum256(b)
}

func firstDaily(now time.Time, at string) (time.Time, error) {
	clock, err := time.Parse("15:04", at)
	if err != nil || clock.Format("15:04") != at {
		return time.Time{}, errors.New("select a daily time")
	}
	start := time.Date(now.Year(), now.Month(), now.Day(), clock.Hour(), clock.Minute(), 0, 0, now.Location())
	if !start.After(now.Add(time.Minute)) {
		start = start.AddDate(0, 0, 1)
	}
	return start, nil
}

func (a *App) StartDaily(name, at string) (DailyStatus, error) {
	ctx, end, err := a.begin()
	if err != nil {
		return DailyStatus{}, err
	}
	defer end()
	a.mu.Lock()
	s, client := a.store, a.client
	a.mu.Unlock()
	who, ok := client.DailyIdentity()
	if !ok {
		return DailyStatus{}, errors.New("connect with Windows sign-in to schedule updates after closing the app")
	}
	req, err := scheduleScope(s, who, time.Now())
	if err != nil {
		return DailyStatus{}, err
	}
	if req.Details && !client.Details {
		return DailyStatus{}, errors.New("reconnect with alert and incident details enabled for this case")
	}
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > 70 {
		return DailyStatus{}, errors.New("enter a schedule name of 1 to 70 characters")
	}
	first, err := firstDaily(time.Now(), at)
	if err != nil {
		return DailyStatus{}, err
	}
	dir, err := library()
	if err != nil {
		return DailyStatus{}, err
	}
	// Test the exact future sign-in path before creating a Windows task.
	check, err := defender.ConnectDaily(ctx, who, req.Details)
	if err != nil {
		return DailyStatus{}, fmt.Errorf("Windows could not sign in silently as the same account. Use updates while open or reconnect. %w", err)
	}
	check.Close()
	j := dailyJob{Identity: who, Scope: scopeHash(req), DailyStatus: DailyStatus{Name: name, At: at, Through: req.To, State: "Scheduled"}}
	j.Executable, err = os.Executable()
	if err != nil {
		return DailyStatus{}, err
	}
	j.ID = freshID()
	if err = installJob(ctx, dir, j, first, s.Save, createSchedule); err != nil {
		return DailyStatus{}, err
	}
	return j.DailyStatus, nil
}

func freshID() string {
	var nonce [8]byte
	rand.Read(nonce[:])
	return fmt.Sprintf("%s-%x", time.Now().UTC().Format("20060102-150405"), nonce)
}

func installJob(ctx context.Context, dir string, j dailyJob, first time.Time, save func(context.Context, string) error, install func(string, time.Time) error) error {
	if !validSchedule(j.ID) {
		return errSchedule
	}
	base := j.name(dir)
	unlock, err := claim(base + ".run")
	if err != nil {
		return err
	}
	defer unlock()
	for _, ext := range []string{".schedule", ".tdcase", ".stop"} {
		if _, err := os.Lstat(base + ext); !os.IsNotExist(err) {
			return errSchedule
		}
	}
	if err = save(ctx, base+".tdcase"); err != nil {
		return err
	}
	if err = j.save(dir); err != nil {
		os.Remove(base + ".tdcase")
		return err
	}
	if ctx.Err() != nil || install(j.ID, first) != nil {
		os.Remove(base + ".schedule")
		os.Remove(base + ".tdcase")
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New("Windows could not register a daily task for this user. Check Task Scheduler permissions with IT. Updates while open remain available")
	}
	return nil
}

func pauseAccount(who defender.DailyIdentity) error {
	dir, err := library()
	if err != nil {
		return err
	}
	ids, err := jobIDs(dir)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if j, err := readJob(dir, id); err == nil && j.Identity == who {
			if err = os.WriteFile(j.name(dir)+".stop", nil, 0600); err != nil {
				return err
			}
		}
	}
	return nil
}

// A stop marker also cancels any worker that is currently waiting for Microsoft.
// All saved records survive stopping or re-registering a schedule.
func (a *App) StopDaily(id string) error {
	_, end, err := a.begin()
	if err != nil {
		return err
	}
	defer end()
	dir, err := library()
	if err != nil {
		return err
	}
	return stopJob(dir, id)
}

func stopJob(dir, id string) error {
	j, err := readJob(dir, id)
	if err != nil {
		return err
	}
	base := j.name(dir)
	if err = os.WriteFile(base+".stop", nil, 0600); err != nil {
		return err
	}
	deadline := time.Now().Add(12 * time.Second)
	for {
		unlock, err := claim(base + ".run")
		if err == nil {
			defer unlock()
			break
		}
		if time.Now().After(deadline) {
			return errors.New("stop requested. Wait for the current update to exit, then choose Stop again")
		}
		time.Sleep(250 * time.Millisecond)
	}
	if err = removeSchedule(id); err != nil {
		return errors.New("updates paused. Ask IT to check and remove the Windows task named " + taskName(id))
	}
	// Keep any useful unverified progress as a separate, resumable case.
	if _, e := os.Lstat(base + ".partial"); e == nil {
		db, e := timeline.New("Scheduled collection")
		if e != nil {
			return e
		}
		defer db.Close()
		if e = db.LoadCheckpoint(context.Background(), base+".partial"); e != nil {
			return e
		}
		if e = db.Save(context.Background(), filepath.Join(dir, freshID()+".tdcase")); e != nil {
			return e
		}
		clearPartial(base)
	}
	if err = os.Remove(base + ".schedule"); err != nil {
		return err
	}
	_ = os.Remove(base + ".stop")
	return nil
}

type updateFn func(context.Context, defender.DailyIdentity, defender.Scope, *timeline.Store) error

type scheduledPath struct{}

func clearPartial(base string) {
	_ = os.Remove(base + ".partial")
	timeline.ClearIntervals(base + ".partial")
}

func updateFromGraph(ctx context.Context, who defender.DailyIdentity, scope defender.Scope, s *timeline.Store) error {
	client, err := defender.ConnectDaily(ctx, who, scope.Details)
	if err != nil {
		return fmt.Errorf("Windows sign-in needs attention. Reconnect with the original work account. %w", err)
	}
	defer client.Close()
	base, ok := ctx.Value(scheduledPath{}).(string)
	if !ok {
		return errSchedule
	}
	release, err := gateCollection(filepath.Dir(base), filepath.Base(base), client, scope)
	if err != nil {
		return err
	}
	defer release()
	return client.Download(defender.Queued(ctx, true), scope, s, func(string, int, int, int) {}, s.Checkpointer(ctx, base+".partial"))
}

func runScheduled(id string) error {
	if !validSchedule(id) {
		return errSchedule
	}
	dir, err := library()
	if err != nil {
		return err
	}
	return executeJob(dir, id, time.Now(), updateFromGraph)
}

func (j dailyJob) matchesIncrement(req defender.Scope) bool {
	// Collections without an archive or extended history normalize the
	// boundary to zero. All others must stay on the recent Graph path.
	recent := req.Boundary == req.From || (req.Archive == "" && !req.Extended && req.Boundary == 0)
	return recent && req.From == j.Through && req.To > req.From && scopeHash(req) == j.Scope
}

func (j *dailyJob) advance(dir string, through int64, added int) error {
	j.State, j.RetryAt, j.PendingRows = "Scheduled", 0, 0
	j.TotalFindings += j.NewFindings
	j.Added, j.Through, j.Last, j.Message = added, through, through+ingestionDelay.Milliseconds(), ""
	return j.save(dir)
}

func executeJob(dir, id string, now time.Time, update updateFn) error {
	if !validSchedule(id) {
		return errSchedule
	}
	unlock, err := claim(filepath.Join(dir, id+".run"))
	if err != nil {
		return err
	}
	defer unlock()
	j, err := readJob(dir, id)
	if err != nil {
		return err
	}
	if j.paused(dir) || j.State == "Paused" {
		return nil
	}
	if j.RetryAt > now.UnixMilli() {
		return nil
	}
	detailsOnly := false
	if j.Last != 0 && j.State == "Scheduled" {
		due, e := firstDaily(time.UnixMilli(j.Last).In(now.Location()), j.At)
		if e != nil {
			return e
		}
		if now.Before(due) {
			if j.DetailsAt == 0 || j.DetailsAt > now.UnixMilli() {
				return nil
			}
			detailsOnly = true
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Minute)
	defer cancel()
	monitor := j
	go func() {
		every := time.NewTicker(time.Second)
		defer every.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-every.C:
				if monitor.paused(dir) {
					cancel()
					return
				}
			}
		}
	}()
	stop := func(message string) error {
		j.State, j.Message, j.Last = "Paused", message, now.UnixMilli()
		if err := j.save(dir); err != nil {
			_ = os.WriteFile(j.name(dir)+".stop", nil, 0600)
			return err
		}
		return errors.New(message)
	}
	exe, err := os.Executable()
	if err != nil || !strings.EqualFold(exe, j.Executable) {
		return stop("The installed app changed. Set up this schedule again.")
	}
	db, err := timeline.New("Scheduled collection")
	if err != nil {
		return stop("Could not allocate a workspace. Check available memory.")
	}
	defer db.Close()
	path := j.name(dir) + ".tdcase"
	if info, err := os.Lstat(path); err != nil || !info.Mode().IsRegular() || db.Load(ctx, path) != nil {
		return stop("Cannot open the encrypted snapshot. Check the Windows profile and local storage.")
	}
	req, err := scheduleScope(db, j.Identity, now)
	if err != nil {
		return stop(err.Error())
	}
	if scopeHash(req) != j.Scope || req.To < j.Through {
		return stop("The scheduled case changed. Review the original targets and dates.")
	}
	// A case save can commit before the status file does. Repair only
	// the exact next interval from the saved evidence, without a new query.
	if req.To > j.Through {
		if !j.matchesIncrement(req) {
			return stop("The scheduled case is missing an interval. Review its coverage and dates.")
		}
		added, err := db.Count(ctx, timeline.Filter{From: req.From, To: req.To})
		if err != nil {
			return stop("Could not verify the last saved interval. Review the encrypted case.")
		}
		j.NewFindings = db.Work.LastHuntCount
		j.DetailsAt = db.Work.Recovery.DetailsAt
		if err := j.advance(dir, req.To, added); err != nil {
			return err
		}
		clearPartial(j.name(dir))
		return nil
	}
	if req.To >= now.Add(-ingestionDelay).UnixMilli() {
		return nil
	}
	next, err := nextInterval(req, now, true)
	if err != nil {
		return stop(err.Error())
	}
	previous := db.Info.Rows
	if j.paused(dir) {
		return nil
	}
	if err = db.AnalyzeHunts(ctx); err != nil {
		return stop("Could not analyze the saved snapshot. The previous snapshot was kept.")
	}
	before := db.HuntKeys()
	base := j.name(dir)
	if detailsOnly {
		next = req
	}
	if info, statErr := os.Lstat(base + ".partial"); statErr == nil {
		partial, e := timeline.New("Scheduled collection")
		if e != nil {
			return stop("Cannot allocate the recovery workspace.")
		}
		defer partial.Close()
		var saved defender.Scope
		if !info.Mode().IsRegular() || partial.LoadCheckpoint(ctx, base+".partial") != nil ||
			partial.Work.OwnerBinding != j.Identity.Binding || partial.Info.Tenant != db.Info.Tenant ||
			json.Unmarshal(partial.Work.Request, &saved) != nil || partial.Info.End != saved.To || partial.Info.Start != db.Info.Start ||
			partial.Info.Rows < previous || saved.To > now.Add(-ingestionDelay).UnixMilli() ||
			(!j.matchesIncrement(saved) && !(saved.To == req.To && saved.From == req.From && scopeHash(saved) == j.Scope)) {
			return stop("Could not verify the unfinished interval. The previous snapshot was kept.")
		}
		detailsOnly = saved.To == req.To
		db, next = partial, saved
		if at := db.Work.Recovery.Due(); at > now.UnixMilli() {
			j.RetryAt, j.State = at, "Waiting"
			return j.save(dir)
		}
	} else if !os.IsNotExist(statErr) {
		return stop("Cannot read the recovery snapshot.")
	}
	if err = update(context.WithValue(ctx, scheduledPath{}, base), j.Identity, next, db); err != nil {
		if errors.Is(err, errOverlap) {
			j.State, j.RetryAt, j.Message = "Waiting", now.Add(15*time.Minute).UnixMilli(), "An overlapping collection is active. Windows will check again."
			return j.save(dir)
		}
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			j.State, j.RetryAt, j.Message = "Waiting", time.Now().Add(15*time.Minute).UnixMilli(), "Time limit reached. The next check resumes saved work."
			return j.save(dir)
		}
		if ctx.Err() != nil {
			return stop("The update stopped before completion. The previous snapshot was kept.")
		}
		return stop("Update failed. Check Windows sign-in, the selected table permissions and connectivity. " + err.Error())
	}
	policy := db.Work.Recovery
	j.DetailsAt = policy.DetailsAt
	if !policy.Reconnect && (policy.HuntingAt != 0 || policy.ArchiveAt != 0) {
		var held defender.Scope
		if json.Unmarshal(db.Work.Request, &held) != nil || !j.matchesIncrement(held) || held.To != next.To ||
			db.Work.OwnerBinding != j.Identity.Binding || db.Info.Tenant != j.Identity.Tenant || db.Info.Rows < previous || db.Info.End != held.To {
			return stop("The unfinished interval did not match the scheduled targets.")
		}
		if db.Save(ctx, base+".partial") != nil {
			return stop("Cannot save unfinished work. Check local storage.")
		}
		j.State, j.Message, j.RetryAt, j.PendingRows = "Waiting", "The last verified case is available. Windows will retry the unfinished interval.", policy.Due(), db.Info.Rows-previous
		if check := db.Info.Comparison; check != nil && check.Passes > 0 && db.Info.CountIssue() {
			j.Message = fmt.Sprintf("Final check pass %d needs another attempt. Windows will retry. The last verified case is available.", check.Passes)
		}
		return j.save(dir)
	}
	committed, err := scheduleScope(db, j.Identity, now)
	if detailsOnly && err == nil && committed.From == req.From && committed.To == req.To && scopeHash(committed) == j.Scope && db.Info.Rows == previous {
		if err = db.Save(ctx, path); err != nil {
			return stop("Could not save alert details.")
		}
		clearPartial(base)
		j.State, j.RetryAt, j.Message = "Scheduled", 0, ""
		return j.save(dir)
	}
	if err != nil || !j.matchesIncrement(committed) || committed.To != next.To || db.Info.Rows < previous {
		if db.Info.CountIssue() {
			return stop("Final count check incomplete. The previous verified snapshot was kept. Review the saved recovery case and source access.")
		}
		for _, src := range db.Info.Sources {
			if src.Issue != "" {
				return stop("The previous snapshot was kept. " + src.Name + " · " + src.Issue)
			}
		}
		return stop("Some windows were incomplete. The previous snapshot was kept. Recheck access and coverage.")
	}
	if j.paused(dir) || ctx.Err() != nil {
		return nil
	}
	if err = db.AnalyzeHunts(ctx); err != nil {
		return stop("Could not finish the scheduled hunts. The previous snapshot was kept.")
	}
	db.Work.LastHuntCount = newHuntCount(before, db.HuntKeys())
	if db.Save(ctx, path) != nil {
		return stop("Could not save the update. Check free space and Windows profile access.")
	}
	j.NewFindings = db.Work.LastHuntCount
	clearPartial(base)
	return j.advance(dir, next.To, db.Info.Rows-previous)
}

func newHuntCount(before, after []string) int {
	known := make(map[string]bool, len(before))
	for _, id := range before {
		known[id] = true
	}
	n := 0
	for _, id := range after {
		if !known[id] {
			n++
			known[id] = true
		}
	}
	return n
}
