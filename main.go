package main

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"timeline-downloader/internal/access"
	"timeline-downloader/internal/defender"
	"timeline-downloader/internal/timeline"
	"timeline-downloader/internal/winlogin"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--check-offline" {
		os.Exit(offlineExit(os.Stdout))
	}
	// Offline packaging test for the compiled app and its adjacent helper.
	// Only Windows can establish the origin of an installed package.
	if len(os.Args) >= 2 && os.Args[1] == "--check-store-layout" {
		expected := ""
		if len(os.Args) == 3 {
			expected = os.Args[2]
		}
		if len(os.Args) > 3 || !winlogin.StoreRegistrationMatches(expected) || !winlogin.Packaged() {
			os.Exit(1)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "--daily" {
		if len(os.Args) != 3 || runScheduled(os.Args[2]) != nil {
			os.Exit(1)
		}
		return
	}
	a := &App{}
	err := wails.Run(&options.App{
		Title: "Timeline Downloader", Width: 1480, Height: 970, MinWidth: 940, MinHeight: 620,
		AssetServer: &assetserver.Options{Assets: assets}, BackgroundColour: options.NewRGB(244, 247, 251),
		Windows:       &windows.Options{Theme: windows.Light, IsZoomControlEnabled: true},
		DragAndDrop:   &options.DragAndDrop{DisableWebViewDrop: true},
		OnStartup:     func(ctx context.Context) { a.ctx = ctx; go a.queueLoop(ctx) },
		OnBeforeClose: a.beforeClose, OnShutdown: a.shutdown,
		Bind: []interface{}{a},
	})
	if err != nil {
		log.Fatal(err)
	}
}

type App struct {
	ctx                         context.Context
	mu                          sync.Mutex
	cancel                      context.CancelFunc
	outputCancel                context.CancelFunc
	client                      *defender.Client
	store                       *timeline.Store
	changed                     bool
	rolling                     string
	recovering                  string
	recoveryStep                string
	recoveryDone, recoveryTotal int
	followID                    string
	followed                    int64
	collecting                  string
	connectedAt                 int64
	stream                      *streamWatch
	// Foreground dialogs are serialized by startOperation. Never persist these paths.
	importDir, caseDir string
}

func (a *App) beforeClose(ctx context.Context) bool {
	a.mu.Lock()
	waiting := a.followID != ""
	warn := waiting || a.changed || a.cancel != nil || a.outputCancel != nil
	a.mu.Unlock()
	if !warn {
		return false
	}
	message := "Closing stops active work. Save your investigation to keep unsaved notes, searches and bookmarks. Close now?"
	if waiting {
		message = "Closing pauses automatic recovery. Reopen the app and reconnect the original work account to continue. Save any new notes and bookmarks first. Close now?"
	}
	choice, err := runtime.MessageDialog(ctx, runtime.MessageDialogOptions{Type: runtime.QuestionDialog, Title: "Close Timeline Downloader?", Message: message, DefaultButton: "No"})
	return err != nil || choice != "Yes"
}

func (a *App) shutdown(ctx context.Context) {
	a.StopStream()
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cancel != nil {
		a.cancel()
	}
	if a.outputCancel != nil {
		a.outputCancel()
	}
	a.client.Close()
	a.client = nil
	if a.store != nil {
		a.store.Close()
		a.store = nil
	}
}

func (a *App) begin() (context.Context, func(), error) {
	return a.startOperation(false)
}

// Recovery owns a private snapshot. A foreground save or export can read
// the active investigation while it runs, with independent cancellation.
func (a *App) startOperation(output bool) (context.Context, func(), error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.outputCancel != nil || a.cancel != nil && (!output || a.recovering == "") {
		return nil, nil, errors.New("another operation is in progress")
	}
	ctx, cancel := context.WithCancel(a.ctx)
	slot := &a.cancel
	if output {
		slot = &a.outputCancel
	}
	*slot = cancel
	return ctx, func() { a.mu.Lock(); defer a.mu.Unlock(); cancel(); *slot = nil }, nil
}

func (a *App) Cancel() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.outputCancel != nil {
		a.outputCancel()
		return
	}
	if a.cancel != nil {
		if a.collecting != "" {
			if dir, err := library(); err == nil {
				_ = os.WriteFile(filepath.Join(dir, a.collecting+".hold"), nil, 0600)
			}
		}
		a.cancel()
	}
}

func (a *App) progress(name string, done, total, rows int) {
	runtime.EventsEmit(a.ctx, "progress", map[string]any{"Name": name, "Done": done, "Total": total, "Rows": rows})
}

func (a *App) Connect(tenant, clientID string, details bool, method string) (string, error) {
	ctx, finish, err := a.begin()
	if err != nil {
		return "", err
	}
	defer finish()
	var client *defender.Client
	tenant, clientID = strings.TrimSpace(tenant), strings.TrimSpace(clientID)
	if err := checkInteractiveRegistration(tenant, clientID); err != nil {
		return "", err
	}
	switch method {
	case "windows", "choose":
		client, err = defender.NativeSignIn(ctx, tenant, clientID, details, method == "choose")
	case "browser":
		client, err = defender.SignIn(ctx, tenant, clientID, details)
	default:
		return "", errors.New("choose Windows or browser sign-in")
	}
	if err != nil {
		return "", err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if ctx.Err() != nil {
		client.Close()
		return "", ctx.Err()
	}
	a.client.Close()
	a.client = client
	a.connectedAt = time.Now().UnixMilli()
	return client.User, nil
}

func (a *App) Disconnect() error {
	a.mu.Lock()
	who, scheduled := a.client.DailyIdentity()
	if a.cancel != nil {
		a.cancel()
	}
	a.client.Close()
	a.client = nil
	a.mu.Unlock()
	if scheduled {
		if err := pauseAccount(who); err != nil {
			return errors.New("disconnected. Check scheduled updates in Investigations because Windows could not pause every task")
		}
	}
	return nil
}

func (a *App) Plan(scope defender.Scope) (defender.Plan, error) {
	ctx, finish, err := a.begin()
	if err != nil {
		return defender.Plan{}, err
	}
	defer finish()
	a.mu.Lock()
	client := a.client
	a.mu.Unlock()
	if client == nil {
		return defender.Plan{}, errors.New("sign in first")
	}
	if dir, e := library(); e == nil {
		if jobs, e := recoveryList(dir); e == nil {
			for _, j := range jobs {
				if client.Owns(j.Owner, j.Tenant) {
					client.RestorePace(j.Policy)
				}
			}
		}
	}
	return client.Preflight(defender.Queued(ctx, false), scope, a.progress)
}

// Build separately so a canceled, unreadable or completely failed run never
// replaces the investigator's existing workspace.
func (a *App) replace(ctx context.Context, mode string, fill func(*timeline.Store) error) (timeline.Report, error) {
	var empty timeline.Report
	next, err := timeline.New(mode)
	if err != nil {
		return empty, access.Local(err)
	}
	if err = fill(next); err == nil {
		err = next.Summarize()
	}
	if err == nil {
		err = next.AnalyzeHunts(ctx)
	}
	if err != nil {
		next.Close()
		return empty, access.Local(err)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if ctx.Err() != nil {
		next.Close()
		return empty, ctx.Err()
	}
	if a.store != nil {
		a.store.Close()
	}
	a.store = next
	// Only an application-owned local recovery can bind a live timeline.
	next.Info.RecoveryID = ""
	a.followID, a.followed = "", 0
	a.rolling = ""
	a.changed = mode == "Microsoft Graph" && len(next.Work.Request) == 0
	return next.Info, nil
}

func (a *App) Sample() (timeline.Report, error) {
	ctx, finish, err := a.begin()
	if err != nil {
		return timeline.Report{}, err
	}
	defer finish()
	return a.replace(ctx, "Sample data", func(s *timeline.Store) error { return s.Sample(ctx) })
}

func (a *App) Collect(scope defender.Scope, chooseDestination bool) (timeline.Report, error) {
	ctx, finish, err := a.begin()
	if err != nil {
		return timeline.Report{}, err
	}
	defer finish()
	a.mu.Lock()
	client := a.client
	a.mu.Unlock()
	if client == nil {
		return timeline.Report{}, errors.New("sign in with Microsoft to continue")
	}
	var destination string
	if chooseDestination {
		destination, err = runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{Title: "Save a copy after collection", DefaultDirectory: existingFolder(a.caseDir), DefaultFilename: "investigation-" + time.Now().UTC().Format("20060102-150405") + ".tdcase", Filters: []runtime.FileFilter{{DisplayName: "Encrypted investigation", Pattern: "*.tdcase"}}})
		if err != nil || destination == "" {
			return timeline.Report{}, err
		}
		if err := checkCaseDestination(destination); err != nil {
			return timeline.Report{}, err
		}
		a.caseDir = filepath.Dir(destination)
	}
	return a.download(ctx, client, scope, nil, destination, false)
}

// This draft never queries Defender. Validate each original value before
// displaying it in an editable list where separators would add targets.
func (a *App) ImportedDevices() ([]string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.store == nil {
		return nil, noTimeline
	}
	devices, err := a.store.ImportedDevices(a.ctx)
	if err != nil {
		return nil, err
	}
	for _, device := range devices {
		if !defender.ValidDevice(device) {
			return nil, errors.New("this import contains an invalid device name. Use New collection to enter the intended targets")
		}
	}
	return devices, nil
}

// Windows rejects a file dialog whose starting folder no longer exists.
func existingFolder(path string) string {
	if path != "" && filepath.IsAbs(path) {
		if fi, err := os.Stat(path); err == nil && fi.IsDir() {
			return path
		}
	}
	return ""
}

func (a *App) ImportFiles() (timeline.Report, error) {
	ctx, finish, err := a.begin()
	if err != nil {
		return timeline.Report{}, err
	}
	defer finish()
	initial := existingFolder(a.importDir)
	if initial == "" {
		initial = existingFolder(downloadsFolder())
	}
	paths, err := runtime.OpenMultipleFilesDialog(a.ctx, runtime.OpenDialogOptions{
		DefaultDirectory: initial,
		Title:            "Open one or more timeline exports",
		Filters:          []runtime.FileFilter{{DisplayName: "Timeline exports", Pattern: "*.json;*.json.gz;*.jsonl;*.jsonl.gz;*.ndjson;*.ndjson.gz;*.csv;*.tsv;*.csv.gz;*.tsv.gz"}},
	})
	if err != nil || len(paths) == 0 {
		return timeline.Report{}, err
	}
	a.importDir = filepath.Dir(paths[0])
	return a.replace(ctx, "Imported files", func(s *timeline.Store) error { return s.Import(ctx, paths, a.progress) })
}

var noTimeline = errors.New("open a timeline first")

func (a *App) Query(f timeline.Filter) (timeline.Page, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.store == nil {
		return timeline.Page{}, noTimeline
	}
	return a.store.Query(a.ctx, f)
}

func (a *App) Raw(id int64) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.store == nil {
		return "", noTimeline
	}
	return a.store.Raw(id)
}

func (a *App) Inspect(id int64) (timeline.Inspection, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.store == nil {
		return timeline.Inspection{}, noTimeline
	}
	return a.store.Inspect(id)
}

func (a *App) Mark(id int64, on bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.store == nil {
		return noTimeline
	}
	if a.outputCancel != nil || a.cancel != nil && a.recovering == "" {
		return errors.New("finish the active task first")
	}
	err := a.store.Mark(id, on)
	if err == nil {
		a.changed = true
	}
	return err
}

func (a *App) Export(format string, f timeline.Filter) (string, error) {
	ctx, finish, err := a.startOperation(true)
	if err != nil {
		return "", err
	}
	defer finish()
	a.mu.Lock()
	store := a.store
	a.mu.Unlock()
	if store == nil {
		return "", noTimeline
	}
	desc := map[string]string{"matches": "Indicator matches", "csv": "Event summary", "jsonl": "Timeline", "jsonl.gz": "Compressed timeline", "json": "Coverage report"}[format]
	extension := format
	if format == "matches" {
		extension = "csv"
	}
	if desc == "" {
		return "", errors.New("choose an export format")
	}
	name := strings.ReplaceAll(strings.ToLower(desc), " ", "-")
	if store.Info.Mode == "Sample data" {
		name = "sample-" + name
	}
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title: "Save " + strings.ToLower(desc), DefaultFilename: name + "-" + time.Now().UTC().Format("20060102-150405") + "." + extension,
		Filters: []runtime.FileFilter{{DisplayName: desc, Pattern: "*." + extension}},
	})
	if path == "" || err != nil {
		return "", err
	}
	count, err := store.Export(ctx, path, format, f)
	if err != nil {
		return "", access.Local(err)
	}
	if format == "json" {
		return "Saved " + filepath.Base(path), nil
	}
	if format == "matches" {
		return fmt.Sprintf("Saved %d match and source rows to %s", count, filepath.Base(path)), nil
	}
	if count == 1 {
		return "Saved 1 event to " + filepath.Base(path), nil
	}
	return fmt.Sprintf("Saved %d events to %s", count, filepath.Base(path)), nil
}
