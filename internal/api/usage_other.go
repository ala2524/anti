//go:build !windows

package api

import "os/exec"

func configureHiddenCmd(_ *exec.Cmd) {}
