package browser

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// ProfileInfo describes one browser profile discovered from local browser metadata (read-only).
type ProfileInfo struct {
	BrowserID   string `json:"browser_id"`
	BrowserName string `json:"browser_name"`
	ProfileDir  string `json:"profile_dir"`
	DisplayName string `json:"display_name"`
	Email       string `json:"email,omitempty"`
}

// BrowserInfo describes an installed browser and its discovered profiles.
type BrowserInfo struct {
	ID             string        `json:"id"` // chrome | edge | brave | firefox
	Name           string        `json:"name"`
	ExecutablePath string        `json:"executable_path"`
	SupportsProfile bool         `json:"supports_profile"`
	IsDefault      bool          `json:"is_default,omitempty"`
	Profiles       []ProfileInfo `json:"profiles"`
}

// ProfileMatch identifies a browser + profile matched for a target email.
type ProfileMatch struct {
	BrowserID      string `json:"browser_id"`
	BrowserName    string `json:"browser_name"`
	ExecutablePath string `json:"executable_path"`
	ProfileDir     string `json:"profile_dir"`
	DisplayName    string `json:"display_name"`
	Email          string `json:"email"`
}

// OpenOptions controls which browser, profile, or private mode opens a URL.
type OpenOptions struct {
	Browser        string // "", "auto", "default", "chrome", "edge", "brave", "firefox"
	ProfileDir     string // e.g. "Default", "Profile 1"
	AutoMatchEmail string // if ProfileDir is empty and Browser is "" or "auto" or matches, auto-select profile for this email
	Incognito      bool
}

type browserCandidateSpec struct {
	id              string
	name            string
	incognitoFlag   string
	supportsProfile bool
	executables     []string
	localStatePaths []string
}

var (
	execStartFn = startDetachedCommand
	openDefaultFn = openSystemDefaultURL
)

func startDetachedCommand(exe string, args ...string) error {
	cmd := exec.Command(exe, args...)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

// ParseChromiumLocalState parses a Chromium Local State JSON buffer (read-only)
// and extracts profile directory names, display names, and signed-in Google emails.
func ParseChromiumLocalState(raw []byte, browserID, browserName string) ([]ProfileInfo, error) {
	var parsed struct {
		Profile struct {
			InfoCache map[string]struct {
				Name                     string `json:"name"`
				UserName                 string `json:"user_name"`
				GaiaName                 string `json:"gaia_name"`
				HostedDomain             string `json:"hosted_domain"`
				ShortcutName             string `json:"shortcut_name"`
				IsEphemeral              bool   `json:"is_ephemeral"`
				IsOmittedFromProfileList bool   `json:"is_omitted_from_profile_list"`
			} `json:"info_cache"`
		} `json:"profile"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, err
	}
	out := make([]ProfileInfo, 0, len(parsed.Profile.InfoCache))
	for dir, meta := range parsed.Profile.InfoCache {
		d := strings.TrimSpace(dir)
		if d == "" || meta.IsEphemeral || meta.IsOmittedFromProfileList {
			continue
		}
		if strings.EqualFold(d, "Guest Profile") || strings.EqualFold(d, "System Profile") {
			continue
		}
		display := strings.TrimSpace(meta.Name)
		if display == "" {
			display = strings.TrimSpace(meta.GaiaName)
		}
		if display == "" {
			display = d
		}
		out = append(out, ProfileInfo{
			BrowserID:   browserID,
			BrowserName: browserName,
			ProfileDir:  d,
			DisplayName: display,
			Email:       strings.TrimSpace(meta.UserName),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		// Profiles with email first, then Default before Profile N, then alphabetical.
		aHas := out[i].Email != ""
		bHas := out[j].Email != ""
		if aHas != bHas {
			return aHas
		}
		if out[i].ProfileDir == "Default" && out[j].ProfileDir != "Default" {
			return true
		}
		if out[j].ProfileDir == "Default" && out[i].ProfileDir != "Default" {
			return false
		}
		if out[i].Email != out[j].Email {
			return strings.ToLower(out[i].Email) < strings.ToLower(out[j].Email)
		}
		return strings.ToLower(out[i].ProfileDir) < strings.ToLower(out[j].ProfileDir)
	})
	return out, nil
}

// ListBrowsersAndProfiles returns installed browsers and their discovered profiles.
func ListBrowsersAndProfiles() []BrowserInfo {
	specs := platformBrowserSpecs()
	defaultKey := platformDefaultBrowserKey()
	out := make([]BrowserInfo, 0, len(specs))

	for _, sp := range specs {
		exe := resolveFirstExecutable(sp.executables)
		if exe == "" {
			continue
		}
		var profiles []ProfileInfo
		if sp.supportsProfile {
			for _, lsPath := range sp.localStatePaths {
				if raw, err := os.ReadFile(lsPath); err == nil && len(raw) > 0 {
					if parsed, pErr := ParseChromiumLocalState(raw, sp.id, sp.name); pErr == nil {
						profiles = parsed
						break
					}
				}
			}
		}
		out = append(out, BrowserInfo{
			ID:              sp.id,
			Name:            sp.name,
			ExecutablePath:  exe,
			SupportsProfile: sp.supportsProfile,
			IsDefault:       defaultKey != "" && sp.id == defaultKey,
			Profiles:        profiles,
		})
	}

	sort.SliceStable(out, func(i, j int) bool {
		// Prefer browsers that actually have email-mapped profiles, then default browser.
		if out[i].IsDefault != out[j].IsDefault {
			return out[i].IsDefault
		}
		return len(out[i].Profiles) > len(out[j].Profiles)
	})
	return out
}

// FindProfileByEmail finds the best matching installed browser profile for email.
// If preferredBrowser is set (e.g. "chrome" or "edge"), only searches that browser first.
func FindProfileByEmail(email, preferredBrowser string) *ProfileMatch {
	cleanEmail := strings.TrimSpace(email)
	if cleanEmail == "" {
		return nil
	}
	pref := normalizeBrowserID(preferredBrowser)
	browsers := ListBrowsersAndProfiles()

	searchIn := func(onlyBrowser string) *ProfileMatch {
		for _, b := range browsers {
			if onlyBrowser != "" && b.ID != onlyBrowser {
				continue
			}
			for _, p := range b.Profiles {
				if strings.EqualFold(strings.TrimSpace(p.Email), cleanEmail) {
					return &ProfileMatch{
						BrowserID:      b.ID,
						BrowserName:    b.Name,
						ExecutablePath: b.ExecutablePath,
						ProfileDir:     p.ProfileDir,
						DisplayName:    p.DisplayName,
						Email:          p.Email,
					}
				}
			}
		}
		return nil
	}

	if pref != "" && pref != "auto" && pref != "default" {
		if m := searchIn(pref); m != nil {
			return m
		}
	}
	return searchIn("")
}

// NormalizeBrowserID normalizes user-supplied browser names.
func normalizeBrowserID(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "auto":
		return "auto"
	case "default", "system":
		return "default"
	case "chrome", "google-chrome", "google chrome":
		return "chrome"
	case "edge", "msedge", "microsoft-edge", "microsoft edge":
		return "edge"
	case "brave", "brave-browser":
		return "brave"
	case "firefox", "mozilla":
		return "firefox"
	default:
		return strings.ToLower(strings.TrimSpace(raw))
	}
}

// ValidateHTTPURL verifies rawURL is an http or https URL with a non-empty host.
func ValidateHTTPURL(rawURL string) (string, error) {
	clean := strings.TrimSpace(rawURL)
	u, err := url.Parse(clean)
	if err != nil || (!strings.EqualFold(u.Scheme, "https") && !strings.EqualFold(u.Scheme, "http")) || strings.TrimSpace(u.Host) == "" {
		return "", fmt.Errorf("refusing non-http URL")
	}
	return clean, nil
}

func sanitizeProfileDir(raw string) string {
	clean := strings.TrimSpace(raw)
	if clean == "" || strings.ContainsAny(clean, `/\`+"\x00") || strings.Contains(clean, "..") {
		return ""
	}
	return clean
}

// BuildLaunchArgs computes the browser CLI arguments for launching rawURL with profile/incognito options.
func BuildLaunchArgs(browserID, profileDir string, incognito bool, rawURL string) []string {
	var args []string
	cleanProfile := sanitizeProfileDir(profileDir)
	id := normalizeBrowserID(browserID)
	switch id {
	case "chrome", "edge", "brave":
		if cleanProfile != "" {
			args = append(args, "--profile-directory="+cleanProfile)
		}
		if incognito {
			if id == "edge" {
				args = append(args, "--inprivate")
			} else {
				args = append(args, "--incognito")
			}
		}
		args = append(args, rawURL)
	case "firefox":
		if incognito {
			args = append(args, "-private-window", rawURL)
		} else {
			args = append(args, rawURL)
		}
	default:
		args = append(args, rawURL)
	}
	return args
}

// OpenURLWithTarget opens rawURL in the requested or email-matched browser profile,
// falling back safely to the OS default browser.
func OpenURLWithTarget(rawURL string, opts OpenOptions) error {
	cleanURL, err := ValidateHTTPURL(rawURL)
	if err != nil {
		return err
	}

	reqBrowser := normalizeBrowserID(opts.Browser)
	reqProfile := strings.TrimSpace(opts.ProfileDir)

	if reqBrowser == "default" && reqProfile == "" && !opts.Incognito {
		return openDefaultFn(cleanURL)
	}

	browsers := ListBrowsersAndProfiles()
	findBrowser := func(id string) *BrowserInfo {
		for i := range browsers {
			if browsers[i].ID == id {
				return &browsers[i]
			}
		}
		return nil
	}

	// 1. Explicit browser + optional profile
	if reqBrowser != "auto" && reqBrowser != "default" {
		if b := findBrowser(reqBrowser); b != nil {
			profile := reqProfile
			if profile == "" && opts.AutoMatchEmail != "" && b.SupportsProfile {
				if m := FindProfileByEmail(opts.AutoMatchEmail, b.ID); m != nil && m.BrowserID == b.ID {
					profile = m.ProfileDir
				}
			}
			args := BuildLaunchArgs(b.ID, profile, opts.Incognito, cleanURL)
			return execStartFn(b.ExecutablePath, args...)
		}
	}

	// 2. Auto-match profile by email when browser is "auto" (or explicit profile without browser)
	if reqProfile != "" {
		for _, b := range browsers {
			if !b.SupportsProfile {
				continue
			}
			for _, p := range b.Profiles {
				if strings.EqualFold(p.ProfileDir, reqProfile) {
					args := BuildLaunchArgs(b.ID, p.ProfileDir, opts.Incognito, cleanURL)
					return execStartFn(b.ExecutablePath, args...)
				}
			}
		}
	}

	if opts.AutoMatchEmail != "" && reqBrowser != "default" {
		if m := FindProfileByEmail(opts.AutoMatchEmail, reqBrowser); m != nil {
			args := BuildLaunchArgs(m.BrowserID, m.ProfileDir, opts.Incognito, cleanURL)
			return execStartFn(m.ExecutablePath, args...)
		}
	}

	// 3. Incognito requested without specific browser -> pick best available browser
	if opts.Incognito {
		for _, b := range browsers {
			args := BuildLaunchArgs(b.ID, "", true, cleanURL)
			if err := execStartFn(b.ExecutablePath, args...); err == nil {
				return nil
			}
		}
	}

	return openDefaultFn(cleanURL)
}

func resolveFirstExecutable(candidates []string) string {
	for _, cand := range candidates {
		c := strings.TrimSpace(cand)
		if c == "" {
			continue
		}
		if filepath.IsAbs(c) {
			if st, err := os.Stat(c); err == nil && !st.IsDir() {
				return c
			}
			continue
		}
		if resolved, err := exec.LookPath(c); err == nil && resolved != "" {
			return resolved
		}
	}
	return ""
}
