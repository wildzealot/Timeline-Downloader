package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/pkg/browser"
	"timeline-downloader/internal/winlogin"
)

// Only the built-in public registration can start an organization-wide review.
// The webview cannot supply an authority, app ID, redirect or arbitrary scopes.
func (a *App) ReviewOrganization(details bool) (string, error) {
	authority, client := winlogin.Registration()
	if !winlogin.PublisherBuild() || winlogin.Managed() || authority != "organizations" {
		return "", errors.New("ask the owner of your organization's registration to review consent in Entra")
	}
	ctx, done, err := a.begin()
	if err != nil {
		return "", err
	}
	defer done()
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	return reviewOrganization(ctx, client, details, browser.OpenURL)
}

var approvalID = regexp.MustCompile("(?i)^[a-f0-9]{8}(-[a-f0-9]{4}){3}-[a-f0-9]{12}$")

func reviewOrganization(ctx context.Context, client string, details bool, open func(string) error) (string, error) {
	if !approvalID.MatchString(client) || client == "00000000-0000-0000-0000-000000000000" || strings.EqualFold(client, "00000003-0000-0000-c000-000000000000") {
		return "", errors.New("check the built-in registration with the software publisher")
	}
	// Microsoft ignores the port for a registered http://localhost desktop
	// redirect. Bind before opening the browser and close on every exit.
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return "", errors.New("unable to start the local approval page. Ask IT to review the enterprise app in Entra")
	}
	host := fmt.Sprintf("localhost:%d", listener.Addr().(*net.TCPAddr).Port)
	state := rand.Text()
	const graph = "https://graph.microsoft.com/"
	scopes := []string{graph + "ThreatHunting.Read.All"}
	if details {
		scopes = append(scopes, graph+"SecurityAlert.Read.All", graph+"SecurityIncident.Read.All")
	}
	query := url.Values{
		"client_id": {client}, "redirect_uri": {"http://" + host},
		"scope": {strings.Join(scopes, " ")}, "state": {state},
	}
	result := make(chan string, 1)
	server := &http.Server{
		ReadTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second, MaxHeaderBytes: 16 << 10,
		ErrorLog: log.New(io.Discard, "", 0),
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Referrer-Policy", "no-referrer")
			w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
			response, parseErr := url.ParseQuery(r.URL.RawQuery)
			if r.Method != http.MethodGet || r.Host != host || r.URL.Path != "/" || parseErr != nil ||
				len(response["state"]) != 1 || response.Get("state") != state {
				http.Error(w, "This request does not match an active review.", http.StatusBadRequest)
				return
			}
			// A denial can include admin_consent=True. Neither a redirect nor
			// its tenant parameter establishes an identity or grants app access.
			outcome := "incomplete"
			if response.Has("error") || response.Has("error_description") {
				outcome = "declined"
			} else if len(response["admin_consent"]) == 1 && strings.EqualFold(response.Get("admin_consent"), "true") &&
				approvalID.MatchString(response.Get("tenant")) {
				outcome = "returned"
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = io.WriteString(w, "<!doctype html><title>Timeline Downloader</title><h1>Return to Timeline Downloader</h1><p>You can close this tab. Sign in separately with your analyst account to check access.</p>")
			select {
			case result <- outcome:
			default:
			}
		}),
	}
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		_ = server.Serve(listener)
	}()
	defer func() {
		end, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = server.Shutdown(end)
		_ = server.Close()
		<-stopped
	}()
	if err := open("https://login.microsoftonline.com/organizations/v2.0/adminconsent?" + query.Encode()); err != nil {
		return "", errors.New("could not open your default browser. Ask IT to review Timeline Downloader in Entra")
	}
	select {
	case outcome := <-result:
		return outcome, nil
	case <-ctx.Done():
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return "timeout", nil
		}
		return "cancelled", nil
	case <-stopped:
		return "", errors.New("the local Microsoft approval page closed. Check the enterprise application in Entra before retrying")
	}
}
