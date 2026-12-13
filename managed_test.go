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
