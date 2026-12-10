package process

import (
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/ala2524/anti/internal/paths"
	"github.com/ala2524/anti/internal/target"
)

// SwitchOptions controls process lifecycle around injection.
type SwitchOptions struct {
	Target target.Target
	// Inject performs credential / sqlite writes while processes are stopped (if applicable).
	Inject func() error
	// NoRestart skips restarting the GUI after injection.
	// For agy, no restart is performed.
	NoRestart bool
}

type procInfo struct {
	pid     int
	ppid    int
	exePath string
	cmdline string
}

// SwitchFlow runs the switch lifecycle for one concrete target (not All — expand first).
func SwitchFlow(opts SwitchOptions) error {
	t := opts.Target
	if t == target.All {
		return fmt.Errorf("expand target.All before SwitchFlow")
	}
	if t != target.IDE && t != target.Agy {
		return fmt.Errorf("unsupported target %q", t)
	}

	// agy CLI: write credentials only — no GUI kill/start (switchFlow.ts isCliTarget)
	if t == target.Agy {
		if opts.Inject == nil {
			return fmt.Errorf("missing inject")
		}
		return opts.Inject()
	}

	// Capture executable path before stopping any running IDE process.
	exe := FindExecutable(t)

	if err := KillForTarget(t); err != nil {
		return fmt.Errorf("stop %s: %w", target.Label(t), err)
	}

	if opts.Inject != nil {
		if err := opts.Inject(); err != nil {
			return err
		}
	}

	if opts.NoRestart {
		return nil
	}
	if err := startExecutable(exe, t); err != nil {
		fmt.Fprintf(os.Stderr, "Warning: token injected but failed to start %s: %v\n", target.Label(t), err)
	}
	return nil
}

// KillForTarget terminates processes for ide or agy.
func KillForTarget(t target.Target) error {
	switch t {
	case target.IDE:
		return stopIDEProcesses()
	case target.Agy:
		return nil
	default:
		return fmt.Errorf("unsupported target %q", t)
	}
}

// StartForTarget launches the right app for the target.
func StartForTarget(t target.Target) error {
	return startExecutable(FindExecutable(t), t)
}

func startExecutable(exe string, t target.Target) error {
	if exe == "" {
		exe = FindExecutable(t)
	}
	if exe == "" {
		return fmt.Errorf("could not locate executable for %s", target.Label(t))
	}
	if runtime.GOOS == "darwin" {
		if bundle := macAppBundlePath(exe); bundle != "" {
			cmd := exec.Command("open", "-a", bundle)
			if err := cmd.Start(); err == nil {
				go func() { _ = cmd.Wait() }()
				return nil
			}
		}
	}
	cmd := exec.Command(exe)
	cmd.Stdout = nil
	cmd.Stderr = nil
	cmd.Stdin = nil
	cmd.Env = filteredEnvWithout("ELECTRON_RUN_AS_NODE")
	configureDetachedStart(cmd, exe)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

func filteredEnvWithout(stripKeys ...string) []string {
	env := os.Environ()
	if len(stripKeys) == 0 {
		return env
	}
	out := make([]string, 0, len(env))
	for _, item := range env {
		drop := false
		for _, k := range stripKeys {
			prefix := k + "="
			if runtime.GOOS == "windows" {
				if len(item) >= len(prefix) && strings.EqualFold(item[:len(prefix)], prefix) {
					drop = true
					break
				}
			} else if strings.HasPrefix(item, prefix) {
				drop = true
				break
			}
		}
		if !drop {
			out = append(out, item)
		}
	}
	return out
}

func macAppBundlePath(exe string) string {
	slash := filepath.ToSlash(exe)
	idx := strings.Index(strings.ToLower(slash), ".app/contents/")
	if idx <= 0 {
		return ""
	}
	return filepath.FromSlash(slash[:idx+4])
}

// FindExecutable returns a path for the given target.
func FindExecutable(t target.Target) string {
	switch t {
	case target.Agy:
		return FindAgyExecutable()
	case target.IDE:
		if p := paths.FindExecutableForProduct("ide"); p != "" {
			return p
		}
		return FindRunningExecutable(target.IDE)
	default:
		return ""
	}
}

// FindAgyExecutable locates the Antigravity CLI binary.
func FindAgyExecutable() string {
	home, _ := os.UserHomeDir()
	var candidates []string

	binNames := []string{"agy"}
	if runtime.GOOS == "windows" {
		binNames = []string{"agy.exe", "agy.cmd", "agy.bat"}
	}

	for _, name := range binNames {
		if p, err := exec.LookPath(name); err == nil && p != "" {
			candidates = append(candidates, p)
		}
	}
	if home != "" {
		for _, name := range binNames {
			candidates = append(candidates,
				filepath.Join(home, ".local", "bin", name),
				filepath.Join(home, "bin", name),
				filepath.Join(home, ".gemini", "antigravity-cli", "bin", name),
			)
		}
	}
	if runtime.GOOS == "windows" {
		if local := strings.TrimSpace(os.Getenv("LOCALAPPDATA")); local != "" {
			for _, name := range binNames {
				candidates = append(candidates,
					filepath.Join(local, "agy", "bin", name),
					filepath.Join(local, "Programs", "agy", name),
					filepath.Join(local, "Programs", "antigravity-cli", name),
				)
			}
		}
		if home != "" {
			for _, name := range binNames {
				candidates = append(candidates, filepath.Join(home, "AppData", "Local", "agy", "bin", name))
			}
		}
		if appData := strings.TrimSpace(os.Getenv("APPDATA")); appData != "" {
			for _, name := range binNames {
				candidates = append(candidates, filepath.Join(appData, "npm", name))
			}
		}
	} else {
		candidates = append(candidates,
			"/usr/local/bin/agy",
			"/opt/homebrew/bin/agy",
			"/usr/bin/agy",
		)
	}

	for _, p := range candidates {
		if resolved, err := filepath.EvalSymlinks(p); err == nil {
			p = resolved
		}
		if fileExists(p) {
			return p
		}
	}
	return ""
}

func stopIDEProcesses() error {
	procs, err := listIDEProcesses()
	if err != nil {
		return err
	}
	if len(procs) == 0 {
		return nil
	}

	// Step 1: Ask gracefully on root IDE process(es) so Electron can flush state.vscdb and close its tree cleanly.
	for _, p := range selectRootIDEProcesses(procs) {
		_ = terminateProcessGraceful(p.pid)
	}
	if waitForIDEExit(3500 * time.Millisecond) {
		return nil
	}

	// Step 2: Force-kill remaining IDE processes, terminating root processes first.
	remaining, err := listIDEProcesses()
	if err != nil {
		return err
	}
	roots := selectRootIDEProcesses(remaining)
	rootSet := make(map[int]struct{}, len(roots))
	for _, p := range roots {
		rootSet[p.pid] = struct{}{}
		_ = killProcessForce(p.pid)
	}
	for _, p := range remaining {
		if _, ok := rootSet[p.pid]; ok {
			continue
		}
		_ = killProcessForce(p.pid)
	}
	if !waitForIDEExit(2500 * time.Millisecond) {
		return fmt.Errorf("Antigravity IDE processes did not exit after termination")
	}
	return nil
}

func selectRootIDEProcesses(procs []procInfo) []procInfo {
	if len(procs) == 0 {
		return nil
	}
	pidSet := make(map[int]struct{}, len(procs))
	for _, p := range procs {
		pidSet[p.pid] = struct{}{}
	}
	var roots []procInfo
	var nonHelpers []procInfo
	for _, p := range procs {
		if isElectronHelper(p.exePath, p.cmdline) {
			continue
		}
		nonHelpers = append(nonHelpers, p)
		if _, parentIsIDE := pidSet[p.ppid]; !parentIsIDE {
			roots = append(roots, p)
		}
	}
	if len(roots) > 0 {
		return roots
	}
	if len(nonHelpers) > 0 {
		return nonHelpers
	}
	return procs
}

func waitForIDEExit(timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for {
		remaining, err := listIDEProcesses()
		if err == nil && len(remaining) == 0 {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(150 * time.Millisecond)
	}
}

func listIDEProcesses() ([]procInfo, error) {
	all, err := listAllProcesses()
	if err != nil {
		return nil, err
	}
	selfPID := os.Getpid()
	parentPID := os.Getppid()
	var matched []procInfo
	for _, p := range all {
		if isIDEProcess(p, selfPID, parentPID, runtime.GOOS) {
			matched = append(matched, p)
		}
	}
	return matched, nil
}

// FindRunningExecutable returns path of a running process matching target.
func FindRunningExecutable(t ...target.Target) string {
	want := target.IDE
	if len(t) > 0 {
		want = t[0]
	}
	if want == target.Agy {
		return FindAgyExecutable()
	}
	if want != target.IDE {
		return ""
	}
	procs, err := listIDEProcesses()
	if err != nil {
		return ""
	}
	for _, p := range procs {
		if isElectronHelper(p.exePath, p.cmdline) {
			continue
		}
		if p.exePath != "" && fileExists(p.exePath) {
			return p.exePath
		}
	}
	return ""
}

func isIDEProcess(p procInfo, selfPID, parentPID int, goos string) bool {
	if p.pid <= 0 || p.pid == selfPID || p.pid == parentPID {
		return false
	}
	return isIDEExecutable(p.exePath, p.cmdline, goos)
}

func isIDERunAsNodeSidecar(cmdline string) bool {
	lower := strings.ToLower(cmdline)
	return strings.Contains(lower, "sidecar_sdk") ||
		strings.Contains(lower, "register_loader.js") ||
		strings.Contains(lower, "--import=") ||
		strings.Contains(lower, "--ms-enable-electron-run-as-node")
}

func isIDEExecutable(exePath, cmdline, goos string) bool {
	if isIDERunAsNodeSidecar(cmdline) {
		return false
	}
	exe := strings.TrimSpace(exePath)
	if exe == "" {
		exe = extractCommandPath(cmdline, fileExists)
	}
	if exe == "" {
		return false
	}
	slash := strings.ToLower(strings.ReplaceAll(exe, "\\", "/"))
	base := strings.ToLower(path.Base(slash))
	baseNoExt := strings.TrimSuffix(base, ".exe")

	// Exclude manager, anti (and legacy agyred/agm) itself, and agy CLI.
	// Note: check exact/separator-prefixed "anti" so "antigravity*" is not excluded.
	if strings.Contains(slash, "antigravity manager") ||
		strings.Contains(slash, "antigravitymanager") ||
		strings.Contains(slash, "antigravity-manager") ||
		strings.Contains(slash, ".antigravity-agent") ||
		baseNoExt == "anti" ||
		strings.HasPrefix(baseNoExt, "anti-") ||
		strings.HasPrefix(baseNoExt, "anti_") ||
		strings.HasPrefix(baseNoExt, "agyred") ||
		baseNoExt == "agm" ||
		baseNoExt == "agy" {
		return false
	}

	switch goos {
	case "darwin":
		if strings.Contains(slash, "antigravity ide.app/contents/") ||
			strings.Contains(slash, "antigravity.app/contents/") {
			return true
		}
		return baseNoExt == "antigravity-ide" ||
			baseNoExt == "antigravity ide" ||
			baseNoExt == "antigravityide"
	case "windows":
		if baseNoExt == "antigravity ide" ||
			baseNoExt == "antigravityide" ||
			baseNoExt == "antigravity" {
			return true
		}
		if baseNoExt == "electron" &&
			(strings.Contains(slash, "/antigravity ide/") || strings.Contains(slash, "/antigravity/")) {
			return true
		}
		return false
	default:
		if baseNoExt == "antigravity-ide" ||
			baseNoExt == "antigravity ide" ||
			baseNoExt == "antigravityide" ||
			baseNoExt == "antigravity" {
			return true
		}
		if baseNoExt == "electron" &&
			(strings.Contains(slash, "/antigravity-ide/") || strings.Contains(slash, "/antigravity/")) {
			return true
		}
		return false
	}
}

func isElectronHelper(exePath, cmdline string) bool {
	lowerCmd := strings.ToLower(cmdline)
	lowerExe := strings.ToLower(filepath.ToSlash(exePath))
	if strings.Contains(lowerExe, " helper") || strings.Contains(lowerExe, ".app/contents/frameworks/") {
		return true
	}
	for _, flag := range []string{
		"--type=renderer",
		"--type=gpu-process",
		"--type=utility",
		"--type=zygote",
		"--type=crashpad-handler",
		"--type=ppapi",
		"--type=broker",
	} {
		if strings.Contains(lowerCmd, flag) {
			return true
		}
	}
	return false
}

// extractCommandPath extracts the executable path from a ps command line,
// handling paths that contain spaces when exists confirms a prefix on disk.
func extractCommandPath(cmdline string, exists func(string) bool) string {
	s := strings.TrimSpace(cmdline)
	if s == "" {
		return ""
	}
	if s[0] == '"' || s[0] == '\'' {
		quote := s[0]
		if end := strings.IndexByte(s[1:], quote); end >= 0 {
			return s[1 : 1+end]
		}
	}
	fields := strings.Fields(s)
	if len(fields) == 0 {
		return ""
	}
	if exists != nil {
		for i := 1; i <= len(fields); i++ {
			cand := strings.Join(fields[:i], " ")
			if exists(cand) {
				return cand
			}
			// Stop extending once we hit a CLI flag token.
			if i < len(fields) && strings.HasPrefix(fields[i], "-") {
				break
			}
		}
	}
	return fields[0]
}

func parsePSOutput(raw string) []procInfo {
	var procs []procInfo
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		pid, err := strconv.Atoi(fields[0])
		if err != nil {
			continue
		}
		ppid, err := strconv.Atoi(fields[1])
		if err != nil {
			continue
		}
		// Extract remainder of line after pid and ppid preserving spacing in paths.
		rest := strings.TrimSpace(line[len(fields[0]):])
		rest = strings.TrimSpace(rest[len(fields[1]):])
		exe := extractCommandPath(rest, fileExists)
		procs = append(procs, procInfo{
			pid:     pid,
			ppid:    ppid,
			exePath: exe,
			cmdline: rest,
		})
	}
	return procs
}

// IDEAppStatus describes whether Antigravity IDE is installed and currently running.
type IDEAppStatus struct {
	Running      bool   `json:"running"`
	ProcessCount int    `json:"process_count"`
	ExePath      string `json:"exe_path"`
	Available    bool   `json:"available"`
}

// GetIDEStatus inspects running Antigravity IDE processes and executable path.
func GetIDEStatus() IDEAppStatus {
	procs, _ := listIDEProcesses()
	exe := FindExecutable(target.IDE)
	running := len(procs) > 0
	return IDEAppStatus{
		Running:      running,
		ProcessCount: len(procs),
		ExePath:      exe,
		Available:    exe != "" || running,
	}
}

// WaitForIDEStart polls GetIDEStatus until Antigravity IDE processes appear or timeout expires.
func WaitForIDEStart(timeout time.Duration) IDEAppStatus {
	deadline := time.Now().Add(timeout)
	for {
		st := GetIDEStatus()
		if st.Running || time.Now().After(deadline) {
			return st
		}
		time.Sleep(150 * time.Millisecond)
	}
}

func fileExists(p string) bool {
	if p == "" {
		return false
	}
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}
