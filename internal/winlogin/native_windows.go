package winlogin

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/windows"
)

// WAM requires the HWND of the GUI that initiated the sign-in. Never attach
// a Microsoft prompt to an unrelated foreground application.
func parentWindow() (uintptr, error) {
	h := windows.GetForegroundWindow()
	var pid uint32
	if _, err := windows.GetWindowThreadProcessId(h, &pid); err == nil && pid == uint32(os.Getpid()) && windows.IsWindowVisible(h) {
		return uintptr(h), nil
	}
	return 0, messages["window"]
}
func configure(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	cmd.Dir = filepath.Dir(cmd.Path)
}

const name = "Timeline.SignIn.exe"

func installed(digest [32]byte) (string, error) {
	executable, err := os.Executable()
	if err != nil {
		return "", err
	}
	path := filepath.Join(filepath.Dir(executable), name)
	file, err := os.ReadFile(path)
	if err != nil || sha256.Sum256(file) != digest {
		return "", errors.New("the installed Windows sign-in component is missing or changed. Ask IT to repair the package")
	}
	return path, nil
}

func Packaged() bool {
	info, err := payload.Open("payload/" + name)
	if err != nil {
		return false
	}
	defer info.Close()
	stat, err := info.Stat()
	if err != nil || stat.Size() == 0 {
		return false
	}
	if Managed() || StoreBuild() {
		_, err = companion()
		return err == nil
	}
	return true
}

func companion() (string, error) {
	file, err := payload.ReadFile("payload/" + name)
	if err != nil {
		return "", errors.New("this build does not include the Windows sign-in component. Use the complete Windows release")
	}
	digest := sha256.Sum256(file)
	if Managed() || StoreBuild() {
		return installed(digest)
	}
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	dir = filepath.Join(dir, "Timeline Downloader", "SignIn", fmt.Sprintf("%x", digest))
	if err = os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	path := filepath.Join(dir, name)
	if old, err := os.ReadFile(path); err == nil && sha256.Sum256(old) == digest {
		return path, nil
	}
	f, err := os.CreateTemp(dir, ".install-*.tmp")
	if err != nil {
		return "", err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(file)
	closed := f.Close()
	if err != nil {
		return "", err
	}
	if closed != nil {
		return "", closed
	}
	if err = os.Rename(f.Name(), path); err != nil {
		return "", err
	}
	stored, err := os.ReadFile(path)
	if err != nil || sha256.Sum256(stored) != digest {
		return "", errors.New("Windows sign-in component verification failed")
	}
	return path, nil
}
