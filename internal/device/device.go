package device

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ala2524/anti/internal/browser"
	"github.com/ala2524/anti/internal/credstore"
	"github.com/ala2524/anti/internal/db"
	"github.com/ala2524/anti/internal/process"
)

const deviceVerifiedSettingPrefix = "device_verified."

// Status summarizes whether this machine has completed first-time Antigravity CLI verification.
type Status struct {
	AgyInstalled       bool   `json:"agy_installed"`
	AgyPath            string `json:"agy_path,omitempty"`
	CLIAuthenticated   bool   `json:"cli_authenticated"`
	CredStorePresent   bool   `json:"cred_store_present"`
	DeviceStatePresent bool   `json:"device_state_present"`
	MachineMarker      bool   `json:"machine_marker"`
	Verified           bool   `json:"verified"`
	NeedsVerification  bool   `json:"needs_verification"`
	Reason             string `json:"reason,omitempty"`
	Detail             string `json:"detail,omitempty"`
}

var (
	findAgyFn            = process.FindAgyExecutable
	credStatusFn         = credstore.Status
	checkAgyLoginStatusFn = runAgyLoginStatus
	hasDeviceStateFn     = hasAntigravityDeviceState
	getSettingFn         = db.GetSetting
	setSettingFn         = db.SetSetting
	runAgyLoginFn        = runAgyLoginInteractive
	openVerifyURLFn      = browser.OpenURLWithTarget
	machineFingerprintFn = MachineFingerprint
)

// VerifyOptions customizes browser/profile targeting during `agy login` device verification.
type VerifyOptions struct {
	Browser        string
	ProfileDir     string
	AutoMatchEmail string
	Incognito      bool
	NoBrowser      bool
}

// MachineFingerprint returns a stable machine-scoped digest (hostname + home dir)
// so copied portable DB files never falsely mark another computer as verified.
func MachineFingerprint() string {
	host, _ := os.Hostname()
	home, _ := os.UserHomeDir()
	h := strings.ToLower(strings.TrimSpace(host))
	d := ""
	if strings.TrimSpace(home) != "" {
		d = filepath.Clean(strings.TrimSpace(home))
	}
	if h == "" && d == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(h + "|" + d))
	return hex.EncodeToString(sum[:8])
}

func hasAntigravityDeviceState() bool {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return false
	}
	base := filepath.Join(home, ".gemini", "antigravity")
	for _, name := range []string{"installation_id", "antigravity_state.pbtxt"} {
		st, statErr := os.Stat(filepath.Join(base, name))
		if statErr == nil && !st.IsDir() && st.Size() > 0 {
			return true
		}
	}
	return false
}

func runAgyLoginStatus(ctx context.Context, agyPath string) (bool, string) {
	if strings.TrimSpace(agyPath) == "" {
		return false, "agy executable missing"
	}
	if ctx == nil {
		ctx = context.Background()
	}
	runCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	cmd := exec.CommandContext(runCtx, agyPath, "login", "--status")
	configureHiddenCmd(cmd)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	detail := strings.TrimSpace(out.String())
	if err != nil {
		if detail == "" {
			detail = err.Error()
		}
		return false, detail
	}
	return true, detail
}

func runAgyLoginInteractive(ctx context.Context, agyPath string, stdout, stderr io.Writer, stdin io.Reader) error {
	cmd := exec.CommandContext(ctx, agyPath, "login")
	configureHiddenCmd(cmd)
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	cmd.Stdin = stdin
	return cmd.Run()
}

type urlInterceptWriter struct {
	dest   io.Writer
	buf    string
	opened bool
	onURL  func(string)
}

func isAllowedDeviceAuthURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || !strings.EqualFold(u.Scheme, "https") {
		return false
	}
	h := strings.ToLower(strings.TrimSpace(u.Hostname()))
	return h == "accounts.google.com" || h == "antigravity.google" || strings.HasSuffix(h, ".google.com")
}

func (w *urlInterceptWriter) Write(p []byte) (int, error) {
	if !w.opened && w.onURL != nil {
		w.buf += string(p)
		for _, tok := range strings.Fields(w.buf) {
			trimmed := strings.Trim(tok, ".,;:)\"]'<>")
			if isAllowedDeviceAuthURL(trimmed) {
				if _, err := browser.ValidateHTTPURL(trimmed); err == nil {
					w.opened = true
					w.onURL(trimmed)
					break
				}
			}
		}
		if len(w.buf) > 8192 {
			w.buf = w.buf[len(w.buf)-2048:]
		}
	}
	if w.dest != nil {
		return w.dest.Write(p)
	}
	return len(p), nil
}

// Check evaluates all local Antigravity device verification signals without network/API bursts.
func Check(ctx context.Context) Status {
	st := Status{}
	agyPath := strings.TrimSpace(findAgyFn())
	if agyPath == "" {
		st.Verified = false
		st.NeedsVerification = true
		st.Reason = "Antigravity CLI (agy) bu bilgisayarda kurulu değil"
		return st
	}
	st.AgyInstalled = true
	st.AgyPath = agyPath

	credPresent, credDetail := credStatusFn()
	st.CredStorePresent = credPresent

	cliAuth, cliDetail := checkAgyLoginStatusFn(ctx, agyPath)
	st.CLIAuthenticated = cliAuth

	st.DeviceStatePresent = hasDeviceStateFn()

	if fp := strings.TrimSpace(machineFingerprintFn()); fp != "" {
		if val, ok := getSettingFn(deviceVerifiedSettingPrefix + fp); ok && strings.TrimSpace(val) != "" {
			st.MachineMarker = true
		}
	}

	st.Verified = st.CLIAuthenticated && st.CredStorePresent && (st.DeviceStatePresent || st.MachineMarker)
	st.NeedsVerification = !st.Verified

	switch {
	case !st.CLIAuthenticated:
		st.Reason = "Bu cihazda Antigravity CLI oturumu doğrulanmamış (ilk kez giriş ve tarayıcı onayı gerekli)"
	case !st.CredStorePresent:
		st.Reason = "CLI kimlik deposu (gemini:antigravity) bulunamadı (tarayıcıdan agy login gerekli)"
	case !st.DeviceStatePresent && !st.MachineMarker:
		st.Reason = "Antigravity yerel cihaz kurulum kaydı (~/.gemini/antigravity) bulunamadı (tarayıcıdan ilk onay gerekli)"
	}

	var details []string
	if strings.TrimSpace(cliDetail) != "" {
		details = append(details, cliDetail)
	}
	if strings.TrimSpace(credDetail) != "" {
		details = append(details, "credstore: "+credDetail)
	}
	st.Detail = strings.Join(details, " | ")
	return st
}

// MarkVerified records a machine-scoped verification timestamp in the settings table.
func MarkVerified() error {
	fp := strings.TrimSpace(machineFingerprintFn())
	if fp == "" {
		return nil
	}
	return setSettingFn(deviceVerifiedSettingPrefix+fp, time.Now().UTC().Format(time.RFC3339))
}

// RunInteractiveVerification launches `agy login` to complete first-time browser authentication
// and device approval, verifies CLI auth afterward, and stores the machine marker.
func RunInteractiveVerification(ctx context.Context, stdout, stderr io.Writer, stdin io.Reader) error {
	return RunInteractiveVerificationWithOptions(ctx, VerifyOptions{}, stdout, stderr, stdin)
}

// RunInteractiveVerificationWithOptions runs `agy login` and, when browser/profile/incognito
// options are provided, intercepts the printed Google sign-in URL and opens it in the chosen browser profile.
func RunInteractiveVerificationWithOptions(ctx context.Context, opts VerifyOptions, stdout, stderr io.Writer, stdin io.Reader) error {
	agyPath := strings.TrimSpace(findAgyFn())
	if agyPath == "" {
		return fmt.Errorf("Antigravity CLI (agy) executable not found")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	runCtx := ctx
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		runCtx, cancel = context.WithTimeout(ctx, 5*time.Minute)
		defer cancel()
	}

	outW := stdout
	errW := stderr
	wantCustomOpen := strings.TrimSpace(opts.Browser) != "" ||
		strings.TrimSpace(opts.ProfileDir) != "" ||
		strings.TrimSpace(opts.AutoMatchEmail) != "" ||
		opts.Incognito
	if wantCustomOpen {
		var triggerOnce sync.Once
		trigger := func(u string) {
			triggerOnce.Do(func() {
				_ = openVerifyURLFn(u, browser.OpenOptions{
					Browser:        opts.Browser,
					ProfileDir:     opts.ProfileDir,
					AutoMatchEmail: opts.AutoMatchEmail,
					Incognito:      opts.Incognito,
				})
			})
		}
		outW = &urlInterceptWriter{dest: stdout, onURL: trigger}
		errW = &urlInterceptWriter{dest: stderr, onURL: trigger}
	}

	var loginErr error
	if opts.NoBrowser {
		cmd := exec.CommandContext(runCtx, agyPath, "login", "--no-browser")
		configureHiddenCmd(cmd)
		cmd.Stdout = outW
		cmd.Stderr = errW
		cmd.Stdin = stdin
		loginErr = cmd.Run()
	} else {
		loginErr = runAgyLoginFn(runCtx, agyPath, outW, errW, stdin)
	}
	if loginErr != nil {
		return fmt.Errorf("agy login failed: %w", loginErr)
	}

	cliAuth, detail := checkAgyLoginStatusFn(ctx, agyPath)
	credPresent, credDetail := credStatusFn()
	if !cliAuth || !credPresent {
		reason := detail
		if reason == "" {
			reason = credDetail
		}
		if reason == "" {
			reason = "missing CLI auth or credential store entry after browser login"
		}
		return fmt.Errorf("browser device verification did not complete (%s)", reason)
	}

	_ = MarkVerified()
	return nil
}
