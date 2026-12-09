//go:build !windows

package main

import (
	"os/exec"
	"runtime"
)

func hideConsoleWindow(_ *exec.Cmd) {}

func openPathInFileManager(dir string) error {
	bin := "xdg-open"
	if runtime.GOOS == "darwin" {
		bin = "open"
	}
	cmd := exec.Command(bin, dir)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
