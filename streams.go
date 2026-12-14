package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"timeline-downloader/internal/timeline"
)

// The folder is chosen in a native dialog and remembered only in this
// session. The UI cannot specify paths or start a cloud subscription.
type StreamStatus struct {
	ID, Folder, Message string
	Active, Reading     bool
	Rows, Files         int
	Updated             int64
}
type streamWatch struct {
	mu     sync.Mutex
	status StreamStatus
	cancel context.CancelFunc
	files  []timeline.StreamFile
	tenant string
}

func (a *App) StreamStatus() StreamStatus {
	a.mu.Lock()
	w := a.stream
	a.mu.Unlock()
	if w == nil {
		return StreamStatus{}
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.status
}
func (a *App) StopStream() {
	a.mu.Lock()
	w := a.stream
	a.mu.Unlock()
	if w != nil {
		w.cancel()
		w.mu.Lock()
		w.status.Active, w.status.Reading = false, false
		w.status.Message = "Folder monitoring stopped. Saved snapshots remain on this PC."
		w.mu.Unlock()
	}
}

func (a *App) WatchStream() error {
	_, end, err := a.begin()
	if err != nil {
		return err
	}
	defer end()
	if a.StreamStatus().Active {
		return errors.New("stop the current folder first")
	}
	folder, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{Title: "Select a dedicated Defender stream folder for one organization"})
	if err != nil || folder == "" {
		return err
	}
	root, err := os.OpenRoot(folder)
	if err != nil {
		return errors.New("cannot read the selected folder")
	}
	dir, err := library()
	if err != nil {
		root.Close()
		return err
	}
	ctx, cancel := context.WithCancel(a.ctx)
	w := &streamWatch{cancel: cancel, status: StreamStatus{Active: true, ID: freshID(), Folder: filepath.Base(folder), Message: "Checking for stream files…"}}
	a.mu.Lock()
	a.stream = w
	a.mu.Unlock()
	go func() {
		defer root.Close()
		defer cancel()
		for {
			w.scan(ctx, root, dir)
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Minute):
			}
		}
	}()
	return nil
}

func (w *streamWatch) scan(ctx context.Context, root *os.Root, dir string) {
	w.mu.Lock()
	if !w.status.Active || w.status.Reading {
		w.mu.Unlock()
		return
	}
	w.status.Reading = true
	status := w.status
	w.mu.Unlock()
	defer func() {
		w.mu.Lock()
		defer w.mu.Unlock()
		if ctx.Err() == nil {
			status.Reading = false
			w.status = status
		}
	}()
	files, err := timeline.StreamFiles(ctx, root)
	if err != nil {
		status.Message = "Cannot read this folder. Check its availability and permissions."
		return
	}
	if len(files) == 0 {
		status.Message = "Waiting for Defender JSON files."
		return
	}
	if slices.Equal(w.files, files) {
		status.Message = "Up to date with the selected folder."
		return
	}
	for _, old := range w.files {
		i, ok := slices.BinarySearchFunc(files, old, func(a, b timeline.StreamFile) int { return strings.Compare(a.Name, b.Name) })
		if !ok || files[i].Size < old.Size {
			status.Message = "A file was removed or shortened. The last snapshot is safe. Stop and select the folder again to start a separate case."
			return
		}
	}
	db, err := timeline.New("Defender stream")
	if err != nil {
		status.Message = "Cannot allocate a workspace for the stream."
		return
	}
	defer db.Close()
	if err = db.ReadStreams(ctx, root, files, w.tenant); err != nil {
		status.Message = err.Error() + ". Keeping the last good snapshot."
		return
	}
	if err = db.Save(ctx, filepath.Join(dir, status.ID+".tdcase")); err != nil {
		status.Message = "Could not save the encrypted stream snapshot. Check local storage."
		return
	}
	w.files, w.tenant = files, db.Info.Tenant
	status.Updated, status.Rows, status.Files = time.Now().UnixMilli(), db.Info.Rows, len(files)
	status.Message = "Up to date with the selected folder."
}
