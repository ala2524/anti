package paths

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

const DBName = "cloud_accounts.db"
const MasterKeyFile = ".mk"

func envPath(key string) string {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return ""
	}
	return filepath.Clean(v)
}

func userHomeDir() string {
	if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
		return filepath.Clean(home)
	}
	if home := strings.TrimSpace(os.Getenv("HOME")); home != "" {
		return filepath.Clean(home)
	}
	if runtime.GOOS == "windows" {
		drive := strings.TrimSpace(os.Getenv("HOMEDRIVE"))
		path := strings.TrimSpace(os.Getenv("HOMEPATH"))
		if drive != "" && path != "" {
			return filepath.Clean(drive + path)
		}
	}
	return ""
}

var (
	dataDirEnvKeys = []string{"ANTI_DATA_DIR", "AGYRED_DATA_DIR", "AGM_DATA_DIR", "ANTIGRAVITY_AGENT_DIR"}
	dbPathEnvKeys  = []string{"ANTI_DB_PATH", "AGYRED_DB_PATH", "AGM_DB_PATH"}
)

func hasDataDirOverride() bool {
	for _, key := range dataDirEnvKeys {
		if envPath(key) != "" {
			return true
		}
	}
	return false
}

// HasDBPathOverride reports whether an explicit DB path environment variable is set.
func HasDBPathOverride() bool {
	for _, key := range dbPathEnvKeys {
		if envPath(key) != "" {
			return true
		}
	}
	return false
}

// AgentDir is the local data directory for anti.
// Override: ANTI_DATA_DIR, AGYRED_DATA_DIR, AGM_DATA_DIR, or ANTIGRAVITY_AGENT_DIR.
func AgentDir() string {
	for _, key := range dataDirEnvKeys {
		if v := envPath(key); v != "" {
			return v
		}
	}
	if home := userHomeDir(); home != "" {
		return filepath.Join(home, ".antigravity-agent")
	}
	return filepath.Join(os.TempDir(), ".antigravity-agent")
}

// EnsureAgentDir creates the standalone data directory.
func EnsureAgentDir() (string, error) {
	dir := AgentDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("create data dir %s: %w", dir, err)
	}
	return dir, nil
}

// CloudAccountsDBPath is the DB path used by this CLI (always under AgentDir unless ANTI_DB_PATH, AGYRED_DB_PATH, or AGM_DB_PATH).
func CloudAccountsDBPath() string {
	for _, key := range dbPathEnvKeys {
		if db := envPath(key); db != "" {
			return db
		}
	}
	return filepath.Join(AgentDir(), DBName)
}

// MasterKeyPath is where the standalone CLI stores its AES key (plain hex, mode 0600).
func MasterKeyPath() string {
	return filepath.Join(AgentDir(), MasterKeyFile)
}

func windowsAppDataDir(home string) string {
	if appData := envPath("APPDATA"); appData != "" {
		return appData
	}
	if home != "" {
		return filepath.Join(home, "AppData", "Roaming")
	}
	return ""
}

func windowsLocalAppDataDir(home string) string {
	if local := envPath("LOCALAPPDATA"); local != "" {
		return local
	}
	if home != "" {
		return filepath.Join(home, "AppData", "Local")
	}
	return ""
}

func configBaseDirs() []string {
	home := userHomeDir()
	var bases []string
	switch runtime.GOOS {
	case "windows":
		if appData := windowsAppDataDir(home); appData != "" {
			bases = append(bases, appData)
		}
	case "darwin":
		if home != "" {
			bases = append(bases, filepath.Join(home, "Library", "Application Support"))
		}
	default:
		if xdg := envPath("XDG_CONFIG_HOME"); xdg != "" {
			bases = append(bases, xdg)
		} else if home != "" {
			bases = append(bases, filepath.Join(home, ".config"))
		}
	}
	return uniqueStrings(bases)
}

// ElectronUserDataDirs returns legacy Antigravity Electron userData candidates (optional key sources).
func ElectronUserDataDirs() []string {
	var dirs []string
	for _, base := range configBaseDirs() {
		dirs = append(dirs,
			filepath.Join(base, "Antigravity Manager"),
			filepath.Join(base, "AntigravityManager"),
			filepath.Join(base, "antigravity-manager"),
		)
	}
	return uniqueStrings(dirs)
}

// ManagerDataDirs returns all dirs that may hold DB / .mk (standalone first).
func ManagerDataDirs() []string {
	dirs := []string{AgentDir()}
	dirs = append(dirs, ElectronUserDataDirs()...)
	if cwd, err := os.Getwd(); err == nil && cwd != "" {
		dirs = append(dirs, filepath.Join(cwd, ".config"), cwd)
	}
	return uniqueStrings(dirs)
}

func uniqueStrings(dirs []string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(dirs))
	for _, d := range dirs {
		d = strings.TrimSpace(d)
		if d == "" {
			continue
		}
		cleaned := filepath.Clean(d)
		key := cleaned
		if runtime.GOOS == "windows" {
			key = strings.ToLower(cleaned)
		}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, cleaned)
	}
	return out
}

// FindDBPath returns an existing DB, or empty if none (use EnsureStore to create).
func FindDBPath() string {
	for _, key := range dbPathEnvKeys {
		if db := envPath(key); db != "" {
			if fileExists(db) {
				return db
			}
			return ""
		}
	}
	canonical := CloudAccountsDBPath()
	if fileExists(canonical) {
		return canonical
	}
	if hasDataDirOverride() {
		return ""
	}
	for _, d := range ManagerDataDirs() {
		p := filepath.Join(d, DBName)
		if fileExists(p) {
			return p
		}
	}
	return ""
}

// FindMasterKeyPath returns first existing .mk (standalone agent dir preferred).
func FindMasterKeyPath() string {
	p := MasterKeyPath()
	if fileExists(p) {
		return p
	}
	if hasDataDirOverride() {
		return ""
	}
	for _, d := range ManagerDataDirs() {
		c := filepath.Join(d, MasterKeyFile)
		if fileExists(c) {
			return c
		}
	}
	return ""
}

// FindLocalStatePath returns Chromium Local State for legacy Electron OSCrypt keys.
func FindLocalStatePath() string {
	for _, d := range ElectronUserDataDirs() {
		p := filepath.Join(d, "Local State")
		if fileExists(p) {
			return p
		}
	}
	return ""
}

// PrimaryManagerDir is the writable standalone data dir.
func PrimaryManagerDir() string {
	return AgentDir()
}

// productFolderNames returns Application Support / Roaming folder names for a product.
// product is "ide" (or empty for fallback search).
func productFolderNames(product string) []string {
	switch strings.ToLower(strings.TrimSpace(product)) {
	case "ide":
		return []string{"Antigravity IDE", "AntigravityIDE", "Antigravity"}
	case "":
		return []string{"Antigravity IDE", "AntigravityIDE", "Antigravity", "Code"}
	default:
		return []string{"Antigravity IDE", "Antigravity"}
	}
}

// FindStateDB locates state.vscdb for ide (empty product = either/IDE/Code).
func FindStateDB(product string) string {
	names := productFolderNames(product)
	bases := configBaseDirs()
	for _, base := range bases {
		for _, name := range names {
			for _, rel := range []string{
				filepath.Join(name, "User", "globalStorage", "state.vscdb"),
				filepath.Join(name, "User", "state.vscdb"),
				filepath.Join(name, "state.vscdb"),
			} {
				p := filepath.Join(base, rel)
				if fileExists(p) {
					return p
				}
			}
		}
	}
	return ""
}

// FindIDEStateDB locates Antigravity IDE state.vscdb.
func FindIDEStateDB() string {
	return FindStateDB("ide")
}

// FindExecutableForProduct returns a GUI executable for ide.
func FindExecutableForProduct(product string) string {
	p := strings.ToLower(strings.TrimSpace(product))
	if p != "" && p != "ide" {
		return ""
	}
	home := userHomeDir()
	var candidates []string
	switch runtime.GOOS {
	case "windows":
		if local := windowsLocalAppDataDir(home); local != "" {
			candidates = append(candidates,
				filepath.Join(local, "Programs", "Antigravity IDE", "Antigravity IDE.exe"),
				filepath.Join(local, "Programs", "Antigravity", "Antigravity.exe"),
			)
		}
		for _, progEnv := range []string{"ProgramFiles", "ProgramFiles(x86)"} {
			if prog := envPath(progEnv); prog != "" {
				candidates = append(candidates,
					filepath.Join(prog, "Antigravity IDE", "Antigravity IDE.exe"),
					filepath.Join(prog, "Antigravity", "Antigravity.exe"),
				)
			}
		}
	case "darwin":
		appRoots := []string{"/Applications"}
		if home != "" {
			appRoots = append(appRoots, filepath.Join(home, "Applications"))
		}
		for _, root := range appRoots {
			candidates = append(candidates,
				filepath.Join(root, "Antigravity IDE.app", "Contents", "MacOS", "Electron"),
				filepath.Join(root, "Antigravity IDE.app", "Contents", "MacOS", "Antigravity"),
				filepath.Join(root, "Antigravity IDE.app", "Contents", "MacOS", "Antigravity IDE"),
				filepath.Join(root, "Antigravity.app", "Contents", "MacOS", "Antigravity"),
				filepath.Join(root, "Antigravity.app", "Contents", "MacOS", "Electron"),
			)
		}
	default:
		candidates = append(candidates,
			"/usr/bin/antigravity-ide",
			"/usr/local/bin/antigravity-ide",
			"/usr/bin/antigravity",
			"/usr/local/bin/antigravity",
			"/opt/antigravity/antigravity",
			"/opt/Antigravity/antigravity",
		)
		if home != "" {
			candidates = append(candidates,
				filepath.Join(home, ".local", "bin", "antigravity-ide"),
				filepath.Join(home, ".local", "bin", "antigravity"),
			)
		}
		for _, bin := range []string{"antigravity-ide", "antigravity"} {
			if found, err := exec.LookPath(bin); err == nil && found != "" {
				candidates = append(candidates, found)
			}
		}
	}
	for _, cand := range uniqueStrings(candidates) {
		if resolved, err := filepath.EvalSymlinks(cand); err == nil {
			cand = resolved
		}
		if fileExists(cand) {
			return cand
		}
	}
	return ""
}

// FindAntigravityExecutable tries common IDE install locations.
func FindAntigravityExecutable() string {
	return FindExecutableForProduct("ide")
}

func fileExists(p string) bool {
	if p == "" {
		return false
	}
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// MatchEmail reports whether haystack contains needle (case-insensitive).
func MatchEmail(haystack, needle string) bool {
	n := strings.TrimSpace(needle)
	if n == "" {
		return false
	}
	return strings.Contains(strings.ToLower(haystack), strings.ToLower(n))
}
