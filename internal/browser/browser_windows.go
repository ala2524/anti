//go:build windows

package browser

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func platformDefaultBrowserKey() string {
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

func platformBrowserSpecs() []browserCandidateSpec {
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

	var chromeLS, edgeLS, braveLS []string
	if local != "" {
		chromeLS = []string{filepath.Join(local, `Google\Chrome\User Data\Local State`)}
		edgeLS = []string{filepath.Join(local, `Microsoft\Edge\User Data\Local State`)}
		braveLS = []string{filepath.Join(local, `BraveSoftware\Brave-Browser\User Data\Local State`)}
	}

	return []browserCandidateSpec{
		{
			id:              "chrome",
			name:            "Google Chrome",
			incognitoFlag:   "--incognito",
			supportsProfile: true,
			executables:     append(buildPaths(`Google\Chrome\Application\chrome.exe`), "chrome.exe"),
			localStatePaths: chromeLS,
		},
		{
			id:              "edge",
			name:            "Microsoft Edge",
			incognitoFlag:   "--inprivate",
			supportsProfile: true,
			executables:     append(buildPaths(`Microsoft\Edge\Application\msedge.exe`), "msedge.exe"),
			localStatePaths: edgeLS,
		},
		{
			id:              "brave",
			name:            "Brave",
			incognitoFlag:   "--incognito",
			supportsProfile: true,
			executables:     append(buildPaths(`BraveSoftware\Brave-Browser\Application\brave.exe`), "brave.exe"),
			localStatePaths: braveLS,
		},
		{
			id:              "firefox",
			name:            "Mozilla Firefox",
			incognitoFlag:   "-private-window",
			supportsProfile: false,
			executables:     append(buildPaths(`Mozilla Firefox\firefox.exe`), "firefox.exe"),
		},
	}
}

func openSystemDefaultURL(u string) error {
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
