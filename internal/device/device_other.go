//go:build !windows

package device

import "os/exec"

func configureHiddenCmd(cmd *exec.Cmd) {}
