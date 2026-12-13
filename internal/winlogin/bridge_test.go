package winlogin

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
)

func TestBridgeRouting(t *testing.T) {
	const workspace = "aa111111-aaaa-bbbb-cccc-123456789012"
	tests := []struct{ method, url, op string }{
		{"POST", "https://graph.microsoft.com/v1.0/security/runHuntingQuery", "hunt"},
		{"GET", "https://graph.microsoft.com/v1.0/security/alerts_v2/ab123", "alert"},
		{"GET", "https://graph.microsoft.com/v1.0/security/incidents/47", "incident"},
		{"POST", "https://api.loganalytics.azure.com/v1/workspaces/" + workspace + "/query", "logs"},
		{"POST", "https://api.securityplatform.microsoft.com/lake/kql/v2/rest/query", "lake"},
		{"GET", "https://graph.microsoft.com/v1.0/security/alerts_v2/other/path", ""},
		{"GET", "https://graph.microsoft.com/v1.0/security/alerts_v2/a?x=1", ""},
		{"POST", "http://graph.microsoft.com/v1.0/security/runHuntingQuery", ""},
		{"POST", "https://example.com/v1.0/security/runHuntingQuery", ""},
		{"GET", "https://graph.microsoft.com/v1.0/me", ""},
	}
	for _, tc := range tests {
		r, err := http.NewRequest(tc.method, tc.url, strings.NewReader(`{"Query":"sample"}`))
		if err != nil {
			t.Fatal(err)
		}
		v, err := translate(r)
		if v.Op != tc.op || (err == nil) != (tc.op != "") {
			t.Fatal(tc, v.Op, err)
		}
		if tc.op == "logs" && v.Workspace != workspace {
			t.Fatal("wrong workspace")
		}
	}
}
func TestFramingAndDiagnostics(t *testing.T) {
	body := []byte("{\n \"results\":[{\"id\":1234567890123456789}]}")
	var output bytes.Buffer
	enc := json.NewEncoder(&output)
	_ = enc.Encode(reply{Status: 200, Size: len(body)})
	output.Write(body)
	_ = enc.Encode(reply{Error: "unauthorized service-provided text"})
	_ = enc.Encode(reply{Size: 1 << 30})
	s := Session{output: bufio.NewReader(&output)}
	got, err := s.read()
	if err != nil || !bytes.Equal(got.data, body) || got.Status != 200 {
		t.Fatal(got, err)
	}
	if _, err = s.read(); err == nil || strings.Contains(err.Error(), "service-provided") {
		t.Fatal("unsafe diagnostic", err)
	}
	if _, err = s.read(); !errors.Is(err, ErrEnded) {
		t.Fatal("oversized payload accepted")
	}
}

func TestCanceledCommandDoesNotLeakIntoNextRequest(t *testing.T) {
	// A cancel before a command is sent must leave the stream untouched.
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	var s Session
	if _, err := s.call(ctx, request{Op: "connect"}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestOnlyKnownIdentityCodesReachTheParent(t *testing.T) {
	var b bytes.Buffer
	for _, code := range []string{"AADSTS90094", "AADSTS530035", "AADSTS50011: private context"} {
		_ = json.NewEncoder(&b).Encode(reply{Error: code})
	}
	s := Session{output: bufio.NewReader(&b)}
	if _, err := s.read(); !errors.Is(err, ErrSignIn) || !strings.Contains(err.Error(), "AADSTS90094") {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := s.read(); err == nil || strings.Contains(err.Error(), "AADSTS") || strings.Contains(err.Error(), "private") {
			t.Fatal(err)
		}
	}
}

func TestTypedCommandUsesOnlyDataFields(t *testing.T) {
	b, err := json.Marshal(request{Op: "hunt", Body: "sample"})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Authorization", "Cookie", "Token", "Password", "Secret", "URL"} {
		if strings.Contains(string(b), name) {
			t.Fatal("unexpected input field", name)
		}
	}
}
