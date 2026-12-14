package main

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"timeline-downloader/internal/access"
	"timeline-downloader/internal/defender"
	"timeline-downloader/internal/timeline"
	"timeline-downloader/internal/winlogin"
)

// Sign-in policy and public client defaults are injected at build time.
func (a *App) Registration() []string {
	publicTenant, publicClient := winlogin.Registration()
	if winlogin.Managed() {
		return []string{publicTenant, publicClient, "managed"}
	}
	if winlogin.PublisherBuild() {
		return []string{publicTenant, publicClient, "publisher"}
	}
	return []string{publicTenant, publicClient}
}

// Setup is user-initiated. Never pass a tenant, pasted value or case data to
// an external site, and never let the webview launch an arbitrary target.
func (a *App) OpenSetupPage(page string) error {
	var url string
	switch page {
	case "entra":
		url = "https://entra.microsoft.com/"
	case "guide":
		url = "https://github.com/wildzealot/Timeline-Downloader/blob/main/docs/ENTRA.md"
	case "publisher":
		url = "https://github.com/wildzealot/Timeline-Downloader/blob/main/docs/PUBLISHER.md#customer-administrators"
	default:
		return errors.New("unknown registration help page")
	}
	runtime.BrowserOpenURL(a.ctx, url)
	return nil
}

type Notebook struct {
	Name, Findings        string
	Searches              map[string]timeline.Filter
	CanResume, Details    bool
	Schedulable           bool
	CaseMethod, LiveIssue string
}

func (a *App) Notebook() (Notebook, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.store == nil {
		return Notebook{}, noTimeline
	}
	work := a.store.Work
	var scope defender.Scope
	ok := len(work.Request) > 0 && json.Unmarshal(work.Request, &scope) == nil
	saved := map[string]timeline.Filter{}
	for k, v := range work.Searches {
		saved[k] = v
	}
	book := Notebook{Name: work.Name, Findings: work.Findings, Searches: saved, CanResume: ok, Details: scope.Details}
	if ok {
		book.CaseMethod = defender.CaseMethod(a.store)
		if a.client != nil {
			if err := a.client.CheckCase(a.store); err != nil {
				book.LiveIssue = err.Error()
			} else {
				_, windows := a.client.DailyIdentity()
				book.Schedulable = windows && book.CaseMethod == "windows"
			}
		}
	}
	return book, nil
}
func (a *App) edit(fn func(*timeline.Store) error) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.store == nil {
		return noTimeline
	}
	if a.outputCancel != nil || a.cancel != nil && a.recovering == "" {
		return errors.New("finish the active task first")
	}
	if err := fn(a.store); err != nil {
		return err
	}
	a.changed = true
	return nil
}
func (a *App) Note(id int64, note string) error {
	return a.edit(func(s *timeline.Store) error { return s.Note(id, note) })
}
func (a *App) Assess(name, findings string) error {
	return a.edit(func(s *timeline.Store) error {
		if len(name) > 480 || len(findings) > 40000 {
			return errors.New("shorten the investigation name or findings")
		}
		s.Work.Name, s.Work.Findings = strings.TrimSpace(name), strings.TrimSpace(findings)
		return nil
	})
}
func (a *App) Search(name string, f timeline.Filter, remove bool) error {
	return a.edit(func(s *timeline.Store) error {
		name = strings.TrimSpace(name)
		if name == "" || len(name) > 240 {
			return errors.New("enter a short name")
		}
		if remove {
			delete(s.Work.Searches, name)
		} else {
			if _, ok := s.Work.Searches[name]; ok {
				return errors.New("a search with that name already exists")
			}
			f.Page = 1
			s.Work.Searches[name] = f
		}
		return nil
	})
}

func (a *App) Analyze(kind, query string, cut int64) (timeline.Analysis, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.store == nil {
		return timeline.Analysis{}, noTimeline
	}
	return a.store.Analyze(a.ctx, kind, query, cut)
}
func (a *App) Alerts() ([]timeline.Alert, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.store == nil {
		return nil, noTimeline
	}
	return a.store.Alerts(a.ctx)
}
func (a *App) Portal(kind, id string) error {
	url, err := defender.PortalURL(kind, id)
	if err != nil {
		return err
	}
	runtime.BrowserOpenURL(a.ctx, url)
	return nil
}
func (a *App) Document(kind string) (string, error) {
	ctx, finish, err := a.startOperation(true)
	if err != nil {
		return "", err
	}
	defer finish()
	a.mu.Lock()
	s := a.store
	a.mu.Unlock()
	if s == nil {
		return "", noTimeline
	}
	desc := map[string]string{"case": "Investigation", "executive": "Executive summary", "technical": "Technical report", "evidence": "Evidence package"}[kind]
	if desc == "" {
		return "", errors.New("choose a report")
	}
	ext := map[string]string{"case": ".tdcase", "executive": ".html", "technical": ".html", "evidence": ".zip"}[kind]
	prefix := ""
	if s.Info.Mode == "Sample data" {
		prefix = "sample-"
	}
	start := ""
	if kind == "case" {
		start = existingFolder(a.caseDir)
	}
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{Title: "Save " + desc, DefaultDirectory: start, DefaultFilename: prefix + kind + "-" + time.Now().UTC().Format("20060102-150405") + ext, Filters: []runtime.FileFilter{{DisplayName: desc, Pattern: "*" + ext}}})
	if err != nil || path == "" {
		return "", err
	}
	if !strings.HasSuffix(strings.ToLower(path), ext) {
		return "", errors.New("choose a filename ending in " + ext)
	}
	if kind == "case" {
		if err = checkCaseDestination(path); err != nil {
			return "", err
		}
		if err = s.Save(ctx, path); err != nil {
			return "", access.Local(err)
		}
		a.caseDir = filepath.Dir(path)
		a.mu.Lock()
		a.changed = false
		a.mu.Unlock()
	} else if err = s.ReportFile(ctx, path, kind); err != nil {
		return "", access.Local(err)
	}
	return "Saved " + filepath.Base(path), nil
}
func library() (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	dir = filepath.Join(dir, "Timeline Downloader", "Collections")
	return dir, access.Local(os.MkdirAll(dir, 0700))
}

var localName = regexp.MustCompile("^[0-9]{8}-[0-9]{6}-[a-f0-9]{16}[.]tdcase$")

// A Save dialog may point at a snapshot owned by recovery or Task Scheduler.
// Protect only the app's reserved file names inside its collection directory.
func checkCaseDestination(path string) error {
	if !strings.HasSuffix(strings.ToLower(path), ".tdcase") {
		return errors.New("choose a .tdcase file")
	}
	if !localName.MatchString(strings.ToLower(filepath.Base(path))) {
		return nil
	}
	dir, err := library()
	if err != nil {
		return err
	}
	owner, err := os.Stat(dir)
	if err != nil {
		return access.Local(err)
	}
	target, err := os.Stat(filepath.Dir(path))
	if err != nil {
		return access.Local(err)
	}
	if os.SameFile(owner, target) {
		return errors.New("choose another file name to keep your edits separate from the app’s recovery snapshot")
	}
	return nil
}

type Saved struct {
	ID, Time string
	Bytes    int64
}

func (a *App) Library() ([]Saved, error) {
	dir, err := library()
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	out := []Saved{}
	for _, entry := range entries {
		if !localName.MatchString(entry.Name()) || !entry.Type().IsRegular() {
			continue
		}
		if info, err := entry.Info(); err == nil {
			out = append(out, Saved{entry.Name(), info.ModTime().UTC().Format(time.RFC3339), info.Size()})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Time > out[j].Time })
	return out, nil
}
func localFile(id string) (string, error) {
	if !localName.MatchString(id) {
		return "", errors.New("invalid collection reference")
	}
	dir, err := library()
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, id)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return "", errors.New("collection unavailable")
	}
	return path, nil
}
func (a *App) RemoveLocal(id string) error {
	if stream := a.StreamStatus(); stream.Active && id == stream.ID+".tdcase" {
		return errors.New("stop monitoring the stream folder before deleting its snapshot")
	}
	_, finish, err := a.begin()
	if err != nil {
		return err
	}
	defer finish()
	path, err := localFile(id)
	if err != nil {
		return err
	}
	if _, err := os.Lstat(strings.TrimSuffix(path, ".tdcase") + ".schedule"); !os.IsNotExist(err) {
		return errors.New("stop the schedule before deleting its saved case")
	}
	base := strings.TrimSuffix(path, ".tdcase")
	unlock, err := claim(base + ".busy")
	if err != nil {
		return err
	}
	defer unlock()
	if _, err := os.Lstat(base + ".queue"); !os.IsNotExist(err) {
		return errors.New("dismiss the recovery entry before deleting its local snapshot")
	}
	if err = os.Remove(path); err != nil {
		return access.Local(err)
	}
	timeline.ClearIntervals(path)
	return nil
}
func (a *App) OpenCase(id string) (timeline.Report, error) {
	ctx, finish, err := a.begin()
	if err != nil {
		return timeline.Report{}, err
	}
	defer finish()
	var path string
	if id != "" {
		path, err = localFile(id)
	} else {
		path, err = runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{Title: "Open encrypted investigation", DefaultDirectory: existingFolder(a.caseDir), Filters: []runtime.FileFilter{{DisplayName: "Timeline investigation", Pattern: "*.tdcase"}}})
	}
	if err != nil || path == "" {
		return timeline.Report{}, err
	}
	report, err := a.replace(ctx, "Investigation", func(s *timeline.Store) error {
		if id != "" {
			return s.LoadCheckpoint(ctx, path)
		}
		return s.Load(ctx, path)
	})
	if err == nil && id == "" {
		a.caseDir = filepath.Dir(path)
	}
	if err == nil && id != "" {
		if j, e := readRecovery(filepath.Dir(path), strings.TrimSuffix(id, ".tdcase")); e == nil && j.active() {
			a.mu.Lock()
			a.followID, a.followed = j.ID, j.Updated
			a.mu.Unlock()
			report.RecoveryID = j.ID
		}
	}
	return report, err
}

// Resume from the active investigation, preserving work in a separate
// authenticated snapshot. Never overwrite an analyst's original case.
func (a *App) Resume(extend bool) (timeline.Report, error) { return a.continueCase(extend, false) }

// Refresh is an opt-in foreground update. Leave a margin for ingestion,
// and never silently start a historical workspace query after a long pause.
func (a *App) Refresh() (timeline.Report, error) { return a.continueCase(true, true) }

const ingestionDelay = 30 * time.Minute

func nextInterval(scope defender.Scope, now time.Time, automatic bool) (defender.Scope, error) {
	scope.From = scope.To
	if automatic {
		if scope.From < now.Add(-29*24*time.Hour).UnixMilli() {
			return scope, errors.New("the last update is more than 29 days old. Review the history source before collecting again")
		}
		now = now.Add(-ingestionDelay)
		if scope.From >= now.UnixMilli() {
			return scope, errors.New("waiting for the ingestion window. Try again later")
		}
	}
	scope.To = now.UnixMilli()
	scope.Boundary = 0
	if automatic {
		// All automatically collected data must stay in the Graph path,
		// even when the case uses a short custom workspace boundary.
		scope.Boundary = scope.From
	}
	return scope, nil
}

func (a *App) continueCase(extend, automatic bool) (timeline.Report, error) {
	ctx, finish, err := a.begin()
	if err != nil {
		return timeline.Report{}, err
	}
	defer finish()
	a.mu.Lock()
	s, c := a.store, a.client
	a.mu.Unlock()
	if c == nil {
		return timeline.Report{}, errors.New("connect to Microsoft before resuming")
	}
	if s == nil {
		return timeline.Report{}, noTimeline
	}
	var scope defender.Scope
	if json.Unmarshal(s.Work.Request, &scope) != nil {
		return timeline.Report{}, errors.New("this investigation has no live request")
	}
	if extend {
		if s.Info.Paused || s.Info.Issues > 0 || s.Info.CountIssue() {
			return timeline.Report{}, errors.New("retry incomplete windows before extending the timeline")
		}
		scope, err = nextInterval(scope, time.Now().UTC(), automatic)
		if err != nil {
			return timeline.Report{}, err
		}
	}
	return a.download(ctx, c, scope, s, "", automatic)
}
func (a *App) download(ctx context.Context, c *defender.Client, scope defender.Scope, prior *timeline.Store, destination string, automatic bool) (timeline.Report, error) {
	if prior != nil {
		if err := c.CheckCase(prior); err != nil {
			return timeline.Report{}, err
		}
	}
	dir, err := library()
	if err != nil {
		return timeline.Report{}, err
	}
	path := filepath.Join(dir, freshID()+".tdcase")
	if automatic && a.rolling != "" {
		if candidate, err := localFile(a.rolling); err == nil {
			path = candidate
		}
	}
	id := strings.TrimSuffix(filepath.Base(path), ".tdcase")
	unlock, err := claim(filepath.Join(dir, id+".busy"))
	if err != nil {
		return timeline.Report{}, err
	}
	defer unlock()
	unlockScope, err := gateCollection(dir, id, c, scope)
	if err != nil {
		return timeline.Report{}, err
	}
	defer unlockScope()
	job := recoveryJob{RecoveryStatus: RecoveryStatus{ID: id}}
	a.mu.Lock()
	a.collecting = id
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		a.collecting = ""
		a.mu.Unlock()
		if _, err := os.Lstat(filepath.Join(dir, id+".queue")); os.IsNotExist(err) {
			_ = os.Remove(filepath.Join(dir, id+".hold"))
		}
	}()
	result, runErr := a.replace(ctx, "Microsoft Graph", func(s *timeline.Store) error {
		if prior != nil {
			if err := prior.Save(ctx, path); err != nil {
				return err
			}
			if err := s.Load(ctx, path); err != nil {
				return err
			}
		}
		err := job.collect(ctx, dir, c, scope, s, a.progress, prior == nil, false)
		if err == nil && destination != "" {
			if saveErr := s.Save(ctx, destination); saveErr != nil {
				if errors.Is(saveErr, os.ErrPermission) {
					s.Info.Warnings = append(s.Info.Warnings, access.Local(saveErr).Error())
				}
				s.Info.Warnings = append(s.Info.Warnings, "Could not save the additional copy. The encrypted local snapshot is still available. Use Save case to retry.")
			}
		}
		return err
	})
	if automatic && runErr == nil {
		a.mu.Lock()
		a.rolling = filepath.Base(path)
		a.mu.Unlock()
	}
	if runErr == nil && job.active() && job.Owner != "" {
		a.mu.Lock()
		a.followID, a.followed = id, job.Updated
		a.mu.Unlock()
		result.RecoveryID = id
	}
	return result, runErr
}
