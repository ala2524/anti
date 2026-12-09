//go:build windows

package main

import (
	"fmt"
	"os/exec"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
)

func hideConsoleWindow(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x08000000, // CREATE_NO_WINDOW
	}
}

func openPathInFileManager(dir string) error {
	cmd := exec.Command("explorer.exe", dir)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

func openURLInDefaultBrowser(u string) error {
	if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
		return fmt.Errorf("refusing non-http URL")
	}

	verbPtr, err := windows.UTF16PtrFromString("open")
	if err == nil {
		urlPtr, uErr := windows.UTF16PtrFromString(u)
		if uErr == nil {
			if seErr := windows.ShellExecute(0, verbPtr, urlPtr, nil, nil, windows.SW_SHOWNORMAL); seErr == nil {
				return nil
			}
		}
	}

	cmd := exec.Command("rundll32", "url.dll,FileProtocolHandler", u)
	hideConsoleWindow(cmd)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("launch browser fallback: %w", err)
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
