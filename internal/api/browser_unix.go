//go:build !windows

package api

import (
	"fmt"
	"os/exec"
	"runtime"
	"strings"
)

func openBrowser(u string) error {
	if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
		return fmt.Errorf("refusing non-http URL")
	}
	var cmd *exec.Cmd
	if runtime.GOOS == "darwin" {
		cmd = exec.Command("open", u)
	} else {
		cmd = exec.Command("xdg-open", u)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

func openBrowserIncognito(u string) error {
	if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
		return fmt.Errorf("refusing non-http URL")
	}
	if runtime.GOOS == "darwin" {
		macApps := []struct {
			name string
			flag string
		}{
			{"Google Chrome", "--incognito"},
			{"Microsoft Edge", "--inprivate"},
			{"Brave Browser", "--incognito"},
			{"Firefox", "-private-window"},
		}
		for _, app := range macApps {
			cmd := exec.Command("open", "-na", app.name, "--args", app.flag, u)
			if err := cmd.Start(); err == nil {
				go func() { _ = cmd.Wait() }()
				return nil
			}
		}
		return openBrowser(u)
	}

	linuxBins := []struct {
		bin  string
		flag string
	}{
		{"google-chrome", "--incognito"},
		{"chromium", "--incognito"},
		{"chromium-browser", "--incognito"},
		{"microsoft-edge", "--inprivate"},
		{"brave-browser", "--incognito"},
		{"firefox", "-private-window"},
	}
	for _, b := range linuxBins {
		if path, err := exec.LookPath(b.bin); err == nil {
			cmd := exec.Command(path, b.flag, u)
			if err := cmd.Start(); err == nil {
				go func() { _ = cmd.Wait() }()
				return nil
			}
		}
	}
	return openBrowser(u)
}
