package access

import (
	"errors"
	"io/fs"
	"strings"
	"testing"
)

func TestCatalogAndPrivacy(t *testing.T) {
	for _, a := range []string{Hunting, Alert, Incident, Logs, Lake, Component, Files, WindowsCase, BrowserCase, Login(Windows, false), Login(Windows, true), Login(Browser, false), Login(Browser, true)} {
		entry := catalog.Actions[a]
		if entry.Need == "" || entry.Check == "" || entry.Ask == "" {
			t.Fatal(a)
		}
		for code, reason := range catalog.Reasons {
			if reason.Title == "" || reason.Detail == "" {
				t.Fatal(code)
			}
			msg := New(a, code, nil).Error()
			if msg != a+" · "+code+" · "+reason.Title+". "+entry.Need || strings.Count(msg, " · ") != 2 {
				t.Fatal(msg)
			}
		}
	}
	sensitive := "sample@example.org / private text"
	for _, tc := range []struct{ input, want string }{
		{"AADSTS65001: " + sensitive, "AADSTS65001"},
		{"service AADSTS90094: " + sensitive, "AADSTS90094"},
		{"AADSTS650010000: " + sensitive, Incomplete},
		{"AADSTS530035: " + sensitive, Incomplete},
		{"AADSTS12345: " + sensitive, Incomplete},
		{sensitive, Incomplete},
	} {
		err := Identity(Windows, errors.New(tc.input), Incomplete, nil)
		if strings.Contains(err.Error(), sensitive) || !strings.Contains(err.Error(), " · "+tc.want+" · ") {
			t.Fatal(err)
		}
	}
	if IsSignal("AADSTS90094: "+sensitive) || IsSignal("HTTP 403") || !IsSignal("AADSTS90094") {
		t.Fatal("non-code payload")
	}
	if strings.Contains(New(sensitive, sensitive, nil).Error(), sensitive) {
		t.Fatal("untrusted diagnostic")
	}
	err := Local(&fs.PathError{Op: "open", Path: sensitive, Err: fs.ErrPermission})
	if !errors.Is(err, fs.ErrPermission) || strings.Contains(err.Error(), sensitive) || !strings.Contains(err.Error(), Files) {
		t.Fatal(err)
	}
	if Local(fs.ErrNotExist) != fs.ErrNotExist {
		t.Fatal("unrelated error changed")
	}
}
