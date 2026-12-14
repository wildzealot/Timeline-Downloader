package main

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"timeline-downloader/internal/vault"
	"timeline-downloader/internal/winlogin"
)

type Environment struct {
	Storage, Helper, Managed, Connected, Details, StoreBuild, StoreOrigin bool
	Signature                                                             string
}

// This probe uses a fixed test string and an isolated temporary directory.
// It never opens an existing case or requests a token.
func storageReady(dir string) (ok bool) {
	temp, err := os.MkdirTemp(dir, ".check-")
	if err != nil {
		return false
	}
	path := filepath.Join(temp, "probe")
	defer func() {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			ok = false
		}
		if os.Remove(temp) != nil {
			ok = false
		}
	}()
	const example = "Timeline Downloader local storage check"
	if vault.Save(context.Background(), path, func(w io.Writer) error {
		_, err := io.WriteString(w, example)
		return err
	}) != nil {
		return false
	}
	return vault.Load(path, func(r io.Reader) error {
		b, err := io.ReadAll(io.LimitReader(r, int64(len(example)+1)))
		if err != nil || string(b) != example {
			return errors.New("test record did not round trip")
		}
		return nil
	}) == nil
}

func (a *App) Readiness() Environment {
	dir, err := library()
	e := Environment{Storage: err == nil && storageReady(dir), Helper: winlogin.Packaged(),
		Signature: localSignature(), Managed: winlogin.Managed(), StoreBuild: winlogin.StoreBuild()}
	e.StoreOrigin = e.StoreBuild && windowsStoreOrigin()
	a.mu.Lock()
	defer a.mu.Unlock()
	e.Connected = a.client != nil
	e.Details = e.Connected && a.client.Details
	return e
}

func checkRegistration(tenant, app string) error {
	publicTenant, publicClient := winlogin.Registration()
	// Schedules use Microsoft's resolved tenant and the original client ID.
	if winlogin.PublisherBuild() && !strings.EqualFold(app, publicClient) {
		return errors.New("this installation uses the shared Timeline Downloader registration. Reconnect with the original build for an older case")
	}
	if winlogin.Managed() && (publicTenant == "" || publicClient == "" || !strings.EqualFold(tenant, publicTenant) || !strings.EqualFold(app, publicClient)) {
		return errors.New("use the directory and application configured by your organization")
	}
	return nil
}

func checkInteractiveRegistration(tenant, app string) error {
	if winlogin.PublisherBuild() && tenant != "organizations" {
		return errors.New("sign in with your work or school account using the built-in registration")
	}
	return checkRegistration(tenant, app)
}
