package main

import (
	"strings"
	"testing"
	"timeline-downloader/internal/winlogin"
)

// Run again with the enterprise linker flags in scripts/Test-Enterprise.ps1.
func TestManagedRegistration(t *testing.T) {
	app := &App{}
	publicTenant, publicClient := winlogin.Registration()
	policy := app.Registration()
	if winlogin.PublisherBuild() {
		if winlogin.Managed() || publicTenant != "organizations" || publicClient == "" ||
			len(policy) != 3 || policy[0] != publicTenant || policy[1] != publicClient || policy[2] != "publisher" {
			t.Fatal("expected the publisher's organizational account registration")
		}
		resolved := "bbbb2222-2222-2222-2222-222222222222"
		if checkInteractiveRegistration(publicTenant, publicClient) != nil ||
			checkInteractiveRegistration(publicTenant, "other") == nil ||
			checkInteractiveRegistration(resolved, publicClient) == nil ||
			checkInteractiveRegistration("common", publicClient) == nil ||
			checkRegistration(resolved, publicClient) != nil || checkRegistration(resolved, "other") == nil {
			t.Fatal("publisher build mixed interactive and scheduled registration rules")
		}
		return
	}
	if publicClient == "" && publicTenant == "" {
		if winlogin.Managed() || len(policy) != 2 || checkRegistration("example", "example") != nil {
			t.Fatal("portable mode must allow a user-supplied registration")
		}
		return
	}
	if !winlogin.Managed() || len(policy) != 3 || policy[2] != "managed" || policy[0] != publicTenant || policy[1] != publicClient {
		t.Fatal("expected locked registration")
	}
	if checkRegistration(strings.ToUpper(publicTenant), publicClient) != nil || checkRegistration("organizations", publicClient) == nil ||
		checkRegistration(publicTenant, "other") == nil || checkRegistration(publicClient, publicTenant) == nil {
		t.Fatal("managed connection gate did not enforce its configured identifiers")
	}
}
