package winlogin

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPackagedWindowsSignIn(t *testing.T) {
	if _, err := payload.Open("payload/Timeline.SignIn.exe"); err != nil {
		t.Skip("use scripts/Build.ps1 for desktop integration tests")
	}
	t.Setenv("LOCALAPPDATA", t.TempDir())
	path, err := companion()
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(path) != "Timeline.SignIn.exe" {
		t.Fatal("unexpected companion")
	}
	// Simulate damage before running the executable. Windows can keep a
	// recently exited image mapped briefly and prevent writing to that file.
	if err = os.WriteFile(path, []byte("damaged"), 0600); err != nil {
		t.Fatal(err)
	}
	repaired, err := companion()
	if err != nil || repaired != path {
		t.Fatal("damaged cache was not replaced", err)
	}
	cmd := exec.Command(path, "--self-test")
	configure(cmd)
	msg, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(msg), "fixed API routes ready") {
		t.Fatal(err, string(msg))
	}
	s, err := start()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	if _, err = s.call(ctx, request{Op: "connect", Tenant: "invalid", Client: "invalid"}); err == nil || err.Error() != messages["registration"].Error() {
		t.Fatal("registration validation", err)
	}
	if _, err = s.call(ctx, request{Op: "connect", Tenant: "organizations", Client: "11111111-2222-3333-4444-555555555555"}); err == nil || err.Error() != messages["window"].Error() {
		t.Fatal("window validation", err)
	}
	if _, err = s.call(ctx, request{Op: "hunt"}); !errors.Is(err, ErrEnded) {
		t.Fatal("unsigned request accepted", err)
	}
	s.Close()
	if _, err = s.call(ctx, request{Op: "hunt"}); !errors.Is(err, ErrEnded) {
		t.Fatal("reuse after close", err)
	}
}
