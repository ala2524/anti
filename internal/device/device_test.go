package device

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ala2524/anti/internal/browser"
)

func saveAndRestoreHooks(t *testing.T) {
	t.Helper()
	origFind := findAgyFn
	origCred := credStatusFn
	origCLI := checkAgyLoginStatusFn
	origDev := hasDeviceStateFn
	origGet := getSettingFn
	origSet := setSettingFn
	origRun := runAgyLoginFn
	origFP := machineFingerprintFn
	origOpen := openVerifyURLFn

	t.Cleanup(func() {
		findAgyFn = origFind
		credStatusFn = origCred
		checkAgyLoginStatusFn = origCLI
		hasDeviceStateFn = origDev
		getSettingFn = origGet
		setSettingFn = origSet
		runAgyLoginFn = origRun
		machineFingerprintFn = origFP
		openVerifyURLFn = origOpen
	})
}

func TestMachineFingerprintStabilityAndFormat(t *testing.T) {
	fp1 := MachineFingerprint()
	fp2 := MachineFingerprint()
	if fp1 != fp2 {
		t.Fatalf("expected stable fingerprint, got %q != %q", fp1, fp2)
	}
	if len(fp1) != 16 {
		t.Fatalf("expected 16 hex chars, got %d (%q)", len(fp1), fp1)
	}
}

func TestCheckAllCombinations(t *testing.T) {
	saveAndRestoreHooks(t)

	// 1. agy missing -> NeedsVerification
	findAgyFn = func() string { return "" }
	st := Check(context.Background())
	if st.AgyInstalled || st.Verified || !st.NeedsVerification {
		t.Fatalf("expected missing agy to need verification, got %+v", st)
	}

	// 2. agy present, CLI not authenticated -> NeedsVerification
	findAgyFn = func() string { return "/usr/local/bin/agy" }
	credStatusFn = func() (bool, string) { return true, "user@example.com" }
	checkAgyLoginStatusFn = func(context.Context, string) (bool, string) { return false, "Not signed in" }
	hasDeviceStateFn = func() bool { return true }
	machineFingerprintFn = func() string { return "abcd1234abcd1234" }
	getSettingFn = func(string) (string, bool) { return "", false }

	st = Check(context.Background())
	if !st.AgyInstalled || st.CLIAuthenticated || st.Verified || !st.NeedsVerification {
		t.Fatalf("expected unauthenticated CLI to need verification, got %+v", st)
	}

	// 3. CLI auth true, credstore missing -> NeedsVerification
	credStatusFn = func() (bool, string) { return false, "not found" }
	checkAgyLoginStatusFn = func(context.Context, string) (bool, string) { return true, "Signed in" }
	st = Check(context.Background())
	if st.Verified || !st.NeedsVerification || !strings.Contains(st.Reason, "kimlik deposu") {
		t.Fatalf("expected missing credstore to need verification, got %+v", st)
	}

	// 4. CLI auth + credstore ok, neither device state nor machine marker (copied portable DB on new PC) -> NeedsVerification
	credStatusFn = func() (bool, string) { return true, "present" }
	hasDeviceStateFn = func() bool { return false }
	getSettingFn = func(string) (string, bool) { return "", false }
	st = Check(context.Background())
	if st.Verified || !st.NeedsVerification || !strings.Contains(st.Reason, "kurulum kaydı") {
		t.Fatalf("expected fresh PC without device state or machine marker to need verification, got %+v", st)
	}

	// 5. Device state present -> Verified
	hasDeviceStateFn = func() bool { return true }
	st = Check(context.Background())
	if !st.Verified || st.NeedsVerification || st.Reason != "" {
		t.Fatalf("expected device state to verify, got %+v", st)
	}

	// 6. No device state file, but machine marker present -> Verified
	hasDeviceStateFn = func() bool { return false }
	getSettingFn = func(k string) (string, bool) {
		return "2026-12-10T12:00:00Z", k == deviceVerifiedSettingPrefix+"abcd1234abcd1234"
	}
	st = Check(context.Background())
	if !st.Verified || st.NeedsVerification || !st.MachineMarker {
		t.Fatalf("expected machine marker to verify, got %+v", st)
	}
}

func TestRunInteractiveVerification(t *testing.T) {
	saveAndRestoreHooks(t)

	// Failure when agy missing.
	findAgyFn = func() string { return "" }
	if err := RunInteractiveVerification(context.Background(), io.Discard, io.Discard, nil); err == nil {
		t.Fatal("expected error when agy binary missing")
	}

	// Failure when `agy login` errors.
	findAgyFn = func() string { return "C:\\agy\\agy.exe" }
	runAgyLoginFn = func(context.Context, string, io.Writer, io.Writer, io.Reader) error {
		return errors.New("cancelled by user")
	}
	if err := RunInteractiveVerification(context.Background(), io.Discard, io.Discard, nil); err == nil {
		t.Fatal("expected error when agy login fails")
	}

	// Failure when `agy login` exits 0 but status still unauthenticated.
	runAgyLoginFn = func(context.Context, string, io.Writer, io.Writer, io.Reader) error { return nil }
	checkAgyLoginStatusFn = func(context.Context, string) (bool, string) { return false, "Not signed in" }
	credStatusFn = func() (bool, string) { return false, "not found" }
	if err := RunInteractiveVerification(context.Background(), io.Discard, io.Discard, nil); err == nil {
		t.Fatal("expected verification error when status remains unauthenticated")
	}

	// Success marks machine fingerprint in DB settings.
	var storedKey, storedVal string
	machineFingerprintFn = func() string { return "feedface12345678" }
	setSettingFn = func(k, v string) error {
		storedKey, storedVal = k, v
		return nil
	}
	checkAgyLoginStatusFn = func(context.Context, string) (bool, string) { return true, "Signed in" }
	credStatusFn = func() (bool, string) { return true, "ok" }
	var out bytes.Buffer
	runAgyLoginFn = func(_ context.Context, agyPath string, stdout, _ io.Writer, _ io.Reader) error {
		_, _ = io.WriteString(stdout, "Opening browser for "+agyPath+"\n")
		return nil
	}
	if err := RunInteractiveVerification(context.Background(), &out, &out, nil); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(out.String(), "Opening browser") {
		t.Fatalf("expected stdout from agy login, got %q", out.String())
	}
	if storedKey != deviceVerifiedSettingPrefix+"feedface12345678" || storedVal == "" {
		t.Fatalf("expected machine marker saved, got key=%q val=%q", storedKey, storedVal)
	}
}

func TestHasAntigravityDeviceStateWithTempHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	if hasAntigravityDeviceState() {
		t.Fatal("expected false before device state file exists")
	}
	dir := filepath.Join(home, ".gemini", "antigravity")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "installation_id"), []byte("12345678-1234-1234-1234-123456789abc"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !hasAntigravityDeviceState() {
		t.Fatal("expected true when installation_id exists")
	}
}

func TestRunInteractiveVerificationWithOptionsInterceptsURL(t *testing.T) {
	saveAndRestoreHooks(t)

	findAgyFn = func() string { return "C:\\agy\\agy.exe" }
	checkAgyLoginStatusFn = func(context.Context, string) (bool, string) { return true, "Signed in" }
	credStatusFn = func() (bool, string) { return true, "ok" }
	machineFingerprintFn = func() string { return "abcd000011112222" }
	setSettingFn = func(string, string) error { return nil }

	var openedURL string
	var openedTarget browser.OpenOptions
	openVerifyURLFn = func(u string, tgt browser.OpenOptions) error {
		openedURL = u
		openedTarget = tgt
		return nil
	}

	runAgyLoginFn = func(_ context.Context, _ string, stdout, _ io.Writer, _ io.Reader) error {
		_, _ = io.WriteString(stdout, "Please open this URL in your browser:\nhttps://accounts.google.com/o/oauth2/v2/auth?client_id=abc&state=xyz\nWaiting...\n")
		return nil
	}

	var out bytes.Buffer
	opts := VerifyOptions{
		Browser:        "chrome",
		ProfileDir:     "Profile 28",
		AutoMatchEmail: "muro@example.com",
		Incognito:      true,
	}
	if err := RunInteractiveVerificationWithOptions(context.Background(), opts, &out, &out, nil); err != nil {
		t.Fatalf("RunInteractiveVerificationWithOptions failed: %v", err)
	}
	if openedURL != "https://accounts.google.com/o/oauth2/v2/auth?client_id=abc&state=xyz" {
		t.Fatalf("expected intercepted OAuth URL, got %q", openedURL)
	}
	if openedTarget.Browser != "chrome" || openedTarget.ProfileDir != "Profile 28" || openedTarget.AutoMatchEmail != "muro@example.com" || !openedTarget.Incognito {
		t.Fatalf("unexpected browser.OpenTarget: %+v", openedTarget)
	}
}
