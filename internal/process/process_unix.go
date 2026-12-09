//go:build !windows

package process

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

func listAllProcesses() ([]procInfo, error) {
	out, err := exec.Command("ps", "-ax", "-o", "pid=,ppid=,command=").Output()
	if err != nil {
		return nil, err
	}
	return parsePSOutput(string(out)), nil
}

func terminateProcessGraceful(pid int) error {
	proc, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	return proc.Signal(syscall.SIGTERM)
}

func killProcessForce(pid int) error {
	proc, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	return proc.Signal(syscall.SIGKILL)
}

func configureDetachedStart(cmd *exec.Cmd, exe string) {
	if exe != "" {
		cmd.Dir = filepath.Dir(exe)
	}
}
