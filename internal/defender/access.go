package defender

import (
	"context"
	"errors"
	"net/http"

	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"
	"timeline-downloader/internal/access"
	"timeline-downloader/internal/winlogin"
)

// Keep scope failures separate from transport failures. The sentinel controls
// which windows may be skipped. The diagnostic explains only what we observed.
func identityIssue(action string, err error, browser bool) error {
	if err == nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	if errors.Is(err, winlogin.ErrAccount) {
		return access.New(action, access.Mismatch, errors.Join(errAccess, winlogin.ErrAccount))
	}
	if authIssue(err) {
		return access.New(action, access.Reconnect, errAccess)
	}
	if browser || errors.Is(err, winlogin.ErrSignIn) {
		return access.Identity(action, err, access.Incomplete, errAccess)
	}
	return err
}

func serviceIssue(action string, err error, unavailable string) error {
	var authFailed *azidentity.AuthenticationFailedError
	var interaction *azidentity.AuthenticationRequiredError
	if authIssue(err) || errors.Is(err, winlogin.ErrAccount) || errors.Is(err, winlogin.ErrSignIn) {
		return identityIssue(action, err, false)
	}
	if errors.As(err, &authFailed) || errors.As(err, &interaction) || access.EntraCode(err.Error()) != "" {
		return access.Identity(action, err, access.Reconnect, errAccess)
	}
	return &temporaryFailure{reason: unavailable}
}

func denied(action string, status int) error {
	switch status {
	case http.StatusUnauthorized:
		return access.New(action, access.Unauthorized, errAccess)
	case http.StatusForbidden:
		reason := errTableAccess
		if action == access.Incident || action == access.Alert {
			reason = errAccess
		}
		return access.New(action, access.Denied, reason)
	}
	return nil
}

func historyAction(kind string) string {
	if kind == "lake" {
		return access.Lake
	}
	return access.Logs
}
