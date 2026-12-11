//go:build windows

package api

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func openBrowser(u string) error {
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
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

type browserIncognitoCandidate struct {
	key        string
	flag       string
	executables []string
}

func windowsDefaultBrowserKey() string {
	k, err := registry.OpenKey(
		registry.CURRENT_USER,
		`Software\Microsoft\Windows\Shell\Associations\UrlAssociations\https\UserChoice`,
		registry.QUERY_VALUE,
	)
	if err != nil {
		return ""
	}
	defer k.Close()
	progID, _, err := k.GetStringValue("ProgId")
	if err != nil {
		return ""
	}
	low := strings.ToLower(strings.TrimSpace(progID))
	switch {
	case strings.Contains(low, "chrome"):
		return "chrome"
	case strings.Contains(low, "msedge"):
		return "edge"
	case strings.Contains(low, "brave"):
		return "brave"
	case strings.Contains(low, "firefox"):
		return "firefox"
	default:
		return ""
	}
}

func openBrowserIncognito(u string) error {
	if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
		return fmt.Errorf("refusing non-http URL")
	}

	pf := strings.TrimSpace(os.Getenv("ProgramFiles"))
	pf86 := strings.TrimSpace(os.Getenv("ProgramFiles(x86)"))
	local := strings.TrimSpace(os.Getenv("LocalAppData"))

	buildPaths := func(rels ...string) []string {
		var out []string
		for _, root := range []string{pf, pf86, local} {
			if root == "" {
				continue
			}
			for _, rel := range rels {
				out = append(out, filepath.Join(root, rel))
			}
		}
		return out
	}

	candidates := []browserIncognitoCandidate{
		{
			key:  "chrome",
			flag: "--incognito",
			executables: append(
				buildPaths(`Google\Chrome\Application\chrome.exe`),
				"chrome.exe",
			),
		},
		{
			key:  "edge",
			flag: "--inprivate",
			executables: append(
				buildPaths(`Microsoft\Edge\Application\msedge.exe`),
				"msedge.exe",
			),
		},
		{
			key:  "brave",
			flag: "--incognito",
			executables: append(
				buildPaths(`BraveSoftware\Brave-Browser\Application\brave.exe`),
				"brave.exe",
			),
		},
		{
			key:  "firefox",
			flag: "-private-window",
			executables: append(
				buildPaths(`Mozilla Firefox\firefox.exe`),
				"firefox.exe",
			),
		},
	}

	if pref := windowsDefaultBrowserKey(); pref != "" {
		for i, c := range candidates {
			if c.key == pref && i > 0 {
				candidates[0], candidates[i] = candidates[i], candidates[0]
				break
			}
		}
	}

	for _, c := range candidates {
		for _, cand := range c.executables {
			exe := cand
			if !filepath.IsAbs(exe) {
				resolved, err := exec.LookPath(exe)
				if err != nil {
					continue
				}
				exe = resolved
			} else if st, err := os.Stat(exe); err != nil || st.IsDir() {
				continue
			}

			cmd := exec.Command(exe, c.flag, u)
			if err := cmd.Start(); err == nil {
				go func() { _ = cmd.Wait() }()
				return nil
			}
		}
	}

	return openBrowser(u)
}
