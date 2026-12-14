package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"timeline-downloader/internal/defender"
	"timeline-downloader/internal/timeline"
	"timeline-downloader/internal/vault"
)

// Nothing in this index grants access. Before any service request the loaded
// case, scope and active interactive sign-in must independently agree.
type RecoveryStatus struct {
	Tables                                        []TableProgress
	ID, Name, State, Message                      string
	Due, Updated, HuntingAt, ArchiveAt, DetailsAt int64
	Rows, Windows, Gaps                           int
	SourceMatches, Processed, Planned             int
	CollectionPasses, FinalPasses, Recovered      int
	Step                                          string
	Limited, UpdateAvailable                      bool
}
type TableProgress struct {
	Name                string
	Rows, Windows, Gaps int
}

var errOverlap = errors.New("an overlapping collection is active. Open Investigations to follow it or pause it first")

type recoveryJob struct {
	RecoveryStatus
	Owner, Tenant string
	Key           [32]byte
	From, To      int64
	Details       bool
	Policy        timeline.Recovery
}

func collectionKey(s defender.Scope) [32]byte {
	canonical := func(list []string) []string {
		a := slices.Clone(list)
		for i := range a {
			a[i] = strings.ToLower(a[i])
		}
		slices.Sort(a)
		return slices.Compact(a)
	}
	s.Accounts = canonical(s.Accounts)
	s.Devices = canonical(s.Devices)
	s.Tables = canonical(s.Tables)
	s.Details = false
	return scopeHash(s)
}

func (j recoveryJob) save(dir string) error {
	if !validSchedule(j.ID) {
		return errSchedule
	}
	return vault.Save(context.Background(), filepath.Join(dir, j.ID+".queue"), func(w io.Writer) error { return json.NewEncoder(w).Encode(j) })
}
func readRecovery(dir, id string) (recoveryJob, error) {
	var j recoveryJob
	if !validSchedule(id) {
		return j, errSchedule
	}
	path := filepath.Join(dir, id+".queue")
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return j, errSchedule
	}
	err = vault.Load(path, func(r io.Reader) error {
		dec := json.NewDecoder(io.LimitReader(r, 65536))
		if dec.Decode(&j) != nil || dec.Decode(new(any)) != io.EOF || j.ID != id || j.Owner == "" || j.From >= j.To {
			return errSchedule
		}
		return nil
	})
	return j, err
}
func recoveryList(dir string) ([]recoveryJob, error) {
	files, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var jobs []recoveryJob
	for _, f := range files {
		id, ok := strings.CutSuffix(f.Name(), ".queue")
		if !ok || !validSchedule(id) {
			continue
		}
		j, err := readRecovery(dir, id)
		if err != nil {
			j = recoveryJob{RecoveryStatus: RecoveryStatus{ID: id, Name: "Local checkpoint", State: "Review", Message: "The recovery index could not be read. Open the local snapshot to review coverage."}}
		}
		jobs = append(jobs, j)
	}
	slices.SortStableFunc(jobs, func(a, b recoveryJob) int { return time.UnixMilli(a.Updated).Compare(time.UnixMilli(b.Updated)) })
	return jobs, nil
}

func (j *recoveryJob) update(db *timeline.Store, scope defender.Scope, finished bool) {
	r := db.Work.Recovery
	j.Owner, j.Tenant, j.Key, j.From, j.To, j.Details = db.Work.OwnerBinding, db.Info.Tenant, collectionKey(scope), scope.From, scope.To, scope.Details
	j.Name = db.Work.Name
	if j.Name == "" {
		j.Name = db.Info.Scope
	}
	if name := []rune(j.Name); len(name) > 120 {
		j.Name = string(name[:117]) + "…"
	}
	j.Tables = nil
	j.SourceMatches = db.Work.SourceMatches
	j.Limited = false
	j.CollectionPasses, j.FinalPasses, j.Recovered = db.Info.CollectionPasses, 0, 0
	if check := db.Info.Comparison; check != nil {
		j.FinalPasses, j.Recovered = check.Passes, check.Recovered
	}
	for _, gap := range db.Info.GraphRecovery {
		if gap.State == "Waiting" && r.HuntingAt > 0 && !r.LocalRetry {
			j.Limited = true
		}
	}
	indices := map[string]int{}
	j.Windows = 0
	for _, v := range db.Info.Sources {
		i, ok := indices[v.Name]
		if !ok {
			i = len(j.Tables)
			indices[v.Name] = i
			j.Tables = append(j.Tables, TableProgress{Name: v.Name})
		}
		if v.Issue != "" {
			j.Tables[i].Gaps++
			if v.Retryable && strings.Contains(v.Issue, "Microsoft Graph is throttling") {
				j.Limited = true
			}
		} else {
			if !v.Supplement {
				j.Tables[i].Windows++
				j.Windows++
			}
			j.Tables[i].Rows += v.Rows
		}
	}
	j.Policy, j.Due, j.Updated = r, r.Due(), max(j.Updated+1, time.Now().UnixMilli())
	j.HuntingAt, j.ArchiveAt, j.DetailsAt = r.HuntingAt, r.ArchiveAt, r.DetailsAt
	j.Rows, j.Gaps = db.Info.Rows, db.Info.Issues
	switch {
	case !finished:
		j.State, j.Message = "Collecting", "Each verified interval is saved locally."
	case r.Reconnect:
		j.State, j.Message = "Reconnect", "Sign in again with the original work account to resume."
	case j.Due > 0:
		j.State, j.Message = "Waiting", "Keep the app open and connected. Missing intervals will retry automatically."
		if j.Limited {
			j.Message = "Microsoft Graph limited requests. The app will resume automatically when eligible."
		}
		if j.FinalPasses > 0 && db.Info.CountIssue() {
			j.Message = "The final check will retry automatically. See Coverage for the affected tables and dates."
		}
	case db.Info.CountIssue():
		j.State, j.Message = "Review", "Incomplete — Attention Required. Review the final check in Coverage."
	case j.Gaps > 0 || db.Info.Paused:
		j.State, j.Message = "Review", "Review unresolved intervals in Coverage. Check access before retrying."
	default:
		j.State, j.Message = "Ready", "Open the updated snapshot to see the latest evidence."
		for _, d := range db.Work.Enrichment {
			if d.Issue != "" {
				j.State, j.Message = "Review", "Timeline intervals are saved. Some alert details still need review."
				break
			}
		}
	}
}
func (j recoveryJob) active() bool {
	return j.State == "Collecting" || j.State == "Waiting" || j.State == "Reconnect"
}
func held(dir, id string) bool {
	_, err := os.Lstat(filepath.Join(dir, id+".hold"))
	return !os.IsNotExist(err)
}

func (a *App) Recoveries() ([]RecoveryStatus, error) {
	dir, err := library()
	if err != nil {
		return nil, err
	}
	jobs, err := recoveryList(dir)
	if err != nil {
		return nil, err
	}
	result := []RecoveryStatus{}
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, j := range jobs {
		if j.active() {
			switch {
			case held(dir, j.ID):
				j.State, j.Message = "Paused", "Automatic recovery is paused. The local snapshot is available."
			case a.client == nil || !a.client.Owns(j.Owner, j.Tenant):
				j.State, j.Message = "Reconnect", "Connect the original account and directory to continue."
			case j.Details && !a.client.Details:
				j.State, j.Message = "Reconnect", "Reconnect with alert and incident details enabled."
			case a.recovering == j.ID:
				j.State, j.Message = "Collecting", "Verifying and saving missing intervals in the background."
				j.Step, j.Processed, j.Planned = a.recoveryStep, a.recoveryDone, a.recoveryTotal
			}
		}
		j.UpdateAvailable = j.ID == a.followID && j.Updated > a.followed && settled(j)
		result = append(result, j.RecoveryStatus)
	}
	return result, nil
}

func (a *App) RecoveryAction(id, action string) error {
	dir, err := library()
	if err != nil {
		return err
	}
	if !validSchedule(id) {
		return errSchedule
	}
	path := filepath.Join(dir, id)
	if action == "pause" {
		if _, err := readRecovery(dir, id); err != nil {
			return err
		}
		if err := os.WriteFile(path+".hold", nil, 0600); err != nil {
			return err
		}
		a.mu.Lock()
		if a.recovering == id && a.cancel != nil {
			a.cancel()
		}
		a.mu.Unlock()
		return nil
	}
	unlock, err := claim(path + ".busy")
	if err != nil {
		return err
	}
	defer unlock()
	j, err := readRecovery(dir, id)
	if err != nil {
		if action == "dismiss" {
			if info, e := os.Lstat(path + ".queue"); e == nil && info.Mode().IsRegular() {
				return os.Remove(path + ".queue")
			}
		}
		return err
	}
	switch action {
	case "resume":
		if !j.active() {
			return errors.New("open the updated case to review coverage")
		}
		release, err := claim(filepath.Join(dir, fmt.Sprintf("%x.collect", j.Key)))
		if err != nil {
			return errOverlap
		}
		defer release()
		jobs, err := recoveryList(dir)
		if err != nil {
			return err
		}
		for _, other := range jobs {
			if other.Owner == j.Owner && other.Tenant == j.Tenant && other.overlaps(dir, id, j.Key, j.From, j.To) {
				return errOverlap
			}
		}
		return os.Remove(path + ".hold")
	case "dismiss":
		if j.active() && !held(dir, id) {
			return errors.New("pause recovery first")
		}
		if err := os.Remove(path + ".queue"); err != nil {
			return err
		}
		_ = os.Remove(path + ".hold")
		a.mu.Lock()
		if a.followID == id {
			a.followID, a.followed = "", 0
		}
		a.mu.Unlock()
		return nil
	}
	return errSchedule
}

func (j recoveryJob) overlaps(dir, id string, key [32]byte, from, to int64) bool {
	return j.ID != id && j.Key == key && j.active() && !held(dir, j.ID) && j.From < to && from < j.To
}

// One process at a time may issue requests for a given owner/scope. Refuse
// overlapping active jobs rather than letting two copies consume the quota.
func gateCollection(dir, id string, c *defender.Client, scope defender.Scope) (func(), error) {
	return gateScope(dir, id, c, collectionKey(scope), scope.From, scope.To)
}

func gateScope(dir, id string, c *defender.Client, key [32]byte, from, to int64) (func(), error) {
	release, err := claim(filepath.Join(dir, fmt.Sprintf("%x.collect", key)))
	if err != nil {
		return nil, errOverlap
	}
	jobs, err := recoveryList(dir)
	if err != nil {
		release()
		return nil, err
	}
	for _, j := range jobs {
		if !c.Owns(j.Owner, j.Tenant) {
			continue
		}
		c.RestorePace(j.Policy)
		if j.overlaps(dir, id, key, from, to) {
			release()
			return nil, errOverlap
		}
	}
	return release, nil
}

func (j *recoveryJob) collect(ctx context.Context, dir string, c *defender.Client, scope defender.Scope, s *timeline.Store, progress timeline.Progress, reviewed, background bool) error {
	path := filepath.Join(dir, j.ID+".tdcase")
	save := s.Checkpointer(ctx, path)
	started := false
	checkpoint := func(full bool) error {
		if held(dir, j.ID) {
			return context.Canceled
		}
		if err := save(full); err != nil {
			return fmt.Errorf("cannot save recovery file: %w", err)
		}
		// The first full write persists the approved scope before the first
		// network call. Subsequent index updates never contain raw events.
		if !started || !full {
			started = true
			j.update(s, scope, false)
			if j.Owner != "" {
				return j.save(dir)
			}
		}
		return nil
	}
	download := c.Download
	if reviewed {
		download = c.DownloadReviewed
	}
	err := download(defender.Queued(ctx, background), scope, s, progress, checkpoint)
	if !started {
		return err
	}
	if ctx.Err() != nil || errors.Is(err, context.Canceled) {
		return errors.New("collection paused. Open Investigations to continue from the last encrypted checkpoint")
	}
	j.update(s, scope, true)
	if err != nil {
		j.State, j.Message = "Review", "Collection stopped. Review the saved case and local storage before retrying."
	}
	if j.Owner != "" {
		if !background && !j.active() {
			if removeErr := os.Remove(filepath.Join(dir, j.ID+".queue")); removeErr != nil && !os.IsNotExist(removeErr) {
				return removeErr
			}
		} else if saveErr := j.save(dir); saveErr != nil {
			return saveErr
		}
	}
	return err
}

func (a *App) queueLoop(ctx context.Context) {
	tick := time.NewTicker(12 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			a.recoverOne()
		}
	}
}
func (a *App) recoverOne() {
	a.mu.Lock()
	connected := a.client != nil && a.cancel == nil
	a.mu.Unlock()
	if !connected {
		return
	}
	dir, err := library()
	if err != nil {
		return
	}
	jobs, err := recoveryList(dir)
	if err != nil {
		return
	}
	if len(jobs) == 0 {
		return
	}
	ctx, end, err := a.begin()
	if err != nil {
		return
	}
	defer end()
	a.mu.Lock()
	c, connectedAt := a.client, a.connectedAt
	a.mu.Unlock()
	if c == nil {
		return
	}
	eligible := func(job recoveryJob) bool {
		return c.Owns(job.Owner, job.Tenant) && (!job.Details || c.Details) && (job.State != "Reconnect" || connectedAt > job.Updated)
	}
	visitAvailable(ctx, dir, jobs, eligible, func(job recoveryJob) bool {
		// Take the scope lock before opening a potentially large encrypted
		// case. A competing process must not stall unrelated collections.
		release, err := gateScope(dir, job.ID, c, job.Key, job.From, job.To)
		if err != nil {
			return false
		}
		defer release()
		a.mu.Lock()
		if c != a.client || ctx.Err() != nil {
			a.mu.Unlock()
			return true
		}
		a.recovering, a.recoveryStep = job.ID, "Opening encrypted checkpoint"
		a.recoveryDone, a.recoveryTotal = 0, 0
		a.mu.Unlock()
		defer func() { a.mu.Lock(); a.recovering = ""; a.mu.Unlock() }()
		resumeQueued(ctx, dir, job, c, func(step string, done, total, rows int) {
			a.mu.Lock()
			a.recoveryStep, a.recoveryDone, a.recoveryTotal = step, done, total
			a.mu.Unlock()
		})
		return true
	})
}

// A scan can race a pause, a new deadline or a sign-in change. Recheck
// the current encrypted entry while holding its lock, then run at most one
// available job. Unavailable jobs keep their original position for next time.
func visitAvailable(ctx context.Context, dir string, jobs []recoveryJob, eligible func(recoveryJob) bool, visit func(recoveryJob) bool) {
	ready := func(j recoveryJob) bool {
		return j.active() && (j.State == "Collecting" || j.Due <= time.Now().UnixMilli()) && !held(dir, j.ID) && eligible(j)
	}
	for _, candidate := range jobs {
		if ctx.Err() != nil {
			return
		}
		if !ready(candidate) {
			continue
		}
		unlock, err := claim(filepath.Join(dir, candidate.ID+".busy"))
		if err != nil {
			continue
		}
		handled := func() bool {
			defer unlock()
			current, err := readRecovery(dir, candidate.ID)
			return err == nil && ready(current) && ctx.Err() == nil && visit(current)
		}()
		if handled {
			return
		}
	}
}

func resumeQueued(ctx context.Context, dir string, j recoveryJob, c *defender.Client, progress timeline.Progress) {
	base := filepath.Join(dir, j.ID)
	fail := func() {
		j.State, j.Message = "Review", "Recovery stopped. Open the snapshot and check access, coverage and local storage."
		_ = j.save(dir)
	}
	db, err := timeline.New("Microsoft Graph")
	if err != nil {
		fail()
		return
	}
	defer db.Close()
	var scope defender.Scope
	if err = db.LoadCheckpoint(ctx, base+".tdcase"); err != nil || c.CheckCase(db) != nil || json.Unmarshal(db.Work.Request, &scope) != nil || collectionKey(scope) != j.Key || scope.From != j.From || scope.To != j.To || scope.Details != j.Details {
		if ctx.Err() == nil {
			fail()
		}
		return
	}
	if !db.Info.Paused && db.Info.Comparison != nil && db.Info.Comparison.Automatic && db.Work.Recovery.Due() == 0 && !db.Work.Recovery.Reconnect {
		j.update(db, scope, true)
		_ = j.save(dir)
		return
	}
	if err = j.collect(ctx, dir, c, scope, db, progress, false, true); err != nil && ctx.Err() == nil && !held(dir, j.ID) {
		fail()
	}
}
