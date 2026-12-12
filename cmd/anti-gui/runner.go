package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/mail"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ala2524/anti/internal/api"
	"github.com/ala2524/anti/internal/browser"
	"github.com/ala2524/anti/internal/crypto"
	"github.com/ala2524/anti/internal/db"
	"github.com/ala2524/anti/internal/device"
	"github.com/ala2524/anti/internal/process"
	"github.com/ala2524/anti/internal/provider"
	"github.com/ala2524/anti/internal/proxy"
	"github.com/ala2524/anti/internal/target"
)

// PortableConfig mirrors anti-config.json next to anti.exe / anti-gui.exe.
type PortableConfig struct {
	Portable *bool  `json:"portable,omitempty"`
	DataDir  string `json:"data_dir,omitempty"`
}

// PortableFileInfo describes a file inside the portable folder.
type PortableFileInfo struct {
	Name     string `json:"name"`
	Path     string `json:"path"`
	Exists   bool   `json:"exists"`
	Size     int64  `json:"size"`
	Modified string `json:"modified,omitempty"`
	IsDir    bool   `json:"is_dir,omitempty"`
}

// PathActionResponse is not listed here; AppStatusResponse describes Antigravity IDE status.
type AppStatusResponse struct {
	Running      bool   `json:"running"`
	ProcessCount int    `json:"process_count"`
	ExePath      string `json:"exe_path"`
	Available    bool   `json:"available"`
	Message      string `json:"message,omitempty"`
}

// InfoResponse is returned by GET /api/info.
type InfoResponse struct {
	GUIVersion   string             `json:"gui_version"`
	GUICommit    string             `json:"gui_commit"`
	GUIBuildDate string             `json:"gui_build_date"`
	CLIVersion   string             `json:"cli_version"`
	AntiPath     string             `json:"anti_path"`
	AntiFound    bool               `json:"anti_found"`
	AntiError    string             `json:"anti_error,omitempty"`
	Portable     bool               `json:"portable"`
	PortableRoot string             `json:"portable_root"`
	DataDir      string             `json:"data_dir"`
	ConfigPath    string             `json:"config_path"`
	Config        PortableConfig     `json:"config"`
	Files         []PortableFileInfo `json:"files"`
	PathInstalled      bool               `json:"path_installed"`
	PathTargetDir      string             `json:"path_target_dir,omitempty"`
	PathSupported      bool               `json:"path_supported"`
	TrayActive         bool               `json:"tray_active"`
	DeviceVerification device.Status      `json:"device_verification"`
}

// CommandsResponse is returned by GET /api/commands.
type CommandsResponse struct {
	Commands  []CommandSpec `json:"commands"`
	RootFlags []FlagSpec    `json:"root_flags,omitempty"`
	UpdatedAt string        `json:"updated_at"`
}

// AccountsResponse is returned by GET /api/accounts.
type AccountsResponse struct {
	Accounts     []AccountSummary `json:"accounts"`
	Raw          string           `json:"raw,omitempty"`
	Error        string           `json:"error,omitempty"`
	Cached       bool             `json:"cached,omitempty"`
	LiveSyncedAt string           `json:"live_synced_at,omitempty"`
}

// RunRequest is the JSON payload for POST /api/run.
type RunRequest struct {
	Command string         `json:"command"`
	Args    []string       `json:"args,omitempty"`
	Flags   map[string]any `json:"flags,omitempty"`
	Confirm bool           `json:"confirm,omitempty"`
}

// ConfigUpdateRequest is the JSON payload for POST /api/config.
type ConfigUpdateRequest struct {
	Portable     *bool   `json:"portable,omitempty"`
	DataDir      *string `json:"data_dir,omitempty"`
	CreateMarker *bool   `json:"create_marker,omitempty"`
}

type jobEvent struct {
	Kind string `json:"kind"` // "output" or "clear"
	Text string `json:"text,omitempty"`
}

type Job struct {
	ID          string
	CommandLine string
	cancel      context.CancelFunc

	mu         sync.Mutex
	events     []jobEvent
	notify     chan struct{}
	done       bool
	exitCode   int
	errMsg     string
	startedAt  time.Time
	finishedAt time.Time
}

func newJob(id, cmdLine string, cancel context.CancelFunc) *Job {
	return &Job{
		ID:          id,
		CommandLine: cmdLine,
		cancel:      cancel,
		notify:      make(chan struct{}),
		startedAt:   time.Now(),
	}
}

func (j *Job) appendEvent(ev jobEvent) {
	j.mu.Lock()
	j.events = append(j.events, ev)
	close(j.notify)
	j.notify = make(chan struct{})
	j.mu.Unlock()
}

func (j *Job) finish(exitCode int, errMsg string) {
	j.mu.Lock()
	j.done = true
	j.exitCode = exitCode
	j.errMsg = errMsg
	j.finishedAt = time.Now()
	close(j.notify)
	j.notify = make(chan struct{})
	j.mu.Unlock()
}

func (j *Job) stop() {
	if j.cancel != nil {
		j.cancel()
	}
}

// AppConfig configures the GUI backend.
type AppConfig struct {
	AntiPath                 string
	ForcePort                bool
	ForceDataDir             string
	PortableRoot             string
	ShutdownFn               func()
	AutoShutdownOnDisconnect bool
	DisconnectGrace          time.Duration
	SessionToken             string
	DeferAutostart           bool
}

// App coordinates CLI execution, portable state, help caching, and SSE jobs.
type App struct {
	mu                   sync.RWMutex
	antiPath             string
	antiErr              string
	forcePort            bool
	forceDataDir         string
	portableRootOverride string
	portableRoot         string
	portableOn           bool
	dataDir              string
	config               PortableConfig
	shutdownFn           func()
	sessionToken         string

	cmdMu      sync.RWMutex
	commands   []CommandSpec
	cmdMap     map[string]CommandSpec
	cmdDetails map[string]CommandDetail
	rootFlags  []FlagSpec
	updatedAt  time.Time

	jobsMu   sync.RWMutex
	jobs     map[string]*Job
	jobOrder []string
	jobSeq   atomic.Uint64

	accountsSyncMu  sync.Mutex
	lastLiveSync    time.Time
	liveSyncRunning bool
	liveSyncTTL     time.Duration

	liveAccountsSF api.SingleFlight

	runSimpleAntiFn func(ctx context.Context, args ...string) (string, error)
	ideStatusFn     func() process.IDEAppStatus
	ideStartFn      func() error
	ideStopFn       func() error
	ideWaitStartFn        func(time.Duration) process.IDEAppStatus
	deviceCheckFn         func(context.Context) device.Status
	openBrowserFn         func(string) error
	openBrowserWithOptsFn func(string, browser.OpenOptions) error
	listBrowsersFn        func() []browser.BrowserInfo

	autoShutdown    bool
	disconnectGrace time.Duration
	lifecycleMu     sync.Mutex
	activeClients   int
	disconnectTimer *time.Timer

	proxyMgr           *proxy.Manager
	trayActive         atomic.Bool
	onProxyStateChange atomic.Value // stores func()
}

func NewApp(cfg AppConfig) *App {
	grace := cfg.DisconnectGrace
	if grace <= 0 {
		grace = 4 * time.Second
	}
	a := &App{
		forcePort:            cfg.ForcePort,
		forceDataDir:         strings.TrimSpace(cfg.ForceDataDir),
		portableRootOverride: strings.TrimSpace(cfg.PortableRoot),
		shutdownFn:           cfg.ShutdownFn,
		sessionToken:         cfg.SessionToken,
		autoShutdown:         cfg.AutoShutdownOnDisconnect,
		disconnectGrace:      grace,
		cmdMap:               make(map[string]CommandSpec),
		cmdDetails:           make(map[string]CommandDetail),
		jobs:                 make(map[string]*Job),
		proxyMgr:             proxy.NewManager(),
	}

	if p, err := resolveAntiPath(cfg.AntiPath); err != nil {
		a.antiErr = err.Error()
	} else {
		a.antiPath = p
	}

	a.refreshPortableStateLocked()
	if !cfg.DeferAutostart {
		a.maybeAutostartGateway()
	}
	return a
}

// DataDir returns the currently resolved active data directory path.
func (a *App) DataDir() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.dataDir
}

func (a *App) setTrayState(active bool, onProxyChange func()) {
	a.trayActive.Store(active)
	if onProxyChange != nil {
		a.onProxyStateChange.Store(onProxyChange)
	}
}

func (a *App) notifyProxyStateChanged() {
	if fn, ok := a.onProxyStateChange.Load().(func()); ok && fn != nil {
		fn()
	}
}

func resolveAntiPath(explicit string) (string, error) {
	explicit = strings.TrimSpace(explicit)
	if explicit != "" {
		if strings.ContainsRune(explicit, os.PathSeparator) || strings.ContainsRune(explicit, '/') {
			abs, err := filepath.Abs(explicit)
			if err != nil {
				return "", err
			}
			info, err := os.Stat(abs)
			if err != nil {
				return "", fmt.Errorf("anti binary not found at %s: %w", abs, err)
			}
			if info.IsDir() {
				return "", fmt.Errorf("%s is a directory, not an executable", abs)
			}
			return abs, nil
		}
		p, err := exec.LookPath(explicit)
		if err != nil {
			return "", fmt.Errorf("anti binary %q not found in PATH: %w", explicit, err)
		}
		return filepath.Abs(p)
	}

	exeName := "anti"
	if runtime.GOOS == "windows" {
		exeName = "anti.exe"
	}

	if selfExe, err := os.Executable(); err == nil && selfExe != "" {
		candidate := filepath.Join(filepath.Dir(selfExe), exeName)
		if info, statErr := os.Stat(candidate); statErr == nil && !info.IsDir() {
			if abs, absErr := filepath.Abs(candidate); absErr == nil {
				return abs, nil
			}
			return candidate, nil
		}
	}

	for _, name := range []string{exeName, "anti"} {
		if p, err := exec.LookPath(name); err == nil && p != "" {
			if abs, absErr := filepath.Abs(p); absErr == nil {
				return abs, nil
			}
			return p, nil
		}
	}

	return "", fmt.Errorf("could not locate %s next to anti-gui or in PATH (use --anti-path)", exeName)
}

func (a *App) refreshPortableState() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.refreshPortableStateLocked()
}

func (a *App) refreshPortableStateLocked() {
	root := a.detectPortableRootLocked()
	a.portableRoot = root

	cfgPath := filepath.Join(root, "anti-config.json")
	cfg, hasCfg := readPortableConfigFile(cfgPath)
	a.config = cfg

	portableOn, dataDir := resolvePortableState(root, cfg, hasCfg, a.forcePort, a.forceDataDir)
	a.portableOn = portableOn
	a.dataDir = dataDir
}

func (a *App) detectPortableRootLocked() string {
	if a.portableRootOverride != "" {
		return a.portableRootOverride
	}
	var guiDir string
	if selfExe, err := os.Executable(); err == nil && selfExe != "" {
		guiDir = filepath.Dir(selfExe)
	} else if cwd, err := os.Getwd(); err == nil {
		guiDir = cwd
	}

	if guiDir != "" && hasPortableArtifacts(guiDir) {
		return guiDir
	}
	if a.antiPath != "" {
		antiDir := filepath.Dir(a.antiPath)
		if antiDir != "" && hasPortableArtifacts(antiDir) {
			return antiDir
		}
	}
	if guiDir != "" {
		return guiDir
	}
	if a.antiPath != "" {
		return filepath.Dir(a.antiPath)
	}
	return "."
}

func hasPortableArtifacts(dir string) bool {
	for _, name := range []string{"anti-config.json", "anti.portable", "data"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
			return true
		}
	}
	return false
}

func readPortableConfigFile(path string) (PortableConfig, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return PortableConfig{}, false
	}
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	var cfg PortableConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return PortableConfig{}, true
	}
	return cfg, true
}

func resolvePortableState(root string, cfg PortableConfig, hasCfg, forcePortable bool, forceDataDir string) (bool, string) {
	if strings.TrimSpace(forceDataDir) != "" {
		abs, err := filepath.Abs(strings.TrimSpace(forceDataDir))
		if err == nil {
			return false, filepath.Clean(abs)
		}
		return false, filepath.Clean(strings.TrimSpace(forceDataDir))
	}

	resolveCfgDataDir := func() string {
		rel := strings.TrimSpace(cfg.DataDir)
		if rel == "" {
			rel = "data"
		}
		if filepath.IsAbs(rel) {
			return filepath.Clean(rel)
		}
		return filepath.Clean(filepath.Join(root, rel))
	}

	if forcePortable {
		return true, resolveCfgDataDir()
	}

	if hasCfg {
		if cfg.Portable != nil && !*cfg.Portable {
			return false, standardDataDir()
		}
		return true, resolveCfgDataDir()
	}

	for _, marker := range []string{
		filepath.Join(root, "anti.portable"),
		filepath.Join(root, "data", "cloud_accounts.db"),
		filepath.Join(root, "data", ".mk"),
	} {
		if _, err := os.Stat(marker); err == nil {
			return true, filepath.Join(root, "data")
		}
	}
	if info, err := os.Stat(filepath.Join(root, "data")); err == nil && info.IsDir() {
		return true, filepath.Join(root, "data")
	}
	if _, err := os.Stat(filepath.Join(root, "cloud_accounts.db")); err == nil {
		return true, root
	}

	return false, standardDataDir()
}

func standardDataDir() string {
	for _, key := range []string{"ANTI_DATA_DIR", "AGYRED_DATA_DIR", "AGM_DATA_DIR", "ANTIGRAVITY_AGENT_DIR"} {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			return filepath.Clean(v)
		}
	}
	if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
		return filepath.Join(filepath.Clean(home), ".antigravity-agent")
	}
	return filepath.Join(os.TempDir(), ".antigravity-agent")
}

func (a *App) childGlobalArgsAndEnv() (antiPath string, prefixArgs []string, env []string, err error) {
	a.mu.RLock()
	antiPath = a.antiPath
	antiErr := a.antiErr
	portableOn := a.portableOn
	dataDir := a.dataDir
	forceDir := a.forceDataDir
	a.mu.RUnlock()

	if antiPath == "" {
		if antiErr == "" {
			antiErr = "anti executable not found"
		}
		return "", nil, nil, errors.New(antiErr)
	}

	env = os.Environ()
	if forceDir != "" || portableOn {
		env = setEnvVar(env, "ANTI_DATA_DIR", dataDir)
	}

	a.cmdMu.RLock()
	supportsDataDir := hasFlag(a.rootFlags, "data-dir")
	supportsPortable := hasFlag(a.rootFlags, "portable")
	a.cmdMu.RUnlock()

	if forceDir != "" && supportsDataDir {
		prefixArgs = append(prefixArgs, "--data-dir", dataDir)
	} else if portableOn {
		if supportsDataDir && dataDir != "" {
			prefixArgs = append(prefixArgs, "--data-dir", dataDir)
		} else if supportsPortable {
			prefixArgs = append(prefixArgs, "--portable")
		}
	}

	return antiPath, prefixArgs, env, nil
}

func hasFlag(flags []FlagSpec, name string) bool {
	for _, f := range flags {
		if f.Name == name {
			return true
		}
	}
	return false
}

func setEnvVar(env []string, key, val string) []string {
	prefix := key + "="
	out := make([]string, 0, len(env)+1)
	for _, item := range env {
		if runtime.GOOS == "windows" {
			if len(item) >= len(prefix) && strings.EqualFold(item[:len(prefix)], prefix) {
				continue
			}
		} else if strings.HasPrefix(item, prefix) {
			continue
		}
		out = append(out, item)
	}
	return append(out, prefix+val)
}

func (a *App) runSimpleAnti(ctx context.Context, args ...string) (string, error) {
	antiPath, prefixArgs, env, err := a.childGlobalArgsAndEnv()
	if err != nil {
		return "", err
	}
	fullArgs := append(append([]string{}, prefixArgs...), args...)
	cmd := exec.CommandContext(ctx, antiPath, fullArgs...)
	cmd.Env = env
	hideConsoleWindow(cmd)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func (a *App) runRawAnti(ctx context.Context, args ...string) (string, error) {
	a.mu.RLock()
	antiPath := a.antiPath
	antiErr := a.antiErr
	a.mu.RUnlock()
	if antiPath == "" {
		if antiErr == "" {
			antiErr = "anti executable not found"
		}
		return "", errors.New(antiErr)
	}
	cmd := exec.CommandContext(ctx, antiPath, args...)
	hideConsoleWindow(cmd)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func (a *App) loadCommands(forceRefresh bool) (CommandsResponse, error) {
	if !forceRefresh {
		a.cmdMu.RLock()
		if len(a.commands) > 0 {
			resp := CommandsResponse{
				Commands:  append([]CommandSpec(nil), a.commands...),
				RootFlags: append([]FlagSpec(nil), a.rootFlags...),
				UpdatedAt: a.updatedAt.Format(time.RFC3339),
			}
			a.cmdMu.RUnlock()
			return resp, nil
		}
		a.cmdMu.RUnlock()
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	rawRoot, err := a.runRawAnti(ctx, "--help")
	if err != nil && strings.TrimSpace(rawRoot) == "" {
		return CommandsResponse{}, fmt.Errorf("failed to execute anti --help: %w", err)
	}

	specs := ParseRootHelp(rawRoot)
	rootFlags := ParseRootFlags(rawRoot)
	details := make(map[string]CommandDetail, len(specs))

	// Enrich NeedsArgs/flags concurrently from `anti <cmd> --help`.
	var wg sync.WaitGroup
	var detMu sync.Mutex
	sem := make(chan struct{}, 6)
	for i := range specs {
		idx := i
		name := specs[idx].Name
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			cctx, ccancel := context.WithTimeout(ctx, 5*time.Second)
			defer ccancel()
			rawSub, subErr := a.runRawAnti(cctx, name, "--help")
			if subErr != nil && strings.TrimSpace(rawSub) == "" {
				return
			}
			det := ParseCommandHelp(name, rawSub)
			detMu.Lock()
			details[name] = det
			specs[idx].NeedsArgs = det.NeedsArgs
			specs[idx].Dangerous = det.Dangerous
			specs[idx].LongRunning = det.LongRunning
			if specs[idx].Description == "" && det.Description != "" {
				specs[idx].Description = det.Description
			}
			detMu.Unlock()
		}()
	}
	wg.Wait()

	cmdMap := make(map[string]CommandSpec, len(specs))
	for _, s := range specs {
		cmdMap[s.Name] = s
	}

	now := time.Now().UTC()
	a.cmdMu.Lock()
	a.commands = specs
	a.cmdMap = cmdMap
	a.cmdDetails = details
	a.rootFlags = rootFlags
	a.updatedAt = now
	a.cmdMu.Unlock()

	return CommandsResponse{
		Commands:  specs,
		RootFlags: rootFlags,
		UpdatedAt: now.Format(time.RFC3339),
	}, nil
}

func (a *App) getCommandDetail(name string) (CommandDetail, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return CommandDetail{}, errors.New("command name is required")
	}

	a.cmdMu.RLock()
	_, known := a.cmdMap[name]
	det, cached := a.cmdDetails[name]
	a.cmdMu.RUnlock()

	if !known {
		if _, err := a.loadCommands(false); err != nil {
			return CommandDetail{}, err
		}
		a.cmdMu.RLock()
		_, known = a.cmdMap[name]
		det, cached = a.cmdDetails[name]
		a.cmdMu.RUnlock()
		if !known {
			return CommandDetail{}, fmt.Errorf("unknown command %q", name)
		}
	}

	if cached && det.RawHelp != "" {
		return det, nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	raw, err := a.runRawAnti(ctx, name, "--help")
	if err != nil && strings.TrimSpace(raw) == "" {
		return CommandDetail{}, fmt.Errorf("failed to get help for %s: %w", name, err)
	}
	det = ParseCommandHelp(name, raw)

	a.cmdMu.Lock()
	a.cmdDetails[name] = det
	a.cmdMu.Unlock()
	return det, nil
}

func (a *App) buildPortableFiles(root, dataDir string) []PortableFileInfo {
	relData, err := filepath.Rel(root, dataDir)
	dataLabelPrefix := "data/"
	if err == nil && relData != "" && relData != "." && !strings.HasPrefix(relData, "..") {
		dataLabelPrefix = filepath.ToSlash(relData) + "/"
	}

	targets := []struct {
		name string
		path string
	}{
		{"anti-config.json", filepath.Join(root, "anti-config.json")},
		{"anti.portable", filepath.Join(root, "anti.portable")},
		{dataLabelPrefix + "cloud_accounts.db", filepath.Join(dataDir, "cloud_accounts.db")},
		{dataLabelPrefix + ".mk", filepath.Join(dataDir, ".mk")},
		{dataLabelPrefix + "aliases.json", filepath.Join(dataDir, "aliases.json")},
	}

	out := make([]PortableFileInfo, 0, len(targets))
	for _, t := range targets {
		item := PortableFileInfo{
			Name: t.name,
			Path: t.path,
		}
		if info, statErr := os.Stat(t.path); statErr == nil {
			item.Exists = true
			item.Size = info.Size()
			item.IsDir = info.IsDir()
			item.Modified = info.ModTime().UTC().Format(time.RFC3339)
		}
		out = append(out, item)
	}
	return out
}

func (a *App) registerRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/info", a.handleInfo)
	mux.HandleFunc("GET /api/browsers", a.handleBrowsers)
	mux.HandleFunc("GET /api/device-status", a.handleDeviceStatus)
	mux.HandleFunc("GET /api/commands", a.handleCommands)
	mux.HandleFunc("GET /api/commands/{name}", a.handleCommandDetail)
	mux.HandleFunc("GET /api/accounts", a.handleAccounts)
	mux.HandleFunc("GET /api/antigravity/usage", a.handleAntigravityUsage)
	mux.HandleFunc("POST /api/accounts/register", a.handleRegisterAccounts)
	mux.HandleFunc("POST /api/account-tier", a.handleSetAccountTier)
	mux.HandleFunc("POST /api/backup/portable-zip", a.handlePortableZipBackup)
	mux.HandleFunc("GET /api/doctor", a.handleDoctor)
	mux.HandleFunc("GET /api/app-status", a.handleAppStatus)
	mux.HandleFunc("POST /api/app-control", a.handleAppControl)
	mux.HandleFunc("POST /api/run", a.handleRun)
	mux.HandleFunc("GET /api/jobs/{id}/stream", a.handleJobStream)
	mux.HandleFunc("POST /api/jobs/{id}/stop", a.handleJobStop)
	mux.HandleFunc("POST /api/open-folder", a.handleOpenFolder)
	mux.HandleFunc("POST /api/open-url", a.handleOpenURL)
	mux.HandleFunc("GET /api/config", a.handleConfig)
	mux.HandleFunc("POST /api/config", a.handleConfig)
	mux.HandleFunc("POST /api/portable/migrate", a.handlePortableMigrate)
	mux.HandleFunc("POST /api/install-path", a.handleInstallPath)
	mux.HandleFunc("POST /api/uninstall-path", a.handleUninstallPath)
	mux.HandleFunc("GET /api/lifecycle", a.handleLifecycle)
	mux.HandleFunc("POST /api/client-bye", a.handleClientBye)
	mux.HandleFunc("POST /api/shutdown", a.handleShutdown)
	a.registerGatewayRoutes(mux)
}

func (a *App) handleInfo(w http.ResponseWriter, r *http.Request) {
	a.refreshPortableState()

	a.mu.RLock()
	resp := InfoResponse{
		GUIVersion:   Version,
		GUICommit:    Commit,
		GUIBuildDate: BuildDate,
		AntiPath:     a.antiPath,
		AntiFound:    a.antiPath != "",
		AntiError:    a.antiErr,
		Portable:     a.portableOn,
		PortableRoot: a.portableRoot,
		DataDir:      a.dataDir,
		ConfigPath:   filepath.Join(a.portableRoot, "anti-config.json"),
		Config:       a.config,
	}
	a.mu.RUnlock()

	if resp.AntiFound {
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		out, err := a.runRawAnti(ctx, "--version")
		cancel()
		clean := strings.TrimSpace(StripANSI(out))
		if err == nil || clean != "" {
			resp.CLIVersion = clean
		}
	}
	resp.Files = a.buildPortableFiles(resp.PortableRoot, resp.DataDir)
	resp.PathSupported = pathInstallSupported()
	resp.TrayActive = a.trayActive.Load()
	if resp.AntiFound {
		resp.PathTargetDir = filepath.Dir(resp.AntiPath)
		resp.PathInstalled = isDirInUserPath(resp.PathTargetDir)
	} else if resp.PortableRoot != "" {
		resp.PathTargetDir = resp.PortableRoot
		resp.PathInstalled = isDirInUserPath(resp.PathTargetDir)
	}
	resp.DeviceVerification = a.getDeviceStatus(r.Context())
	writeJSON(w, http.StatusOK, resp)
}

func (a *App) getDeviceStatus(ctx context.Context) device.Status {
	if ctx == nil {
		ctx = context.Background()
	}
	checkCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if a.deviceCheckFn != nil {
		return a.deviceCheckFn(checkCtx)
	}
	return device.Check(checkCtx)
}

func (a *App) handleDeviceStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, a.getDeviceStatus(r.Context()))
}

func (a *App) handleCommands(w http.ResponseWriter, r *http.Request) {
	force := r.URL.Query().Get("refresh") == "1" || r.URL.Query().Get("refresh") == "true"
	resp, err := a.loadCommands(force)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (a *App) handleCommandDetail(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	det, err := a.getCommandDetail(name)
	if err != nil {
		status := http.StatusNotFound
		if strings.Contains(err.Error(), "not found") || strings.Contains(err.Error(), "failed") {
			status = http.StatusBadRequest
		}
		writeError(w, status, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, det)
}

func (a *App) effectiveLiveSyncTTL() time.Duration {
	if a.liveSyncTTL > 0 {
		return a.liveSyncTTL
	}
	return 60 * time.Second
}

func (a *App) invalidateLiveSyncCache() {
	a.accountsSyncMu.Lock()
	a.lastLiveSync = time.Time{}
	a.accountsSyncMu.Unlock()
}

func (a *App) triggerBackgroundLiveSync() {
	a.accountsSyncMu.Lock()
	if a.liveSyncRunning {
		a.accountsSyncMu.Unlock()
		return
	}
	a.liveSyncRunning = true
	a.accountsSyncMu.Unlock()

	go func() {
		defer func() {
			a.accountsSyncMu.Lock()
			a.liveSyncRunning = false
			a.accountsSyncMu.Unlock()
		}()
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		runFn := a.runSimpleAntiFn
		if runFn == nil {
			runFn = a.runSimpleAnti
		}
		if _, err := runFn(ctx, "list", "--json", "--live"); err == nil {
			a.accountsSyncMu.Lock()
			a.lastLiveSync = time.Now()
			a.accountsSyncMu.Unlock()
		}
	}()
}

func (a *App) handleAccounts(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	runFn := a.runSimpleAntiFn
	if runFn == nil {
		runFn = a.runSimpleAnti
	}

	forceLive := r.URL.Query().Get("live") == "1" || r.URL.Query().Get("force") == "1"
	if forceLive {
		sfVal, _ := a.liveAccountsSF.Do("live-accounts", func() (any, error) {
			jsonOut, jsonErr := runFn(ctx, "list", "--json", "--live")
			cleanJSON := StripANSI(jsonOut)
			if jsonErr != nil {
				return nil, jsonErr
			}
			parsed, ok := ParseAccountsJSON(cleanJSON)
			if !ok {
				return nil, fmt.Errorf("parse live accounts json failed")
			}
			now := time.Now()
			a.accountsSyncMu.Lock()
			a.lastLiveSync = now
			a.accountsSyncMu.Unlock()
			go a.recordAntigravitySnapshots(parsed, "live")
			return AccountsResponse{
				Accounts:     parsed,
				Raw:          cleanJSON,
				Cached:       false,
				LiveSyncedAt: now.UTC().Format(time.RFC3339),
			}, nil
		})
		if resp, ok := sfVal.(AccountsResponse); ok {
			writeJSON(w, http.StatusOK, resp)
			return
		}
	}

	jsonFallback, fbErr := runFn(ctx, "list", "--json")
	cleanFB := StripANSI(jsonFallback)
	if fbErr == nil {
		if parsed, ok := ParseAccountsJSON(cleanFB); ok {
			go a.recordAntigravitySnapshots(parsed, "cached")
			ttl := a.effectiveLiveSyncTTL()
			a.accountsSyncMu.Lock()
			last := a.lastLiveSync
			needsBgSync := last.IsZero() || time.Since(last) >= ttl
			a.accountsSyncMu.Unlock()
			if needsBgSync {
				a.triggerBackgroundLiveSync()
			}
			syncedAt := ""
			if !last.IsZero() {
				syncedAt = last.UTC().Format(time.RFC3339)
			}
			writeJSON(w, http.StatusOK, AccountsResponse{
				Accounts:     parsed,
				Raw:          cleanFB,
				Cached:       true,
				LiveSyncedAt: syncedAt,
			})
			return
		}
	}

	out, err := runFn(ctx, "list")
	clean := StripANSI(out)
	if err != nil {
		writeJSON(w, http.StatusOK, AccountsResponse{
			Accounts: []AccountSummary{},
			Raw:      clean,
			Error:    strings.TrimSpace(clean + " " + err.Error()),
		})
		return
	}
	accounts := ParseAccountsList(clean)
	if accounts == nil {
		accounts = []AccountSummary{}
	}
	writeJSON(w, http.StatusOK, AccountsResponse{
		Accounts: accounts,
		Raw:      clean,
	})
}

func (a *App) handleDoctor(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()

	out, err := a.runSimpleAnti(ctx, "doctor")
	resp := ParseDoctorOutput(out)
	if err != nil {
		if len(resp.Checks) == 0 {
			resp.OK = false
			resp.Error = strings.TrimSpace(StripANSI(out) + " " + err.Error())
		} else {
			resp.OK = false
			resp.Error = err.Error()
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

func (a *App) handleRun(w http.ResponseWriter, r *http.Request) {
	var req RunRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload: "+err.Error())
		return
	}
	req.Command = strings.TrimSpace(req.Command)
	if req.Command == "" {
		writeError(w, http.StatusBadRequest, "command is required")
		return
	}

	det, err := a.getCommandDetail(req.Command)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	cmdArgs, stdinInput, err := buildValidatedCommandArgs(det, req)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	antiPath, prefixArgs, env, err := a.childGlobalArgsAndEnv()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err.Error())
		return
	}

	fullArgs := append(append([]string{}, prefixArgs...), cmdArgs...)
	preview := "anti " + formatCommandPreview(cmdArgs)

	jobID := fmt.Sprintf("job-%d", a.jobSeq.Add(1))
	ctx, cancel := context.WithCancel(context.Background())
	job := newJob(jobID, preview, cancel)
	a.storeJob(job)

	go a.executeJob(ctx, job, antiPath, fullArgs, env, stdinInput)

	writeJSON(w, http.StatusOK, map[string]string{
		"job_id":       jobID,
		"command_line": preview,
	})
}

func buildValidatedCommandArgs(det CommandDetail, req RunRequest) (args []string, stdin string, err error) {
	args = append(args, det.Name)

	flagMap := make(map[string]FlagSpec, len(det.Flags))
	for _, f := range det.Flags {
		flagMap[f.Name] = f
	}

	// Block dangerous flags/commands from GUI /api/run.
	for k := range req.Flags {
		if k == "data-dir" || k == "allow-non-loopback" {
			return nil, "", fmt.Errorf("flag --%s is blocked from GUI API", k)
		}
	}

	// Deterministic flag order.
	flagKeys := make([]string, 0, len(req.Flags))
	for k := range req.Flags {
		flagKeys = append(flagKeys, k)
	}
	sort.Strings(flagKeys)

	yesPassed := false
	for _, k := range flagKeys {
		spec, ok := flagMap[k]
		if !ok {
			return nil, "", fmt.Errorf("unknown flag %q for command %q", k, det.Name)
		}
		if k == "help" || k == "version" {
			continue
		}
		val := req.Flags[k]
		if val == nil {
			continue
		}
		if spec.Type == "bool" {
			b, isBool := val.(bool)
			if !isBool {
				return nil, "", fmt.Errorf("flag --%s expects boolean value", k)
			}
			if b {
				args = append(args, "--"+k)
				if k == "yes" {
					yesPassed = true
				}
			} else if spec.Default == "true" {
				args = append(args, "--"+k+"=false")
			}
			continue
		}

		strVal := stringifyFlagValue(val)
		if strings.ContainsRune(strVal, '\x00') {
			return nil, "", fmt.Errorf("flag --%s contains invalid null byte", k)
		}
		if strings.TrimSpace(strVal) == "" {
			continue
		}
		args = append(args, "--"+k, strVal)
	}

	if req.Confirm {
		if _, hasYes := flagMap["yes"]; hasYes {
			if !yesPassed {
				args = append(args, "--yes")
			}
		} else if det.Dangerous {
			stdin = "y\n"
		}
	}

	// Trim trailing empty positional arguments (optional slots left blank in UI).
	posArgs := append([]string(nil), req.Args...)
	for len(posArgs) > 0 && strings.TrimSpace(posArgs[len(posArgs)-1]) == "" {
		posArgs = posArgs[:len(posArgs)-1]
	}
	for i, p := range posArgs {
		if strings.ContainsRune(p, '\x00') {
			return nil, "", fmt.Errorf("argument #%d contains invalid null byte", i+1)
		}
		trimmed := strings.TrimSpace(p)
		if trimmed == "" {
			return nil, "", fmt.Errorf("argument #%d cannot be empty when later arguments are provided", i+1)
		}
		if strings.HasPrefix(trimmed, "-") {
			return nil, "", fmt.Errorf("argument #%d cannot start with '-' (use structured flags instead)", i+1)
		}
		args = append(args, p)
	}

	return args, stdin, nil
}

func stringifyFlagValue(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case int:
		return strconv.Itoa(x)
	case bool:
		return strconv.FormatBool(x)
	default:
		return fmt.Sprint(x)
	}
}

func formatCommandPreview(args []string) string {
	quoted := make([]string, 0, len(args))
	for _, a := range args {
		if strings.ContainsAny(a, " \t\"") {
			quoted = append(quoted, strconv.Quote(a))
		} else {
			quoted = append(quoted, a)
		}
	}
	return strings.Join(quoted, " ")
}

func (a *App) executeJob(ctx context.Context, job *Job, antiPath string, fullArgs, env []string, stdinInput string) {
	cmd := exec.CommandContext(ctx, antiPath, fullArgs...)
	cmd.Env = env
	hideConsoleWindow(cmd)

	if stdinInput != "" {
		cmd.Stdin = strings.NewReader(stdinInput)
	}

	pr, pw := io.Pipe()
	cmd.Stdout = pw
	cmd.Stderr = pw

	if err := cmd.Start(); err != nil {
		_ = pw.Close()
		_ = pr.Close()
		job.appendEvent(jobEvent{Kind: "output", Text: "Failed to start process: " + err.Error() + "\n"})
		job.finish(-1, err.Error())
		return
	}

	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		buf := make([]byte, 4096)
		for {
			n, readErr := pr.Read(buf)
			if n > 0 {
				emitCleanedOutput(job, string(buf[:n]))
			}
			if readErr != nil {
				break
			}
		}
	}()

	waitErr := cmd.Wait()
	_ = pw.Close()
	<-readDone
	_ = pr.Close()

	exitCode := 0
	errMsg := ""
	if waitErr != nil {
		var exitErr *exec.ExitError
		if errors.As(waitErr, &exitErr) {
			exitCode = exitErr.ExitCode()
		} else {
			exitCode = -1
		}
		if ctx.Err() != nil {
			errMsg = "stopped"
		} else {
			errMsg = waitErr.Error()
		}
	}
	job.finish(exitCode, errMsg)
	if exitCode == 0 && (strings.HasPrefix(job.CommandLine, "anti switch ") ||
		strings.HasPrefix(job.CommandLine, "anti auto-switch ") ||
		strings.HasPrefix(job.CommandLine, "anti login") ||
		strings.HasPrefix(job.CommandLine, "anti import-token")) {
		provider.DefaultACPPool().CloseAll()
	}
	go a.recordAntigravityCommandActivity(job.CommandLine, exitCode)
	a.invalidateLiveSyncCache()
}

func emitCleanedOutput(job *Job, chunk string) {
	// Detect full-screen clear sequences (e.g. `anti watch`) before stripping ANSI.
	const clearMarker = "\x1b[2J"
	parts := strings.Split(chunk, clearMarker)
	for i, part := range parts {
		if i > 0 {
			job.appendEvent(jobEvent{Kind: "clear"})
		}
		clean := StripANSI(part)
		if clean != "" {
			job.appendEvent(jobEvent{Kind: "output", Text: clean})
		}
	}
}

func (a *App) storeJob(job *Job) {
	a.jobsMu.Lock()
	defer a.jobsMu.Unlock()
	a.jobs[job.ID] = job
	a.jobOrder = append(a.jobOrder, job.ID)
	for len(a.jobOrder) > 50 {
		oldID := a.jobOrder[0]
		a.jobOrder = a.jobOrder[1:]
		if old := a.jobs[oldID]; old != nil {
			old.mu.Lock()
			isDone := old.done
			old.mu.Unlock()
			if isDone {
				delete(a.jobs, oldID)
			}
		}
	}
}

func (a *App) getJob(id string) *Job {
	a.jobsMu.RLock()
	defer a.jobsMu.RUnlock()
	return a.jobs[id]
}

func (a *App) stopAllJobs() {
	a.jobsMu.RLock()
	jobs := make([]*Job, 0, len(a.jobs))
	for _, j := range a.jobs {
		jobs = append(jobs, j)
	}
	a.jobsMu.RUnlock()
	for _, j := range jobs {
		j.stop()
	}
	if a.proxyMgr != nil {
		shutCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = a.proxyMgr.Stop(shutCtx)
		cancel()
	}
}

func (a *App) handleJobStream(w http.ResponseWriter, r *http.Request) {
	jobID := r.PathValue("id")
	job := a.getJob(jobID)
	if job == nil {
		writeError(w, http.StatusNotFound, "job not found")
		return
	}

	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	sentIdx := 0
	for {
		job.mu.Lock()
		pending := append([]jobEvent(nil), job.events[sentIdx:]...)
		sentIdx += len(pending)
		done := job.done
		exitCode := job.exitCode
		errMsg := job.errMsg
		notifyCh := job.notify
		job.mu.Unlock()

		for _, ev := range pending {
			payload, _ := json.Marshal(ev)
			if ev.Kind == "clear" {
				_, _ = fmt.Fprintf(w, "event: clear\ndata: {}\n\n")
			} else {
				_, _ = fmt.Fprintf(w, "event: output\ndata: %s\n\n", payload)
			}
		}
		if len(pending) > 0 {
			flusher.Flush()
		}

		if done {
			donePayload, _ := json.Marshal(map[string]any{
				"exit_code": exitCode,
				"error":     errMsg,
			})
			_, _ = fmt.Fprintf(w, "event: done\ndata: %s\n\n", donePayload)
			flusher.Flush()
			return
		}

		select {
		case <-r.Context().Done():
			return
		case <-notifyCh:
		}
	}
}

func (a *App) handleJobStop(w http.ResponseWriter, r *http.Request) {
	jobID := r.PathValue("id")
	job := a.getJob(jobID)
	if job == nil {
		writeError(w, http.StatusNotFound, "job not found")
		return
	}
	job.stop()
	writeJSON(w, http.StatusOK, map[string]bool{"stopped": true})
}

func (a *App) handleOpenFolder(w http.ResponseWriter, r *http.Request) {
	a.refreshPortableState()

	var body struct {
		Target string `json:"target"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&body)
	}

	a.mu.RLock()
	dataDir := a.dataDir
	portableRoot := a.portableRoot
	a.mu.RUnlock()

	targetDir := dataDir
	if body.Target == "portable" {
		targetDir = portableRoot
	} else if _, err := os.Stat(targetDir); err != nil {
		if _, rootErr := os.Stat(portableRoot); rootErr == nil {
			targetDir = portableRoot
		}
	}
	if strings.HasPrefix(targetDir, `\\`) || strings.HasPrefix(targetDir, "//") {
		writeError(w, http.StatusBadRequest, "UNC network paths are not permitted")
		return
	}
	targetDir = filepath.Clean(targetDir)

	if err := os.MkdirAll(targetDir, 0o700); err != nil {
		writeError(w, http.StatusInternalServerError, "cannot prepare folder: "+err.Error())
		return
	}
	if err := openPathInFileManager(targetDir); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to open folder: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"opened": targetDir})
}

func isAllowedExternalGoogleURL(raw string) (*url.URL, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || !strings.EqualFold(u.Scheme, "https") {
		return nil, false
	}
	host := strings.ToLower(strings.TrimSpace(u.Hostname()))
	if host == "" {
		return nil, false
	}
	for _, allowed := range []string{"google.com", "antigravity.dev", "antigravity.google"} {
		if host == allowed || strings.HasSuffix(host, "."+allowed) {
			return u, true
		}
	}
	return nil, false
}

func (a *App) handleBrowsers(w http.ResponseWriter, r *http.Request) {
	fn := a.listBrowsersFn
	if fn == nil {
		fn = browser.ListBrowsersAndProfiles
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"browsers": fn(),
	})
}

func (a *App) handleOpenURL(w http.ResponseWriter, r *http.Request) {
	var body struct {
		URL            string `json:"url"`
		Email          string `json:"email,omitempty"`
		AccountChooser bool   `json:"account_chooser,omitempty"`
		Browser        string `json:"browser,omitempty"`
		ProfileDir     string `json:"profile_dir,omitempty"`
		AutoMatchEmail string `json:"auto_match_email,omitempty"`
		Incognito      bool   `json:"incognito,omitempty"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 16*1024)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload: "+err.Error())
		return
	}
	parsed, ok := isAllowedExternalGoogleURL(body.URL)
	if !ok {
		writeError(w, http.StatusBadRequest, "yalnızca güvenilir Google / Antigravity HTTPS adresleri açılabilir")
		return
	}
	finalURL := parsed.String()
	if body.AccountChooser && strings.TrimSpace(body.Email) != "" {
		finalURL = api.BuildAccountChooserURL(body.Email, finalURL)
	}

	autoEmail := strings.TrimSpace(body.AutoMatchEmail)
	if autoEmail == "" && strings.TrimSpace(body.Email) != "" {
		autoEmail = strings.TrimSpace(body.Email)
	}
	useBrowserOpts := strings.TrimSpace(body.Browser) != "" ||
		strings.TrimSpace(body.ProfileDir) != "" ||
		autoEmail != ""

	if useBrowserOpts && a.openBrowserFn == nil {
		opener := a.openBrowserWithOptsFn
		if opener == nil {
			opener = api.OpenBrowserWithOptions
		}
		if err := opener(finalURL, browser.OpenOptions{
			Browser:        body.Browser,
			ProfileDir:     body.ProfileDir,
			AutoMatchEmail: autoEmail,
			Incognito:      body.Incognito,
		}); err != nil {
			writeError(w, http.StatusInternalServerError, "tarayıcı açılamadı: "+err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"opened": finalURL})
		return
	}

	opener := a.openBrowserFn
	if opener == nil {
		if body.Incognito {
			opener = api.OpenBrowserIncognitoURL
		} else {
			opener = api.OpenBrowserURL
		}
	}
	if err := opener(finalURL); err != nil {
		writeError(w, http.StatusInternalServerError, "tarayıcı açılamadı: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"opened": finalURL})
}

func (a *App) handleConfig(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	root := a.portableRoot
	cfgPath := filepath.Join(root, "anti-config.json")
	a.mu.Unlock()

	if r.Method == http.MethodGet || r.ContentLength == 0 {
		a.refreshPortableState()
		a.mu.RLock()
		resp := map[string]any{
			"portable":      a.portableOn,
			"portable_root": a.portableRoot,
			"data_dir":      a.dataDir,
			"config_path":   cfgPath,
			"config":        a.config,
			"files":         a.buildPortableFiles(a.portableRoot, a.dataDir),
		}
		a.mu.RUnlock()
		writeJSON(w, http.StatusOK, resp)
		return
	}

	var req ConfigUpdateRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
		if errors.Is(err, io.EOF) {
			a.refreshPortableState()
			a.mu.RLock()
			resp := map[string]any{
				"portable":      a.portableOn,
				"portable_root": a.portableRoot,
				"data_dir":      a.dataDir,
				"config_path":   cfgPath,
				"config":        a.config,
				"files":         a.buildPortableFiles(a.portableRoot, a.dataDir),
			}
			a.mu.RUnlock()
			writeJSON(w, http.StatusOK, resp)
			return
		}
		writeError(w, http.StatusBadRequest, "invalid JSON payload: "+err.Error())
		return
	}

	current, _ := readPortableConfigFile(cfgPath)
	if req.Portable != nil {
		p := *req.Portable
		current.Portable = &p
	}
	if req.DataDir != nil {
		cleaned := strings.TrimSpace(*req.DataDir)
		if cleaned == "" {
			cleaned = "data"
		}
		if strings.HasPrefix(cleaned, `\\`) || strings.HasPrefix(cleaned, "//") {
			writeError(w, http.StatusBadRequest, "UNC paths are not allowed for data_dir")
			return
		}
		isPortable := current.Portable == nil || *current.Portable
		if isPortable && root != "" {
			resolved := cleaned
			if !filepath.IsAbs(resolved) {
				resolved = filepath.Join(root, resolved)
			}
			rel, relErr := filepath.Rel(filepath.Clean(root), filepath.Clean(resolved))
			if relErr != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
				writeError(w, http.StatusBadRequest, "portable data_dir must remain inside portable root")
				return
			}
		}
		current.DataDir = cleaned
	} else if strings.TrimSpace(current.DataDir) == "" {
		current.DataDir = "data"
	}

	if err := writeJSONFileAtomic(cfgPath, current); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to write anti-config.json: "+err.Error())
		return
	}

	if req.CreateMarker != nil {
		markerPath := filepath.Join(root, "anti.portable")
		if *req.CreateMarker {
			_ = os.WriteFile(markerPath, nil, 0o600)
		} else {
			_ = os.Remove(markerPath)
		}
	}

	if current.Portable != nil && *current.Portable {
		targetData := current.DataDir
		if !filepath.IsAbs(targetData) {
			targetData = filepath.Join(root, targetData)
		}
		_ = os.MkdirAll(targetData, 0o700)
	}

	a.refreshPortableState()
	a.mu.RLock()
	resp := map[string]any{
		"saved":         true,
		"portable":      a.portableOn,
		"portable_root": a.portableRoot,
		"data_dir":      a.dataDir,
		"config_path":   cfgPath,
		"config":        a.config,
		"files":         a.buildPortableFiles(a.portableRoot, a.dataDir),
	}
	a.mu.RUnlock()
	writeJSON(w, http.StatusOK, resp)
}

func (a *App) handlePortableMigrate(w http.ResponseWriter, r *http.Request) {
	a.refreshPortableState()
	var req struct {
		SourceDir string `json:"source_dir"`
		Overwrite bool   `json:"overwrite"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 32*1024)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload: "+err.Error())
		return
	}
	srcRaw := strings.TrimSpace(req.SourceDir)
	if srcRaw == "" {
		writeError(w, http.StatusBadRequest, "kaynak veri klasörü (source_dir) gerekli")
		return
	}
	if strings.HasPrefix(srcRaw, `\\`) || strings.HasPrefix(srcRaw, "//") {
		writeError(w, http.StatusBadRequest, "UNC ağ yolları desteklenmiyor")
		return
	}

	a.mu.RLock()
	root := a.portableRoot
	dstDir := a.dataDir
	a.mu.RUnlock()
	if strings.TrimSpace(dstDir) == "" {
		writeError(w, http.StatusBadRequest, "aktif veri klasörü yapılandırılmamış")
		return
	}

	srcDir := srcRaw
	if !filepath.IsAbs(srcDir) && root != "" {
		srcDir = filepath.Join(root, srcDir)
	}
	srcClean := filepath.Clean(srcDir)
	dstClean := filepath.Clean(dstDir)
	if strings.EqualFold(srcClean, dstClean) {
		writeError(w, http.StatusBadRequest, "kaynak ve hedef veri klasörü aynı olamaz")
		return
	}

	srcDB := filepath.Join(srcClean, "cloud_accounts.db")
	if info, err := os.Stat(srcDB); err != nil || info.IsDir() {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("kaynak klasörde veritabanı bulunamadı (%s)", srcDB))
		return
	}

	dstDB := filepath.Join(dstClean, "cloud_accounts.db")
	if !req.Overwrite {
		if info, err := os.Stat(dstDB); err == nil && !info.IsDir() && info.Size() > 0 {
			writeError(w, http.StatusConflict, "hedef veri klasöründe mevcut bir cloud_accounts.db zaten var; üzerine yazmak için overwrite seçin")
			return
		}
	}

	if err := os.MkdirAll(dstClean, 0o700); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	// Close pooled SQLite handles before replacing the destination database file on Windows.
	db.CloseDBPool()

	var copied []string
	// Snapshot source SQLite DB cleanly into a temp file first, then rename into destination.
	tmpDB, err := os.CreateTemp(dstClean, "cloud_accounts.db.migrate-*")
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	tmpDBPath := tmpDB.Name()
	_ = tmpDB.Close()
	_ = os.Remove(tmpDBPath)
	defer os.Remove(tmpDBPath)

	if err := db.SnapshotSQLiteFile(srcDB, tmpDBPath); err != nil {
		if copyErr := copyRegularFileAtomic(srcDB, tmpDBPath); copyErr != nil {
			writeError(w, http.StatusInternalServerError, "veritabanı kopyalanamadı: "+err.Error())
			return
		}
	}
	_ = os.Remove(dstDB + "-wal")
	_ = os.Remove(dstDB + "-shm")
	if err := os.Rename(tmpDBPath, dstDB); err != nil {
		writeError(w, http.StatusInternalServerError, "veritabanı hedefe taşınamadı: "+err.Error())
		return
	}
	_ = crypto.RestrictOwnerOnly(dstDB)
	copied = append(copied, "cloud_accounts.db")

	for _, extra := range []string{".mk", "aliases.json"} {
		sPath := filepath.Join(srcClean, extra)
		if info, err := os.Stat(sPath); err == nil && !info.IsDir() {
			dPath := filepath.Join(dstClean, extra)
			if err := copyRegularFileAtomic(sPath, dPath); err != nil {
				writeError(w, http.StatusInternalServerError, fmt.Sprintf("%s kopyalanamadı: %v", extra, err))
				return
			}
			_ = crypto.RestrictOwnerOnly(dPath)
			copied = append(copied, extra)
		}
	}

	_ = a.syncGatewayDataPaths()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"copied":   copied,
		"data_dir": a.dataDir,
	})
}

func copyRegularFileAtomic(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp, err := os.CreateTemp(filepath.Dir(dst), filepath.Base(dst)+".tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := io.Copy(tmp, in); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, dst); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func writeJSONFileAtomic(path string, v any) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmpFile, err := os.CreateTemp(dir, filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmpFile.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if err := tmpFile.Chmod(0o600); err != nil {
		_ = tmpFile.Close()
		return err
	}
	if _, err := tmpFile.Write(data); err != nil {
		_ = tmpFile.Close()
		return err
	}
	if err := tmpFile.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func (a *App) handleInstallPath(w http.ResponseWriter, r *http.Request) {
	a.refreshPortableState()

	a.mu.RLock()
	targetDir := a.portableRoot
	if a.antiPath != "" {
		targetDir = filepath.Dir(a.antiPath)
	}
	a.mu.RUnlock()

	if strings.TrimSpace(targetDir) == "" {
		writeError(w, http.StatusBadRequest, "PATH'e eklenecek klasör bulunamadı")
		return
	}

	changed, err := installDirToUserPath(targetDir)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	msg := "Zaten kullanıcı PATH ortam değişkeninde tanımlı."
	if changed {
		msg = "Kullanıcı PATH ortam değişkenine eklendi. Açık terminalleri yeniden başlatarak her yerden 'anti' yazabilirsiniz."
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"installed":       true,
		"changed":         changed,
		"path_target_dir": targetDir,
		"message":         msg,
	})
}

func (a *App) handleUninstallPath(w http.ResponseWriter, r *http.Request) {
	a.refreshPortableState()

	a.mu.RLock()
	targetDir := a.portableRoot
	if a.antiPath != "" {
		targetDir = filepath.Dir(a.antiPath)
	}
	a.mu.RUnlock()

	if strings.TrimSpace(targetDir) == "" {
		writeError(w, http.StatusBadRequest, "PATH'ten kaldırılacak klasör bulunamadı")
		return
	}

	changed, err := removeDirFromUserPath(targetDir)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	msg := "Zaten kullanıcı PATH ortam değişkeninde bulunmuyordu."
	if changed {
		msg = "Kullanıcı PATH ortam değişkeninden kaldırıldı. Değişiklik yeni açılacak terminallerde geçerli olur."
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"installed":       false,
		"changed":         changed,
		"path_target_dir": targetDir,
		"message":         msg,
	})
}

func (a *App) getIDEStatus() process.IDEAppStatus {
	if a.ideStatusFn != nil {
		return a.ideStatusFn()
	}
	return process.GetIDEStatus()
}

func (a *App) startIDE() error {
	if a.ideStartFn != nil {
		return a.ideStartFn()
	}
	return process.StartForTarget(target.IDE)
}

func (a *App) stopIDE() error {
	if a.ideStopFn != nil {
		return a.ideStopFn()
	}
	return process.KillForTarget(target.IDE)
}

func (a *App) waitForIDEStart(timeout time.Duration) process.IDEAppStatus {
	if a.ideWaitStartFn != nil {
		return a.ideWaitStartFn(timeout)
	}
	return process.WaitForIDEStart(timeout)
}

func (a *App) handleAppStatus(w http.ResponseWriter, r *http.Request) {
	st := a.getIDEStatus()
	writeJSON(w, http.StatusOK, AppStatusResponse{
		Running:      st.Running,
		ProcessCount: st.ProcessCount,
		ExePath:      st.ExePath,
		Available:    st.Available,
	})
}

func (a *App) handleAppControl(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Action string `json:"action"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload: "+err.Error())
		return
	}
	action := strings.ToLower(strings.TrimSpace(req.Action))
	var msg string
	var st process.IDEAppStatus

	switch action {
	case "start":
		st = a.getIDEStatus()
		if st.Running {
			msg = "Antigravity IDE zaten açık."
		} else {
			if err := a.startIDE(); err != nil {
				writeError(w, http.StatusBadRequest, "Antigravity başlatılamadı: "+err.Error())
				return
			}
			st = a.waitForIDEStart(4 * time.Second)
			if st.Running {
				msg = "Antigravity IDE başlatıldı."
			} else {
				msg = "Antigravity IDE başlatma isteği gönderildi."
			}
		}
	case "stop":
		st = a.getIDEStatus()
		if !st.Running {
			msg = "Antigravity IDE zaten kapalı."
		} else {
			if err := a.stopIDE(); err != nil {
				writeError(w, http.StatusInternalServerError, "Antigravity kapatılamadı: "+err.Error())
				return
			}
			st = a.getIDEStatus()
			msg = "Antigravity IDE kapatıldı."
		}
	case "restart":
		st = a.getIDEStatus()
		if st.Running {
			if err := a.stopIDE(); err != nil {
				writeError(w, http.StatusInternalServerError, "Antigravity kapatılamadı: "+err.Error())
				return
			}
		}
		if err := a.startIDE(); err != nil {
			writeError(w, http.StatusBadRequest, "Antigravity yeniden başlatılamadı: "+err.Error())
			return
		}
		st = a.waitForIDEStart(4 * time.Second)
		msg = "Antigravity IDE yeniden başlatıldı."
	default:
		writeError(w, http.StatusBadRequest, fmt.Sprintf("geçersiz işlem %q (start, stop veya restart olmalı)", req.Action))
		return
	}

	writeJSON(w, http.StatusOK, AppStatusResponse{
		Running:      st.Running,
		ProcessCount: st.ProcessCount,
		ExePath:      st.ExePath,
		Available:    st.Available,
		Message:      msg,
	})
}

func normalizeGuiTier(raw string) (string, error) {
	cleaned := strings.ToLower(strings.TrimSpace(raw))
	switch cleaned {
	case "", "none", "clear", "-":
		return "", nil
	case "ultra", "ai-ultra", "ai ultra", "ai_ultra":
		return "ultra", nil
	case "pro", "ai-pro", "ai pro", "ai_pro":
		return "pro", nil
	case "student", "ogrenci", "öğrenci", "edu":
		return "student", nil
	case "plus", "ai-plus", "ai plus", "ai_plus":
		return "plus", nil
	case "free", "standard", "standart", "basic":
		return "free", nil
	default:
		return "", fmt.Errorf("geçersiz plan %q (ultra, pro, student, plus, free veya clear olmalı)", raw)
	}
}

func (a *App) handleSetAccountTier(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email string `json:"email"`
		Tier  string `json:"tier"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload: "+err.Error())
		return
	}
	email := strings.TrimSpace(req.Email)
	if email == "" || strings.HasPrefix(email, "-") || strings.ContainsAny(email, " \t\r\n") {
		writeError(w, http.StatusBadRequest, "valid email is required")
		return
	}
	if parsed, mErr := mail.ParseAddress(email); mErr != nil || parsed.Address != email {
		writeError(w, http.StatusBadRequest, "invalid email address")
		return
	}
	norm, err := normalizeGuiTier(req.Tier)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	tierArg := norm
	if tierArg == "" {
		tierArg = "clear"
	}

	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()

	runFn := a.runSimpleAntiFn
	if runFn == nil {
		runFn = a.runSimpleAnti
	}
	out, err := runFn(ctx, "tier", email, tierArg)
	if err != nil {
		msg := strings.TrimSpace(StripANSI(out))
		if msg == "" {
			msg = err.Error()
		}
		if strings.Contains(msg, "not found") || strings.Contains(msg, "invalid tier") {
			writeError(w, http.StatusBadRequest, msg)
			return
		}
		writeError(w, http.StatusInternalServerError, msg)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":    true,
		"email": email,
		"tier":  norm,
	})
}

func (a *App) handleRegisterAccounts(w http.ResponseWriter, r *http.Request) {
	type registerEntry struct {
		Email string `json:"email"`
		Tier  string `json:"tier,omitempty"`
		Name  string `json:"name,omitempty"`
	}
	var req struct {
		Entries []registerEntry `json:"entries"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 256*1024)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload: "+err.Error())
		return
	}
	if len(req.Entries) == 0 {
		writeError(w, http.StatusBadRequest, "en az bir e-posta adresi gerekli")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	runFn := a.runSimpleAntiFn
	if runFn == nil {
		runFn = a.runSimpleAnti
	}

	added := 0
	var errs []string
	for _, entry := range req.Entries {
		email := strings.TrimSpace(entry.Email)
		parsedMail, mErr := mail.ParseAddress(email)
		if email == "" || strings.HasPrefix(email, "-") || mErr != nil || parsedMail.Address != email || strings.ContainsAny(email, " \t\r\n") {
			errs = append(errs, fmt.Sprintf("geçersiz e-posta: %q", entry.Email))
			continue
		}
		normTier, err := normalizeGuiTier(entry.Tier)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", email, err))
			continue
		}
		args := []string{"register"}
		if normTier != "" {
			args = append(args, "--tier", normTier)
		}
		if name := strings.TrimSpace(entry.Name); name != "" {
			args = append(args, "--name", name)
		}
		args = append(args, email)

		out, err := runFn(ctx, args...)
		if err != nil {
			msg := strings.TrimSpace(StripANSI(out))
			if msg == "" {
				msg = err.Error()
			}
			errs = append(errs, fmt.Sprintf("%s: %s", email, msg))
			continue
		}
		added++
	}

	if added == 0 && len(errs) > 0 {
		writeError(w, http.StatusBadRequest, strings.Join(errs, "; "))
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"added":  added,
		"total":  len(req.Entries),
		"errors": errs,
	})
}

func (a *App) handlePortableZipBackup(w http.ResponseWriter, r *http.Request) {
	a.refreshPortableState()

	a.mu.RLock()
	root := a.portableRoot
	dataDir := a.dataDir
	a.mu.RUnlock()

	if strings.TrimSpace(dataDir) == "" {
		writeError(w, http.StatusBadRequest, "aktif veri klasörü bulunamadı")
		return
	}

	type zipEntrySpec struct {
		archivePath string
		diskPath    string
	}
	dbSrcPath := filepath.Join(dataDir, "cloud_accounts.db")
	dbSnapPath := dbSrcPath
	if snapDir, snapErr := os.MkdirTemp("", "anti-zip-snap-*"); snapErr == nil {
		defer os.RemoveAll(snapDir)
		candidateSnap := filepath.Join(snapDir, "cloud_accounts.db")
		if db.SnapshotSQLiteFile(dbSrcPath, candidateSnap) == nil {
			dbSnapPath = candidateSnap
		}
	}

	candidates := []zipEntrySpec{
		{"data/cloud_accounts.db", dbSnapPath},
		{"data/.mk", filepath.Join(dataDir, ".mk")},
		{"data/aliases.json", filepath.Join(dataDir, "aliases.json")},
	}
	if root != "" {
		candidates = append(candidates,
			zipEntrySpec{"anti-config.json", filepath.Join(root, "anti-config.json")},
			zipEntrySpec{"anti.portable", filepath.Join(root, "anti.portable")},
		)
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	addedFiles := 0

	for _, c := range candidates {
		info, err := os.Stat(c.diskPath)
		if err != nil || info.IsDir() {
			continue
		}
		raw, err := os.ReadFile(c.diskPath)
		if err != nil {
			continue
		}
		f, err := zw.Create(c.archivePath)
		if err != nil {
			_ = zw.Close()
			writeError(w, http.StatusInternalServerError, "zip entry oluşturulamadı: "+err.Error())
			return
		}
		if _, err := f.Write(raw); err != nil {
			_ = zw.Close()
			writeError(w, http.StatusInternalServerError, "zip yazma hatası: "+err.Error())
			return
		}
		addedFiles++
	}

	if addedFiles == 0 {
		_ = zw.Close()
		writeError(w, http.StatusNotFound, "yedeklenecek veri dosyası bulunamadı (önce anti init veya giriş yapın)")
		return
	}

	readmeWriter, err := zw.Create("BACKUP_README.txt")
	if err == nil {
		_, _ = readmeWriter.Write([]byte(
			"anti Portable Full Backup\r\n" +
				"Created: " + time.Now().UTC().Format(time.RFC3339) + "\r\n\r\n" +
				"WARNING: data/.mk is the AES-GCM master key used to encrypt OAuth tokens in data/cloud_accounts.db.\r\n" +
				"Keep this archive private and do not share or upload it publicly.\r\n",
		))
	}

	if err := zw.Close(); err != nil {
		writeError(w, http.StatusInternalServerError, "zip kapatma hatası: "+err.Error())
		return
	}

	filename := fmt.Sprintf("anti-portable-backup-%s.zip", time.Now().Format("20060102-150405"))
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
	w.Header().Set("Content-Length", strconv.Itoa(buf.Len()))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
}

func (a *App) effectiveDisconnectGrace() time.Duration {
	if a.disconnectGrace > 0 {
		return a.disconnectGrace
	}
	return 4 * time.Second
}

func (a *App) scheduleDisconnectShutdownLocked(delay time.Duration) {
	if !a.autoShutdown || a.activeClients > 0 {
		return
	}
	if a.disconnectTimer != nil {
		a.disconnectTimer.Stop()
	}
	a.disconnectTimer = time.AfterFunc(delay, func() {
		a.lifecycleMu.Lock()
		stillDisconnected := a.activeClients == 0
		a.disconnectTimer = nil
		a.lifecycleMu.Unlock()
		if !stillDisconnected {
			return
		}
		if a.proxyMgr != nil && a.proxyMgr.Status().Running {
			return
		}
		a.stopAllJobs()
		if a.shutdownFn != nil {
			a.shutdownFn()
		}
	})
}

func (a *App) handleLifecycle(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)

	a.lifecycleMu.Lock()
	a.activeClients++
	if a.disconnectTimer != nil {
		a.disconnectTimer.Stop()
		a.disconnectTimer = nil
	}
	a.lifecycleMu.Unlock()

	defer func() {
		a.lifecycleMu.Lock()
		if a.activeClients > 0 {
			a.activeClients--
		}
		if a.activeClients == 0 {
			a.scheduleDisconnectShutdownLocked(a.effectiveDisconnectGrace())
		}
		a.lifecycleMu.Unlock()
	}()

	_, _ = fmt.Fprint(w, "event: ready\ndata: ok\n\n")
	flusher.Flush()

	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

func (a *App) handleClientBye(w http.ResponseWriter, r *http.Request) {
	a.lifecycleMu.Lock()
	if a.autoShutdown && a.activeClients == 0 {
		a.scheduleDisconnectShutdownLocked(a.effectiveDisconnectGrace())
	}
	a.lifecycleMu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}

func (a *App) handleShutdown(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "shutting_down"})
	a.stopAllJobs()
	if a.shutdownFn != nil {
		go func() {
			time.Sleep(80 * time.Millisecond)
			a.shutdownFn()
		}()
	}
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
