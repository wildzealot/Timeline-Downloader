// Package access translates allowlisted failure signals into useful, safe text.
// The desktop UI uses the same catalog. No service response, credential, or
// account data is stored in this diagnostic or in the copyable support note.
package access

import (
	_ "embed"
	"encoding/json"
	"errors"
	"io/fs"
	"regexp"
	"strings"
)

const (
	Hunting      = "Graph hunting"
	Alert        = "Graph alert details"
	Incident     = "Graph incident details"
	Logs         = "Log Analytics"
	Lake         = "Sentinel data lake"
	Windows      = "Windows sign-in"
	Browser      = "Browser sign-in"
	WindowsCase  = "Windows investigation"
	BrowserCase  = "Browser investigation"
	Component    = "Windows component"
	Files        = "Local files"
	Incomplete   = "Sign-in incomplete"
	Reconnect    = "Session ended"
	Mismatch     = "Account mismatch"
	CaseMismatch = "Sign-in mismatch"
	Denied       = "HTTP 403"
	Unauthorized = "HTTP 401"
)

//go:embed guide.json
var data []byte

var catalog struct {
	Actions map[string]struct{ Need, Check, Ask string }
	Reasons map[string]struct{ Title, Detail, Ask string }
}

func init() {
	if err := json.Unmarshal(data, &catalog); err != nil {
		panic(err)
	}
}

// The short text also stands on its own in exported coverage reports.
// Preserve error identity for collection retry and partial-result handling.
type failure struct {
	message string
	cause   error
}

func (f *failure) Error() string { return f.message }
func (f *failure) Unwrap() error { return f.cause }

func New(action, reason string, cause error) error {
	a, ok := catalog.Actions[action]
	r, known := catalog.Reasons[reason]
	if !ok || !known {
		return &failure{"The requested action could not be completed. Verify your connection and access.", cause}
	}
	return &failure{action + " · " + reason + " · " + r.Title + ". " + a.Need, cause}
}

func Login(method string, details bool) string {
	if details {
		return method + " with alert details"
	}
	return method
}

var publicCode = regexp.MustCompile(`\bAADSTS[0-9]{4,8}\b`)

// EntraCode is diagnostic only. A code never authorizes an action or changes
// a user's sign-in flow. Ignore all text other than a known public code.
func EntraCode(text string) string {
	code := publicCode.FindString(text)
	if _, ok := catalog.Reasons[code]; ok {
		return code
	}
	return ""
}

func Identity(action string, err error, fallback string, cause error) error {
	var existing *failure
	if errors.As(err, &existing) {
		return err
	}
	if err != nil {
		if code := EntraCode(err.Error()); code != "" {
			fallback = code
		}
	}
	return New(action, fallback, cause)
}

func Local(err error) error {
	if errors.Is(err, fs.ErrPermission) {
		return New(Files, "File access denied", fs.ErrPermission)
	}
	return err
}

func IsSignal(code string) bool {
	return strings.HasPrefix(code, "AADSTS") && code == EntraCode(code)
}
