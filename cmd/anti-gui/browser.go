package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// openAppWindow launches the GUI URL in an app-mode desktop window when possible,
// falling back to the OS default browser opener.
func openAppWindow(url string) error {
	switch runtime.GOOS {
	case "windows":
		return openWindowsAppWindow(url)
	case "darwin":
		return startDetached("open", url)
	default:
		return startDetached("xdg-open", url)
	}
}

func openWindowsAppWindow(url string) error {
	appArg := "--app=" + url
	for _, browserPath := range findWindowsAppBrowsers() {
		if err := startDetached(browserPath, appArg); err == nil {
			return nil
		}
	}
	cmd := exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	hideConsoleWindow(cmd)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("launch browser fallback: %w", err)
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

func findWindowsAppBrowsers() []string {
	var candidates []string
	for _, name := range []string{"msedge.exe", "chrome.exe"} {
		if p, err := exec.LookPath(name); err == nil && p != "" {
			candidates = append(candidates, p)
		}
	}

	programFiles := strings.TrimSpace(os.Getenv("ProgramFiles"))
	programFilesX86 := strings.TrimSpace(os.Getenv("ProgramFiles(x86)"))
	localAppData := strings.TrimSpace(os.Getenv("LOCALAPPDATA"))

	relPaths := []string{
		filepath.Join("Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join("Google", "Chrome", "Application", "chrome.exe"),
	}
	for _, base := range []string{programFiles, programFilesX86, localAppData} {
		if base == "" {
			continue
		}
		for _, rel := range relPaths {
			p := filepath.Join(base, rel)
			if info, err := os.Stat(p); err == nil && !info.IsDir() {
				candidates = append(candidates, p)
			}
		}
	}

	seen := make(map[string]struct{}, len(candidates))
	unique := make([]string, 0, len(candidates))
	for _, c := range candidates {
		key := strings.ToLower(filepath.Clean(c))
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		unique = append(unique, c)
	}
	return unique
}

func startDetached(bin string, args ...string) error {
	cmd := exec.Command(bin, args...)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
