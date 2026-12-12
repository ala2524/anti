package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ala2524/anti/internal/browser"
	"github.com/ala2524/anti/internal/device"
	"github.com/ala2524/anti/internal/process"
)

func TestResolvePortableState(t *testing.T) {
	root := t.TempDir()

	// 1. Default standard mode when no markers or flags exist.
	on, dir := resolvePortableState(root, PortableConfig{}, false, false, "")
	if on {
		t.Fatalf("expected standard mode, got portable (%s)", dir)
	}

	// 2. anti.portable marker activates portable <root>/data.
	marker := filepath.Join(root, "anti.portable")
	if err := os.WriteFile(marker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	on, dir = resolvePortableState(root, PortableConfig{}, false, false, "")
	if !on || dir != filepath.Join(root, "data") {
		t.Fatalf("expected portable <root>/data, got on=%v dir=%s", on, dir)
	}

	// 3. anti-config.json with portable:false disables auto-portable.
	falseVal := false
	on, _ = resolvePortableState(root, PortableConfig{Portable: &falseVal, DataDir: "custom"}, true, false, "")
	if on {
		t.Fatal("expected portable:false config to disable auto-portable")
	}

	// 4. --portable flag overrides portable:false config and uses cfg.DataDir.
	on, dir = resolvePortableState(root, PortableConfig{Portable: &falseVal, DataDir: "custom"}, true, true, "")
	if !on || dir != filepath.Join(root, "custom") {
		t.Fatalf("expected --portable to use <root>/custom, got on=%v dir=%s", on, dir)
	}

	// 5. --data-dir overrides everything.
	explicit := filepath.Join(root, "explicit-dir")
	on, dir = resolvePortableState(root, PortableConfig{DataDir: "custom"}, true, true, explicit)
	if on || dir != explicit {
		t.Fatalf("expected explicit data-dir %s with portable=false, got on=%v dir=%s", explicit, on, dir)
	}
}

func TestBuildValidatedCommandArgs(t *testing.T) {
	det := CommandDetail{
		Name:      "switch",
		Dangerous: false,
		Flags: []FlagSpec{
			{Name: "target", Shorthand: "t", Type: "string", Default: "all"},
			{Name: "help", Shorthand: "h", Type: "bool"},
		},
	}

	args, stdin, err := buildValidatedCommandArgs(det, RunRequest{
		Command: "switch",
		Args:    []string{"alice@example.com"},
		Flags:   map[string]any{"target": "ide"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if stdin != "" {
		t.Fatalf("unexpected stdin: %q", stdin)
	}
	want := []string{"switch", "--target", "ide", "alice@example.com"}
	if !reflect.DeepEqual(args, want) {
		t.Fatalf("got %v, want %v", args, want)
	}

	// Unknown flag rejected.
	if _, _, err := buildValidatedCommandArgs(det, RunRequest{
		Command: "switch",
		Flags:   map[string]any{"shell": "bash"},
	}); err == nil {
		t.Fatal("expected unknown flag error")
	}

	// Dangerous command without --yes uses stdin fallback when Confirm=true.
	rmNoYes := CommandDetail{Name: "remove", Dangerous: true}
	args, stdin, err = buildValidatedCommandArgs(rmNoYes, RunRequest{
		Command: "remove",
		Args:    []string{"alice@example.com"},
		Confirm: true,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if stdin != "y\n" {
		t.Fatalf("expected stdin y\\n, got %q", stdin)
	}
	if !reflect.DeepEqual(args, []string{"remove", "alice@example.com"}) {
		t.Fatalf("unexpected args: %v", args)
	}

	// Dangerous command with --yes flag appends --yes instead of stdin.
	rmWithYes := CommandDetail{
		Name:      "remove",
		Dangerous: true,
		Flags:     []FlagSpec{{Name: "yes", Shorthand: "y", Type: "bool"}},
	}
	args, stdin, err = buildValidatedCommandArgs(rmWithYes, RunRequest{
		Command: "remove",
		Args:    []string{"alice@example.com"},
		Confirm: true,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if stdin != "" {
		t.Fatalf("expected empty stdin when --yes exists, got %q", stdin)
	}
	if !reflect.DeepEqual(args, []string{"remove", "--yes", "alice@example.com"}) {
		t.Fatalf("unexpected args: %v", args)
	}
}

func TestConfigAndRunValidationHandlers(t *testing.T) {
	root := t.TempDir()
	app := &App{
		portableRootOverride: root,
		cmdMap: map[string]CommandSpec{
			"list": {Name: "list", Description: "List accounts"},
		},
		cmdDetails: map[string]CommandDetail{
			"list": {Name: "list"},
		},
		jobs: make(map[string]*Job),
	}
	app.refreshPortableState()

	mux := http.NewServeMux()
	app.registerRoutes(mux)

	// POST /api/config writes anti-config.json and anti.portable marker.
	payload := `{"portable":true,"data_dir":"portable_data","create_marker":true}`
	req := httptest.NewRequest(http.MethodPost, "/api/config", strings.NewReader(payload))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/config status=%d body=%s", rec.Code, rec.Body.String())
	}

	if _, err := os.Stat(filepath.Join(root, "anti-config.json")); err != nil {
		t.Fatalf("expected anti-config.json to be created: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "anti.portable")); err != nil {
		t.Fatalf("expected anti.portable to be created: %v", err)
	}

	var cfgResp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &cfgResp); err != nil {
		t.Fatal(err)
	}
	if cfgResp["portable"] != true {
		t.Fatalf("expected portable=true, got %v", cfgResp["portable"])
	}

	// POST /api/run rejects unknown command not in --help.
	badRun := httptest.NewRequest(http.MethodPost, "/api/run", bytes.NewBufferString(`{"command":"sh -c whoami"}`))
	badRec := httptest.NewRecorder()
	mux.ServeHTTP(badRec, badRun)
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for unknown command, got %d (%s)", badRec.Code, badRec.Body.String())
	}
}

func TestPathEnvHelpers(t *testing.T) {
	sep := string(filepath.ListSeparator)
	dir := filepath.Join(t.TempDir(), "anti-v1.0.1-windows-amd64")
	other := filepath.Join(t.TempDir(), "anti-v1")

	if pathContainsDir("", dir, true) {
		t.Fatalf("empty PATH should not match")
	}
	if pathContainsDir(other, dir, true) {
		t.Fatalf("prefix-similar dir %q should not falsely match %q", other, dir)
	}

	next, changed := prependDirToPath(other+sep, dir, true)
	if !changed {
		t.Fatalf("expected prependDirToPath to report changed=true")
	}
	if !pathContainsDir(next, dir, true) {
		t.Fatalf("expected %q to contain %q", next, dir)
	}

	// Idempotent when already present (even with trailing separator or different case on case-insensitive mode).
	again, changedAgain := prependDirToPath(next, strings.ToUpper(dir)+string(filepath.Separator), true)
	if changedAgain {
		t.Fatalf("expected idempotent prepend when already present, got %q", again)
	}

	// Remove removes matching entry (case-insensitive) and preserves other entries.
	removed, changedRemoved := removeDirFromPath(next, strings.ToUpper(dir), true)
	if !changedRemoved {
		t.Fatalf("expected removeDirFromPath to report changed=true")
	}
	if pathContainsDir(removed, dir, true) || !pathContainsDir(removed, other, true) {
		t.Fatalf("unexpected PATH after remove: %q", removed)
	}

	// Removing last remaining entry returns empty string.
	empty, changedLast := removeDirFromPath(removed, other, true)
	if !changedLast || empty != "" {
		t.Fatalf("expected empty PATH after removing last entry, got %q (changed=%v)", empty, changedLast)
	}
}

func TestParseAccountsJSONAndDoctorOutput(t *testing.T) {
	rawJSON := `[{"id":"1","email":"a@example.com","active_cli":true,"active_ide":false,"gem_pro":"80%","gem_pro_pct":80,"avg_remaining_pct":75,"avg_used_pct":25,"models":[{"provider":"GOOGLE","name":"gemini-2.5-pro","remaining_pct":80,"used_pct":20}]}]`
	accounts, ok := ParseAccountsJSON(rawJSON)
	if !ok || len(accounts) != 1 {
		t.Fatalf("expected 1 parsed account, got ok=%v len=%d", ok, len(accounts))
	}
	if !accounts[0].ActiveCLI || accounts[0].AvgUsedPct == nil || *accounts[0].AvgUsedPct != 25 {
		t.Fatalf("unexpected parsed account: %+v", accounts[0])
	}
	if _, ok := ParseAccountsJSON("EMAIL STATUS"); ok {
		t.Fatalf("expected non-JSON table text to return ok=false")
	}

	docRaw := "Running diagnostics...\n✓ MODE: portable (C:\\anti\\data)\n⚠ IDE_DB: not found\n✗ DATABASE: permission denied\n"
	doc := ParseDoctorOutput(docRaw)
	if doc.OK {
		t.Fatalf("expected doc.OK=false when error check exists")
	}
	if len(doc.Checks) != 3 {
		t.Fatalf("expected 3 doctor checks, got %d", len(doc.Checks))
	}
	if doc.Checks[0].Key != "MODE" || doc.Checks[0].Status != "ok" ||
		doc.Checks[1].Key != "IDE_DB" || doc.Checks[1].Status != "warn" ||
		doc.Checks[2].Key != "DATABASE" || doc.Checks[2].Status != "error" {
		t.Fatalf("unexpected doctor checks: %+v", doc.Checks)
	}
}

func TestAppStatusAndControlHandlers(t *testing.T) {
	running := false
	startCalls, stopCalls, waitCalls := 0, 0, 0
	app := &App{
		jobs: make(map[string]*Job),
		ideStatusFn: func() process.IDEAppStatus {
			cnt := 0
			if running {
				cnt = 4
			}
			return process.IDEAppStatus{
				Running:      running,
				ProcessCount: cnt,
				ExePath:      `C:\app\Antigravity.exe`,
				Available:    true,
			}
		},
		ideStartFn: func() error {
			startCalls++
			running = true
			return nil
		},
		ideStopFn: func() error {
			stopCalls++
			running = false
			return nil
		},
		ideWaitStartFn: func(d time.Duration) process.IDEAppStatus {
			waitCalls++
			return process.IDEAppStatus{
				Running:      running,
				ProcessCount: 4,
				ExePath:      `C:\app\Antigravity.exe`,
				Available:    true,
			}
		},
	}
	mux := http.NewServeMux()
	app.registerRoutes(mux)

	statusReq := httptest.NewRequest(http.MethodGet, "/api/app-status", nil)
	statusRec := httptest.NewRecorder()
	mux.ServeHTTP(statusRec, statusReq)
	if statusRec.Code != http.StatusOK {
		t.Fatalf("GET /api/app-status status=%d body=%s", statusRec.Code, statusRec.Body.String())
	}
	var st AppStatusResponse
	if err := json.Unmarshal(statusRec.Body.Bytes(), &st); err != nil {
		t.Fatalf("invalid app-status json: %v", err)
	}
	if st.Running || !st.Available {
		t.Fatalf("expected stopped & available initially, got %+v", st)
	}

	// Start when stopped
	startRec := httptest.NewRecorder()
	mux.ServeHTTP(startRec, httptest.NewRequest(http.MethodPost, "/api/app-control", strings.NewReader(`{"action":"start"}`)))
	if startRec.Code != http.StatusOK {
		t.Fatalf("start status=%d body=%s", startRec.Code, startRec.Body.String())
	}
	_ = json.Unmarshal(startRec.Body.Bytes(), &st)
	if !st.Running || startCalls != 1 || waitCalls != 1 {
		t.Fatalf("unexpected start result: st=%+v startCalls=%d waitCalls=%d", st, startCalls, waitCalls)
	}

	// Start idempotent when already running
	startAgainRec := httptest.NewRecorder()
	mux.ServeHTTP(startAgainRec, httptest.NewRequest(http.MethodPost, "/api/app-control", strings.NewReader(`{"action":"start"}`)))
	_ = json.Unmarshal(startAgainRec.Body.Bytes(), &st)
	if startCalls != 1 || !strings.Contains(st.Message, "zaten açık") {
		t.Fatalf("expected idempotent start when running, got startCalls=%d st=%+v", startCalls, st)
	}

	// Stop when running
	stopRec := httptest.NewRecorder()
	mux.ServeHTTP(stopRec, httptest.NewRequest(http.MethodPost, "/api/app-control", strings.NewReader(`{"action":"stop"}`)))
	_ = json.Unmarshal(stopRec.Body.Bytes(), &st)
	if st.Running || stopCalls != 1 {
		t.Fatalf("unexpected stop result: st=%+v stopCalls=%d", st, stopCalls)
	}

	// Stop idempotent when already stopped
	stopAgainRec := httptest.NewRecorder()
	mux.ServeHTTP(stopAgainRec, httptest.NewRequest(http.MethodPost, "/api/app-control", strings.NewReader(`{"action":"stop"}`)))
	_ = json.Unmarshal(stopAgainRec.Body.Bytes(), &st)
	if stopCalls != 1 || !strings.Contains(st.Message, "zaten kapalı") {
		t.Fatalf("expected idempotent stop when closed, got stopCalls=%d st=%+v", stopCalls, st)
	}

	// Restart starts even when stopped
	restartRec := httptest.NewRecorder()
	mux.ServeHTTP(restartRec, httptest.NewRequest(http.MethodPost, "/api/app-control", strings.NewReader(`{"action":"restart"}`)))
	_ = json.Unmarshal(restartRec.Body.Bytes(), &st)
	if !st.Running || startCalls != 2 || waitCalls != 2 {
		t.Fatalf("unexpected restart result: st=%+v startCalls=%d waitCalls=%d", st, startCalls, waitCalls)
	}

	badCtrl := httptest.NewRequest(http.MethodPost, "/api/app-control", strings.NewReader(`{"action":"invalid"}`))
	badRec := httptest.NewRecorder()
	mux.ServeHTTP(badRec, badCtrl)
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid action, got %d (%s)", badRec.Code, badRec.Body.String())
	}
}

func TestSetAccountTierHandler(t *testing.T) {
	var calledArgs [][]string
	app := &App{
		jobs: make(map[string]*Job),
		runSimpleAntiFn: func(ctx context.Context, args ...string) (string, error) {
			calledArgs = append(calledArgs, append([]string{}, args...))
			return "ok", nil
		},
	}
	mux := http.NewServeMux()
	app.registerRoutes(mux)

	// Valid ultra
	req := httptest.NewRequest(http.MethodPost, "/api/account-tier", strings.NewReader(`{"email":"u@example.com","tier":"ultra"}`))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp["ok"] != true || resp["tier"] != "ultra" || resp["email"] != "u@example.com" {
		t.Fatalf("unexpected response: %+v", resp)
	}

	// Valid student
	reqStu := httptest.NewRequest(http.MethodPost, "/api/account-tier", strings.NewReader(`{"email":"s@example.com","tier":"student"}`))
	recStu := httptest.NewRecorder()
	mux.ServeHTTP(recStu, reqStu)
	if recStu.Code != http.StatusOK {
		t.Fatalf("expected 200 for student, got %d (%s)", recStu.Code, recStu.Body.String())
	}

	// Clear tier maps to "clear" arg and returns ""
	reqClr := httptest.NewRequest(http.MethodPost, "/api/account-tier", strings.NewReader(`{"email":"s@example.com","tier":""}`))
	recClr := httptest.NewRecorder()
	mux.ServeHTTP(recClr, reqClr)
	if recClr.Code != http.StatusOK {
		t.Fatalf("expected 200 for clear, got %d (%s)", recClr.Code, recClr.Body.String())
	}
	var clrResp map[string]any
	_ = json.Unmarshal(recClr.Body.Bytes(), &clrResp)
	if clrResp["tier"] != "" {
		t.Fatalf("expected empty tier after clear, got %+v", clrResp)
	}

	wantCalls := [][]string{
		{"tier", "u@example.com", "ultra"},
		{"tier", "s@example.com", "student"},
		{"tier", "s@example.com", "clear"},
	}
	if !reflect.DeepEqual(calledArgs, wantCalls) {
		t.Fatalf("calledArgs = %v, want %v", calledArgs, wantCalls)
	}

	// Missing email returns 400
	reqNoEmail := httptest.NewRequest(http.MethodPost, "/api/account-tier", strings.NewReader(`{"email":"  ","tier":"pro"}`))
	recNoEmail := httptest.NewRecorder()
	mux.ServeHTTP(recNoEmail, reqNoEmail)
	if recNoEmail.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for missing email, got %d", recNoEmail.Code)
	}

	// Invalid tier returns 400
	reqBadTier := httptest.NewRequest(http.MethodPost, "/api/account-tier", strings.NewReader(`{"email":"u@example.com","tier":"vip"}`))
	recBadTier := httptest.NewRecorder()
	mux.ServeHTTP(recBadTier, reqBadTier)
	if recBadTier.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid tier, got %d", recBadTier.Code)
	}
}

func TestRegisterAccountsHandler(t *testing.T) {
	var calledArgs [][]string
	app := &App{
		jobs: make(map[string]*Job),
		runSimpleAntiFn: func(ctx context.Context, args ...string) (string, error) {
			calledArgs = append(calledArgs, append([]string{}, args...))
			return "Added", nil
		},
	}
	mux := http.NewServeMux()
	app.registerRoutes(mux)

	// Empty entries rejected
	reqEmpty := httptest.NewRequest(http.MethodPost, "/api/accounts/register", strings.NewReader(`{"entries":[]}`))
	recEmpty := httptest.NewRecorder()
	mux.ServeHTTP(recEmpty, reqEmpty)
	if recEmpty.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for empty entries, got %d", recEmpty.Code)
	}

	// Valid bulk registration
	body := `{"entries":[{"email":"u1@example.com","tier":"AI Ultra","name":"Ana"},{"email":"u2@example.com","tier":"plus"}]}`
	req := httptest.NewRequest(http.MethodPost, "/api/accounts/register", strings.NewReader(body))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	var resp struct {
		Added  int      `json:"added"`
		Total  int      `json:"total"`
		Errors []string `json:"errors"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Added != 2 || resp.Total != 2 || len(resp.Errors) != 0 {
		t.Fatalf("unexpected response: %+v", resp)
	}
	want := [][]string{
		{"register", "--tier", "ultra", "--name", "Ana", "u1@example.com"},
		{"register", "--tier", "plus", "u2@example.com"},
	}
	if !reflect.DeepEqual(calledArgs, want) {
		t.Fatalf("calledArgs = %v, want %v", calledArgs, want)
	}

	// All invalid entries returns 400
	reqBad := httptest.NewRequest(http.MethodPost, "/api/accounts/register", strings.NewReader(`{"entries":[{"email":"invalid"}]}`))
	recBad := httptest.NewRecorder()
	mux.ServeHTTP(recBad, reqBad)
	if recBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 when all entries fail validation, got %d", recBad.Code)
	}
}

func TestAccountsTTLCacheAndPortableZipBackup(t *testing.T) {
	root := t.TempDir()
	dataDir := filepath.Join(root, "data")
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "anti.portable"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "cloud_accounts.db"), []byte("sqlite-bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, ".mk"), []byte("secret-master-key"), 0o600); err != nil {
		t.Fatal(err)
	}

	doneCh := make(chan struct{}, 2)
	app := &App{
		portableRootOverride: root,
		jobs:                 make(map[string]*Job),
		liveSyncTTL:          60 * time.Second,
		runSimpleAntiFn: func(ctx context.Context, args ...string) (string, error) {
			for _, a := range args {
				if a == "--live" {
					select {
					case doneCh <- struct{}{}:
					default:
					}
					break
				}
			}
			return `[{"id":"1","email":"fast@example.com","logged_in":true,"auth_state":"logged_in"}]`, nil
		},
	}
	app.refreshPortableState()

	mux := http.NewServeMux()
	app.registerRoutes(mux)

	// 1. Default GET /api/accounts serves fast non-live SQLite response immediately & triggers background sync.
	reqFast := httptest.NewRequest(http.MethodGet, "/api/accounts", nil)
	recFast := httptest.NewRecorder()
	mux.ServeHTTP(recFast, reqFast)
	if recFast.Code != http.StatusOK {
		t.Fatalf("GET /api/accounts status=%d body=%s", recFast.Code, recFast.Body.String())
	}
	var respFast AccountsResponse
	if err := json.Unmarshal(recFast.Body.Bytes(), &respFast); err != nil {
		t.Fatal(err)
	}
	if !respFast.Cached || len(respFast.Accounts) != 1 || respFast.Accounts[0].Email != "fast@example.com" {
		t.Fatalf("unexpected fast cached response: %+v", respFast)
	}
	select {
	case <-doneCh:
	case <-time.After(2 * time.Second):
		t.Fatal("expected background live sync to run")
	}

	// 2. Forced ?live=1 runs synchronous live sync and sets Cached=false.
	reqLive := httptest.NewRequest(http.MethodGet, "/api/accounts?live=1", nil)
	recLive := httptest.NewRecorder()
	mux.ServeHTTP(recLive, reqLive)
	if recLive.Code != http.StatusOK {
		t.Fatalf("GET /api/accounts?live=1 status=%d", recLive.Code)
	}
	var respLive AccountsResponse
	_ = json.Unmarshal(recLive.Body.Bytes(), &respLive)
	if respLive.Cached || respLive.LiveSyncedAt == "" {
		t.Fatalf("expected Cached=false and LiveSyncedAt populated, got %+v", respLive)
	}

	// 3. POST /api/backup/portable-zip returns valid zip archive containing .db, .mk, and BACKUP_README.txt.
	reqZip := httptest.NewRequest(http.MethodPost, "/api/backup/portable-zip", nil)
	recZip := httptest.NewRecorder()
	mux.ServeHTTP(recZip, reqZip)
	if recZip.Code != http.StatusOK {
		t.Fatalf("POST /api/backup/portable-zip status=%d body=%s", recZip.Code, recZip.Body.String())
	}
	if ct := recZip.Header().Get("Content-Type"); ct != "application/zip" {
		t.Fatalf("unexpected Content-Type: %q", ct)
	}
	zr, err := zip.NewReader(bytes.NewReader(recZip.Body.Bytes()), int64(recZip.Body.Len()))
	if err != nil {
		t.Fatalf("open returned zip: %v", err)
	}
	names := map[string]bool{}
	for _, f := range zr.File {
		names[f.Name] = true
	}
	for _, required := range []string{"data/cloud_accounts.db", "data/.mk", "BACKUP_README.txt"} {
		if !names[required] {
			t.Fatalf("expected %q in portable zip archive, got %v", required, names)
		}
	}
}

func TestDeviceStatusAndInfoEndpoints(t *testing.T) {
	root := t.TempDir()
	wantStatus := device.Status{
		AgyInstalled:       true,
		AgyPath:            `C:\Users\Test\AppData\Local\agy\bin\agy.exe`,
		CLIAuthenticated:   false,
		CredStorePresent:   false,
		DeviceStatePresent: false,
		Verified:           false,
		NeedsVerification:  true,
		Reason:             "Bu cihazda Antigravity CLI oturumu doğrulanmamış (ilk kez giriş ve tarayıcı onayı gerekli)",
	}
	app := &App{
		portableRootOverride: root,
		jobs:                 make(map[string]*Job),
		deviceCheckFn: func(context.Context) device.Status {
			return wantStatus
		},
	}
	app.refreshPortableState()

	mux := http.NewServeMux()
	app.registerRoutes(mux)

	// 1. GET /api/device-status returns unverified status.
	reqDev := httptest.NewRequest(http.MethodGet, "/api/device-status", nil)
	recDev := httptest.NewRecorder()
	mux.ServeHTTP(recDev, reqDev)
	if recDev.Code != http.StatusOK {
		t.Fatalf("GET /api/device-status code=%d body=%s", recDev.Code, recDev.Body.String())
	}
	var gotDev device.Status
	if err := json.Unmarshal(recDev.Body.Bytes(), &gotDev); err != nil {
		t.Fatal(err)
	}
	if !gotDev.NeedsVerification || gotDev.Verified || gotDev.Reason != wantStatus.Reason {
		t.Fatalf("unexpected /api/device-status payload: %+v", gotDev)
	}

	// 2. Flip hook -> GET /api/info embeds Verified=true inside device_verification.
	wantStatus = device.Status{
		AgyInstalled:       true,
		AgyPath:            wantStatus.AgyPath,
		CLIAuthenticated:   true,
		CredStorePresent:   true,
		DeviceStatePresent: true,
		Verified:           true,
		NeedsVerification:  false,
	}
	reqInfo := httptest.NewRequest(http.MethodGet, "/api/info", nil)
	recInfo := httptest.NewRecorder()
	mux.ServeHTTP(recInfo, reqInfo)
	if recInfo.Code != http.StatusOK {
		t.Fatalf("GET /api/info code=%d body=%s", recInfo.Code, recInfo.Body.String())
	}
	var gotInfo InfoResponse
	if err := json.Unmarshal(recInfo.Body.Bytes(), &gotInfo); err != nil {
		t.Fatal(err)
	}
	if !gotInfo.DeviceVerification.Verified || gotInfo.DeviceVerification.NeedsVerification {
		t.Fatalf("unexpected /api/info device_verification: %+v", gotInfo.DeviceVerification)
	}
}

func TestLifecycleAutoShutdownAndReloadGrace(t *testing.T) {
	// 1. Disconnecting last client triggers shutdownFn after grace period.
	shutCh := make(chan struct{}, 1)
	app := NewApp(AppConfig{
		PortableRoot:             t.TempDir(),
		AutoShutdownOnDisconnect: true,
		DisconnectGrace:          60 * time.Millisecond,
		ShutdownFn: func() {
			select {
			case shutCh <- struct{}{}:
			default:
			}
		},
	})
	mux := http.NewServeMux()
	app.registerRoutes(mux)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	// Connect and disconnect (simulate window close).
	ctx1, cancel1 := context.WithCancel(context.Background())
	req1, _ := http.NewRequestWithContext(ctx1, http.MethodGet, srv.URL+"/api/lifecycle", nil)
	resp1, err := http.DefaultClient.Do(req1)
	if err != nil {
		t.Fatal(err)
	}
	cancel1()
	_ = resp1.Body.Close()

	select {
	case <-shutCh:
	case <-time.After(2 * time.Second):
		t.Fatal("expected auto-shutdown after last lifecycle client disconnected")
	}

	// 2. Reconnecting within grace period (F5 reload) cancels shutdown.
	shutCh2 := make(chan struct{}, 1)
	app2 := NewApp(AppConfig{
		PortableRoot:             t.TempDir(),
		AutoShutdownOnDisconnect: true,
		DisconnectGrace:          250 * time.Millisecond,
		ShutdownFn: func() {
			select {
			case shutCh2 <- struct{}{}:
			default:
			}
		},
	})
	mux2 := http.NewServeMux()
	app2.registerRoutes(mux2)
	srv2 := httptest.NewServer(mux2)
	defer srv2.Close()

	ctxA, cancelA := context.WithCancel(context.Background())
	reqA, _ := http.NewRequestWithContext(ctxA, http.MethodGet, srv2.URL+"/api/lifecycle", nil)
	respA, err := http.DefaultClient.Do(reqA)
	if err != nil {
		t.Fatal(err)
	}
	cancelA()
	_ = respA.Body.Close()

	time.Sleep(40 * time.Millisecond)
	ctxB, cancelB := context.WithCancel(context.Background())
	defer cancelB()
	reqB, _ := http.NewRequestWithContext(ctxB, http.MethodGet, srv2.URL+"/api/lifecycle", nil)
	respB, err := http.DefaultClient.Do(reqB)
	if err != nil {
		t.Fatal(err)
	}
	defer respB.Body.Close()

	select {
	case <-shutCh2:
		t.Fatal("did not expect auto-shutdown when client reconnected within grace period")
	case <-time.After(350 * time.Millisecond):
	}
}

func TestOpenURLEndpointAllowlistAndAccountChooser(t *testing.T) {
	var opened []string
	app := &App{
		portableRootOverride: t.TempDir(),
		jobs:                 make(map[string]*Job),
		openBrowserFn: func(u string) error {
			opened = append(opened, u)
			return nil
		},
	}
	mux := http.NewServeMux()
	app.registerRoutes(mux)

	// 1. Disallowed host/scheme must be rejected.
	badReq := httptest.NewRequest(http.MethodPost, "/api/open-url", strings.NewReader(`{"url":"https://evil.example.com/phish"}`))
	badRec := httptest.NewRecorder()
	mux.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for disallowed host, got %d (%s)", badRec.Code, badRec.Body.String())
	}

	httpReq := httptest.NewRequest(http.MethodPost, "/api/open-url", strings.NewReader(`{"url":"http://one.google.com"}`))
	httpRec := httptest.NewRecorder()
	mux.ServeHTTP(httpRec, httpReq)
	if httpRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for non-HTTPS URL, got %d", httpRec.Code)
	}

	// 2. Allowed Google URL with account_chooser wraps with AccountChooser.
	okReq := httptest.NewRequest(
		http.MethodPost,
		"/api/open-url",
		strings.NewReader(`{"url":"https://one.google.com/?utm=anti","email":"user@example.com","account_chooser":true}`),
	)
	okRec := httptest.NewRecorder()
	mux.ServeHTTP(okRec, okReq)
	if okRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for allowed Google URL, got %d (%s)", okRec.Code, okRec.Body.String())
	}
	if len(opened) != 1 || !strings.Contains(opened[0], "AccountChooser") || !strings.Contains(opened[0], "Email=user%40example.com") {
		t.Fatalf("unexpected opened URL: %v", opened)
	}

	// 3. GET /api/browsers and POST /api/open-url with browser + profile_dir.
	var gotOpts browser.OpenOptions
	var gotURL string
	app2 := &App{
		portableRootOverride: t.TempDir(),
		jobs:                 make(map[string]*Job),
		listBrowsersFn: func() []browser.BrowserInfo {
			return []browser.BrowserInfo{{
				ID: "chrome", Name: "Google Chrome", SupportsProfile: true,
				Profiles: []browser.ProfileInfo{{BrowserID: "chrome", ProfileDir: "Profile 4", DisplayName: "Muro", Email: "muro@example.com"}},
			}}
		},
		openBrowserWithOptsFn: func(u string, opts browser.OpenOptions) error {
			gotURL = u
			gotOpts = opts
			return nil
		},
	}
	mux2 := http.NewServeMux()
	app2.registerRoutes(mux2)

	brReq := httptest.NewRequest(http.MethodGet, "/api/browsers", nil)
	brRec := httptest.NewRecorder()
	mux2.ServeHTTP(brRec, brReq)
	if brRec.Code != http.StatusOK || !strings.Contains(brRec.Body.String(), "muro@example.com") {
		t.Fatalf("GET /api/browsers failed: code=%d body=%s", brRec.Code, brRec.Body.String())
	}

	profReq := httptest.NewRequest(
		http.MethodPost,
		"/api/open-url",
		strings.NewReader(`{"url":"https://mail.google.com/","browser":"chrome","profile_dir":"Profile 4","auto_match_email":"muro@example.com"}`),
	)
	profRec := httptest.NewRecorder()
	mux2.ServeHTTP(profRec, profReq)
	if profRec.Code != http.StatusOK {
		t.Fatalf("POST /api/open-url with profile failed: code=%d body=%s", profRec.Code, profRec.Body.String())
	}
	if gotURL != "https://mail.google.com/" || gotOpts.Browser != "chrome" || gotOpts.ProfileDir != "Profile 4" {
		t.Fatalf("unexpected open-url dispatch: url=%q opts=%+v", gotURL, gotOpts)
	}
}

func TestAutoShutdownSkippedWhileProxyRunning(t *testing.T) {
	shutCh := make(chan struct{}, 1)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	freePort := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()

	app := NewApp(AppConfig{
		PortableRoot:             t.TempDir(),
		AutoShutdownOnDisconnect: true,
		DisconnectGrace:          50 * time.Millisecond,
		ShutdownFn: func() {
			select {
			case shutCh <- struct{}{}:
			default:
			}
		},
	})
	if err := app.proxyMgr.Start("127.0.0.1", freePort, false); err != nil {
		t.Fatalf("start ephemeral proxy: %v", err)
	}
	defer func() { _ = app.proxyMgr.Stop(context.Background()) }()
	mux := http.NewServeMux()
	app.registerRoutes(mux)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/api/lifecycle", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	_ = resp.Body.Close()

	select {
	case <-shutCh:
		t.Fatal("expected auto-shutdown to be skipped while proxy is running")
	case <-time.After(200 * time.Millisecond):
	}
}
