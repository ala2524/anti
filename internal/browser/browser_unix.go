//go:build !windows

package browser

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

func platformDefaultBrowserKey() string {
	return ""
}

func platformBrowserSpecs() []browserCandidateSpec {
	home, _ := os.UserHomeDir()
	if runtime.GOOS == "darwin" {
		var chromeLS, edgeLS, braveLS []string
		if home != "" {
			chromeLS = []string{filepath.Join(home, "Library", "Application Support", "Google", "Chrome", "Local State")}
			edgeLS = []string{filepath.Join(home, "Library", "Application Support", "Microsoft Edge", "Local State")}
			braveLS = []string{filepath.Join(home, "Library", "Application Support", "BraveSoftware", "Brave-Browser", "Local State")}
		}
		return []browserCandidateSpec{
			{
				id:              "chrome",
				name:            "Google Chrome",
				incognitoFlag:   "--incognito",
				supportsProfile: true,
				executables:     []string{"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"},
				localStatePaths: chromeLS,
			},
			{
				id:              "edge",
				name:            "Microsoft Edge",
				incognitoFlag:   "--inprivate",
				supportsProfile: true,
				executables:     []string{"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge"},
				localStatePaths: edgeLS,
			},
			{
				id:              "brave",
				name:            "Brave",
				incognitoFlag:   "--incognito",
				supportsProfile: true,
				executables:     []string{"/Applications/Brave Browser.app/Contents/MacOS/Brave Browser"},
				localStatePaths: braveLS,
			},
			{
				id:              "firefox",
				name:            "Mozilla Firefox",
				incognitoFlag:   "-private-window",
				supportsProfile: false,
				executables:     []string{"/Applications/Firefox.app/Contents/MacOS/firefox"},
			},
		}
	}

	var chromeLS, edgeLS, braveLS []string
	if home != "" {
		chromeLS = []string{
			filepath.Join(home, ".config", "google-chrome", "Local State"),
			filepath.Join(home, ".config", "chromium", "Local State"),
		}
		edgeLS = []string{filepath.Join(home, ".config", "microsoft-edge", "Local State")}
		braveLS = []string{filepath.Join(home, ".config", "BraveSoftware", "Brave-Browser", "Local State")}
	}
	return []browserCandidateSpec{
		{
			id:              "chrome",
			name:            "Google Chrome",
			incognitoFlag:   "--incognito",
			supportsProfile: true,
			executables:     []string{"google-chrome", "chromium", "chromium-browser"},
			localStatePaths: chromeLS,
		},
		{
			id:              "edge",
			name:            "Microsoft Edge",
			incognitoFlag:   "--inprivate",
			supportsProfile: true,
			executables:     []string{"microsoft-edge"},
			localStatePaths: edgeLS,
		},
		{
			id:              "brave",
			name:            "Brave",
			incognitoFlag:   "--incognito",
			supportsProfile: true,
			executables:     []string{"brave-browser"},
			localStatePaths: braveLS,
		},
		{
			id:              "firefox",
			name:            "Mozilla Firefox",
			incognitoFlag:   "-private-window",
			supportsProfile: false,
			executables:     []string{"firefox"},
		},
	}
}

func openSystemDefaultURL(u string) error {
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
