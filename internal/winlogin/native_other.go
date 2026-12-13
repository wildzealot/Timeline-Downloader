//go:build !windows

package winlogin

import "os/exec"

func Packaged() bool                 { return false }
func configure(cmd *exec.Cmd)        {}
func parentWindow() (uintptr, error) { return 0, messages["unavailable"] }
func companion() (string, error)     { return "", messages["unavailable"] }
