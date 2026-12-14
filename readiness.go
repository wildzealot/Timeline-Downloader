package main

import (
	"errors"
	"strings"

	"timeline-downloader/internal/winlogin"
)

type Environment struct {
	Offline                                                               OfflineReport
	Storage, Helper, Managed, Connected, Details, StoreBuild, StoreOrigin bool
	Signature                                                             string
}

func (a *App) Readiness() Environment {
	checks := offlineChecks()
	e := Environment{Offline: checks, Storage: checks.Case == checkPassed && checks.Cleanup == checkPassed, Helper: winlogin.Packaged(),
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
