// Package winlogin transports scoped Microsoft queries to the local
// MSAL.NET broker companion. It never exchanges credentials with the UI.
package winlogin

import (
	"bufio"
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"

	"timeline-downloader/internal/access"
)

//go:embed payload/*
var payload embed.FS

// Set only by the signed, single-directory MSIX build.
var enterprise, publicClient, publicTenant string

// Only a publisher build supplies the public ID for the multitenant desktop
// registration. Entra resolves the actual directory during interactive sign-in.
var publisherClient string

func PublisherBuild() bool { return publisherClient != "" }

// A Store build ships its helper inside the MSIX but does not lock sign-in
// to any one tenant. This flag alone is never evidence of Store certification.
var storeBuild string

func StoreBuild() bool { return storeBuild == "true" }

func Registration() (string, string) {
	if PublisherBuild() {
		return "organizations", publisherClient
	}
	return publicTenant, publicClient
}

// Check the compiled defaults against the intended Store package. A private
// tenant or editable registration must never enter the public Store build.
func StoreRegistrationMatches(expected string) bool {
	return StoreBuild() && !Managed() && publicTenant == "" && publicClient == "" && publisherClient == expected
}

func Managed() bool { return enterprise == "true" }

type request struct {
	Op, Tenant, Client               string
	Window                           uintptr
	Owner                            uint32
	Details, Choose                  bool
	Workspace, Lake, Reference, Body string
}
type reply struct {
	Error, User, Tenant, Retry, Binding string
	Status, Size                        int
	data                                []byte
}

var ErrEnded = errors.New("Windows connection ended. Disconnect, then sign in again")
var ErrAuth = errors.New("Windows needs you to reconnect. Sign in and retry the missing windows")
var ErrSignIn = errors.New("Microsoft sign-in did not finish")
var ErrAccount = errors.New("the work account changed")
var messages = map[string]error{
	"disconnected": ErrEnded, "reauth": ErrAuth,
	"window":       errors.New("activate the Timeline Downloader window and retry Windows sign-in"),
	"broker":       ErrSignIn,
	"registration": errors.New("enter the public application ID and directory from your Entra registration"),
	"policy":       ErrSignIn,
	"canceled":     errors.New("Microsoft sign-in or the request was canceled"),
	"account":      ErrAccount,
	"workspace":    errors.New("check the approved workspace details"),
	"network":      errors.New("could not reach Microsoft. Check the connection"),
	"unavailable":  access.New(access.Component, "Launch failed", nil),
	"request":      errors.New("unsupported Microsoft request"),
}

type Session struct {
	mu      sync.Mutex
	cmd     *exec.Cmd
	input   io.WriteCloser
	output  *bufio.Reader
	done    chan struct{}
	closed  bool
	binding string
}

func (s *Session) Close() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	s.closed = true
	_ = s.input.Close()
	select {
	case <-s.done:
	case <-time.After(2 * time.Second):
		_ = s.cmd.Process.Kill()
	}
}

func start() (*Session, error) {
	path, err := companion()
	if err != nil {
		return nil, access.New(access.Component, "Launch failed", nil)
	}
	cmd := exec.Command(path)
	configure(cmd)
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		in.Close()
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		in.Close()
		out.Close()
		return nil, access.New(access.Component, "Launch failed", nil)
	}
	s := &Session{cmd: cmd, input: in, output: bufio.NewReaderSize(out, 32768), done: make(chan struct{})}
	go func() { _ = cmd.Wait(); close(s.done) }()
	return s, nil
}

func (s *Session) read() (reply, error) {
	var res reply
	line, err := s.output.ReadSlice('\n')
	if err != nil || json.Unmarshal(line, &res) != nil || res.Size < 0 || res.Size > 96<<20 {
		return reply{}, ErrEnded
	}
	if res.Size != 0 {
		res.data = make([]byte, res.Size)
		if _, err = io.ReadFull(s.output, res.data); err != nil {
			return reply{}, ErrEnded
		}
	}
	if res.Error != "" {
		if access.IsSignal(res.Error) {
			return reply{}, fmt.Errorf("%w · %s", ErrSignIn, res.Error)
		}
		if code := messages[res.Error]; code != nil {
			return reply{}, code
		}
		return reply{}, errors.New("Windows sign-in service could not complete the request. Check registration and reconnect")
	}
	return res, nil
}

func (s *Session) call(ctx context.Context, req request) (reply, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return reply{}, ErrEnded
	}
	if err := ctx.Err(); err != nil {
		return reply{}, err
	}
	if err := json.NewEncoder(s.input).Encode(req); err != nil {
		return reply{}, ErrEnded
	}
	type result struct {
		r reply
		e error
	}
	ch := make(chan result, 1)
	go func() { r, err := s.read(); ch <- result{r, err} }()
	select {
	case result := <-ch:
		return result.r, result.e
	case <-ctx.Done():
		_, _ = io.WriteString(s.input, "cancel\n")
		// Consume the canceled response before another command can be issued.
		select {
		case <-ch:
		case <-time.After(3 * time.Second):
			_ = s.cmd.Process.Kill()
		}
		return reply{}, ctx.Err()
	}
}

func Connect(ctx context.Context, tenant, app string, details, choose bool) (*Session, string, string, error) {
	hwnd, err := parentWindow()
	if err != nil {
		return nil, "", "", err
	}
	s, err := start()
	if err != nil {
		return nil, "", "", err
	}
	r, err := s.call(ctx, request{Op: "connect", Tenant: tenant, Client: app, Window: hwnd, Owner: uint32(os.Getpid()), Details: details, Choose: choose})
	if err != nil || ctx.Err() != nil {
		s.Close()
		if ctx.Err() != nil {
			return nil, "", "", ctx.Err()
		}
		return nil, "", "", err
	}
	s.binding = r.Binding
	return s, r.User, r.Tenant, nil
}

func (s *Session) Binding() string { return s.binding }

func ConnectDaily(ctx context.Context, tenant, app, binding string, details bool) (*Session, string, string, error) {
	if len(binding) != 64 || tenant == "organizations" {
		return nil, "", "", ErrAccount
	}
	s, err := start()
	if err != nil {
		return nil, "", "", err
	}
	result, err := s.call(ctx, request{Op: "daily", Tenant: tenant, Client: app, Reference: binding, Details: details})
	if err != nil || result.Binding != binding || !strings.EqualFold(result.Tenant, tenant) {
		s.Close()
		if err == nil {
			err = ErrAccount
		}
		return nil, "", "", err
	}
	s.binding = result.Binding
	return s, result.User, result.Tenant, nil
}

func (s *Session) Prepare(ctx context.Context, kind, id, name string) error {
	_, err := s.call(ctx, request{Op: "prepare", Reference: kind, Workspace: id, Lake: name})
	return err
}

var graphID = regexp.MustCompile("^/v1[.]0/security/(alerts_v2|incidents)/([A-Za-z0-9_-][A-Za-z0-9_.-]{0,511})$")
var logsID = regexp.MustCompile("^/v1/workspaces/([0-9a-fA-F-]{36})/query$")

// Keep credentials and destination selection in the native companion. The
// parent can request specific operations only, never arbitrary endpoints.
func translate(r *http.Request) (request, error) {
	u := r.URL
	if u == nil || u.Scheme != "https" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.RawPath != "" || r.Header.Get("Authorization") != "" {
		return request{}, messages["request"]
	}
	var cmd request
	switch {
	case r.Method == "GET" && u.Host == "graph.microsoft.com":
		match := graphID.FindStringSubmatch(u.Path)
		if len(match) != 3 {
			return cmd, messages["request"]
		}
		cmd.Op = "alert"
		if match[1] == "incidents" {
			cmd.Op = "incident"
		}
		cmd.Reference = match[2]
		return cmd, nil
	case r.Method == "POST" && u.Host == "graph.microsoft.com" && u.Path == "/v1.0/security/runHuntingQuery":
		cmd.Op = "hunt"
	case r.Method == "POST" && u.Host == "api.loganalytics.azure.com":
		match := logsID.FindStringSubmatch(u.Path)
		if len(match) != 2 {
			return cmd, messages["request"]
		}
		cmd.Op, cmd.Workspace = "logs", match[1]
	case r.Method == "POST" && u.Host == "api.securityplatform.microsoft.com" && u.Path == "/lake/kql/v2/rest/query":
		cmd.Op = "lake"
	default:
		return cmd, messages["request"]
	}
	if r.Body == nil {
		return cmd, messages["request"]
	}
	data, err := io.ReadAll(io.LimitReader(r.Body, 512<<10))
	if err != nil || !json.Valid(data) {
		return cmd, messages["request"]
	}
	cmd.Body = string(data)
	return cmd, nil
}

// Do implements the Azure SDK transport interface, including Retry-After.
func (s *Session) Do(r *http.Request) (*http.Response, error) {
	if r.Body != nil {
		defer r.Body.Close()
	}
	cmd, err := translate(r)
	if err != nil {
		return nil, err
	}
	v, err := s.call(r.Context(), cmd)
	if err != nil {
		return nil, err
	}
	if v.Status < 100 || v.Status > 599 {
		return nil, ErrEnded
	}
	headers := http.Header{}
	if v.Retry != "" && !strings.ContainsAny(v.Retry, "\r\n") {
		headers.Set("Retry-After", v.Retry)
	}
	return &http.Response{Request: r, StatusCode: v.Status, Status: http.StatusText(v.Status), Header: headers, Body: io.NopCloser(bytes.NewReader(v.data)), ContentLength: int64(len(v.data))}, nil
}
