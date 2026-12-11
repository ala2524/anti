package cmd

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/ala2524/anti/internal/api"
	"github.com/ala2524/anti/internal/db"
	"github.com/ala2524/anti/internal/device"
	"github.com/ala2524/anti/internal/process"
	"github.com/ala2524/anti/internal/target"
)

func TestVerifyAccountCommandAndSwitchWarning(t *testing.T) {
	isolateStoreEnv(t)

	origEligFn := validateEligibilityFn
	origEligURLFn := validateEligibilityWithURLFn
	origOpenURLFn := openBrowserURLFn
	origSwitchOne := switchOneFn
	origGetIDE := getIDEStatusFn
	t.Cleanup(func() {
		validateEligibilityFn = origEligFn
		validateEligibilityWithURLFn = origEligURLFn
		openBrowserURLFn = origOpenURLFn
		switchOneFn = origSwitchOne
		getIDEStatusFn = origGetIDE
	})

	tok := &db.Token{
		AccessToken:     "tok-1",
		RefreshToken:    "ref-1",
		ExpiryTimestamp: time.Now().Add(time.Hour).Unix(),
	}
	if err := db.UpsertAccount("verify@example.com", "Verify", "", tok, nil); err != nil {
		t.Fatal(err)
	}

	rawValURL := "https://accounts.google.com/signin/continue?sarp=1&token=xyz"
	validateEligibilityFn = nil
	validateEligibilityWithURLFn = func(a *db.Account) (string, string, string, error) {
		return "validation_required", "Hesap için Google / Antigravity tarayıcı doğrulaması gerekiyor", rawValURL, nil
	}

	var openedURL string
	openBrowserURLFn = func(u string) error {
		openedURL = u
		return nil
	}

	out, _, err := executeRootWithOutput(t, "", "verify-account", "verify@example.com")
	if err != nil {
		t.Fatalf("verify-account failed: %v (out=%q)", err, out)
	}
	if !strings.Contains(openedURL, "AccountChooser") || !strings.Contains(openedURL, "Email=verify%40example.com") {
		t.Fatalf("expected AccountChooser targeted URL to open, got %q", openedURL)
	}

	// Verify DB persisted validation_required and ValidationURL
	reloaded, err := db.FindAccount("verify@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Status != "validation_required" || reloaded.ValidationURL != rawValURL {
		t.Fatalf("unexpected DB state: status=%q url=%q", reloaded.Status, reloaded.ValidationURL)
	}

	// Switch warns with verify-account hint when validation_required.
	getIDEStatusFn = func() process.IDEAppStatus {
		return process.IDEAppStatus{Running: false}
	}
	switchOneFn = func(acc *db.Account, tgt target.Target) error {
		return nil
	}
	var swOut, swErr bytes.Buffer
	err = switchAccountToTargetEx(context.Background(), &swOut, &swErr, strings.NewReader(""), reloaded, target.Agy, true, true, false)
	if err != nil {
		t.Fatalf("switchAccountToTargetEx failed: %v", err)
	}
	if !strings.Contains(swOut.String(), "anti verify-account verify@example.com") {
		t.Fatalf("expected verify-account hint in switch output, got: %s", swOut.String())
	}

	// Once resolved, verify-account restores active status and skips opening browser.
	openedURL = ""
	validateEligibilityWithURLFn = func(a *db.Account) (string, string, string, error) {
		return "active", "", "", nil
	}
	out2, _, err2 := executeRootWithOutput(t, "", "verify-account", "verify@example.com")
	if err2 != nil {
		t.Fatalf("verify-account active failed: %v (out=%q)", err2, out2)
	}
	if openedURL != "" {
		t.Fatalf("did not expect browser open when account already active, got %q", openedURL)
	}
	recovered, _ := db.FindAccount("verify@example.com")
	if recovered.Status != "active" || recovered.ValidationURL != "" {
		t.Fatalf("expected active & cleared ValidationURL, got status=%q url=%q", recovered.Status, recovered.ValidationURL)
	}
}

func TestVerifyDeviceOpenIDEGuard(t *testing.T) {
	isolateStoreEnv(t)

	origCheck := deviceCheckFn
	origVerify := deviceVerifyFn
	origRead := deviceReadCredFn
	origGetIDE := getIDEStatusFn
	origKill := killIDEFn
	origStart := startIDEFn
	t.Cleanup(func() {
		deviceCheckFn = origCheck
		deviceVerifyFn = origVerify
		deviceReadCredFn = origRead
		getIDEStatusFn = origGetIDE
		killIDEFn = origKill
		startIDEFn = origStart
	})

	deviceCheckFn = func(context.Context) device.Status {
		return device.Status{
			AgyInstalled:      true,
			AgyPath:           "agy.exe",
			Verified:          false,
			NeedsVerification: true,
			Reason:            "CLI oturumu doğrulanmamış",
		}
	}
	deviceReadCredFn = func() (*db.Token, error) { return nil, nil }
	getIDEStatusFn = func() process.IDEAppStatus {
		return process.IDEAppStatus{Running: true, ProcessCount: 1, Available: true}
	}

	// 1. Without --restart-ide -> warns without killing IDE.
	var order []string
	killIDEFn = func() error { order = append(order, "kill"); return nil }
	startIDEFn = func() error { order = append(order, "start"); return nil }
	deviceVerifyFn = func(context.Context, io.Writer, io.Writer, io.Reader) error {
		order = append(order, "verify")
		return nil
	}

	outWarn, _, err := executeRootWithOutput(t, "", "verify-device")
	if err != nil {
		t.Fatalf("verify-device warn mode failed: %v", err)
	}
	if strings.Join(order, ",") != "verify" {
		t.Fatalf("unexpected call order without --restart-ide: %v", order)
	}
	if !strings.Contains(outWarn, "--restart-ide") {
		t.Fatalf("expected --restart-ide warning, got: %s", outWarn)
	}

	// 2. With --restart-ide -> closes IDE -> verifies -> reopens IDE.
	order = nil
	outRestart, _, err2 := executeRootWithOutput(t, "", "verify-device", "--restart-ide")
	if err2 != nil {
		t.Fatalf("verify-device --restart-ide failed: %v", err2)
	}
	if got := strings.Join(order, ","); got != "kill,verify,start" {
		t.Fatalf("call order = %q, want kill,verify,start (out=%s)", got, outRestart)
	}
}

func TestLoginIncognitoFlag(t *testing.T) {
	isolateStoreEnv(t)

	origOptsFn := loginAndSaveWithOptionsFn
	origHintFn := loginAndSaveWithHintFn
	t.Cleanup(func() {
		loginAndSaveWithOptionsFn = origOptsFn
		loginAndSaveWithHintFn = origHintFn
		loginEmailHint = ""
		loginTierTag = ""
		loginIncognito = false
		for _, name := range []string{"email", "tier", "incognito"} {
			if f := loginCmd.Flags().Lookup(name); f != nil {
				f.Changed = false
				if name == "incognito" {
					_ = f.Value.Set("false")
				} else {
					_ = f.Value.Set("")
				}
			}
		}
	})

	var gotOpts api.LoginOptions
	loginAndSaveWithOptionsFn = func(opts api.LoginOptions, onURL func(string)) (*db.Account, error) {
		gotOpts = opts
		return &db.Account{Email: opts.LoginHint}, nil
	}

	out, _, err := executeRootWithOutput(t, "", "login", "muro@example.com", "--incognito")
	if err != nil {
		t.Fatalf("login --incognito failed: %v (out=%q)", err, out)
	}
	if !gotOpts.Incognito || gotOpts.LoginHint != "muro@example.com" {
		t.Fatalf("unexpected LoginOptions: %+v", gotOpts)
	}

	// Reset flags and test --browser, --profile, --no-open
	loginIncognito = false
	if f := loginCmd.Flags().Lookup("incognito"); f != nil {
		f.Changed = false
		_ = f.Value.Set("false")
	}
	t.Cleanup(func() {
		loginBrowser = ""
		loginProfile = ""
		loginNoOpen = false
		for _, name := range []string{"browser", "profile", "no-open"} {
			if f := loginCmd.Flags().Lookup(name); f != nil {
				f.Changed = false
				if name == "no-open" {
					_ = f.Value.Set("false")
				} else {
					_ = f.Value.Set("")
				}
			}
		}
	})

	out2, _, err2 := executeRootWithOutput(t, "", "login", "muro@example.com", "--browser", "chrome", "--profile", "Profile 4", "--no-open")
	if err2 != nil {
		t.Fatalf("login --browser/--profile/--no-open failed: %v (out=%q)", err2, out2)
	}
	if gotOpts.Browser != "chrome" || gotOpts.ProfileDir != "Profile 4" || !gotOpts.NoOpen || gotOpts.Incognito {
		t.Fatalf("unexpected browser/profile LoginOptions: %+v", gotOpts)
	}
}

func TestVerifyDeviceBrowserProfileFlags(t *testing.T) {
	isolateStoreEnv(t)

	origCheck := deviceCheckFn
	origVerifyWithOpt := deviceVerifyWithOptFn
	origRead := deviceReadCredFn
	origGetIDE := getIDEStatusFn
	t.Cleanup(func() {
		deviceCheckFn = origCheck
		deviceVerifyWithOptFn = origVerifyWithOpt
		deviceReadCredFn = origRead
		getIDEStatusFn = origGetIDE
		verifyBrowser = ""
		verifyProfile = ""
		verifyEmail = ""
		verifyIncognito = false
		verifyNoBrowser = false
		verifyForce = false
		verifyRestartIDE = false
		for _, name := range []string{"browser", "profile", "email", "incognito", "no-browser", "force", "restart-ide"} {
			if f := verifyDeviceCmd.Flags().Lookup(name); f != nil {
				f.Changed = false
				if name == "incognito" || name == "no-browser" || name == "force" || name == "restart-ide" {
					_ = f.Value.Set("false")
				} else {
					_ = f.Value.Set("")
				}
			}
		}
	})

	deviceCheckFn = func(context.Context) device.Status {
		return device.Status{
			AgyInstalled:      true,
			AgyPath:           "agy.exe",
			Verified:          false,
			NeedsVerification: true,
		}
	}
	deviceReadCredFn = func() (*db.Token, error) { return nil, nil }
	getIDEStatusFn = func() process.IDEAppStatus { return process.IDEAppStatus{Running: false} }

	var gotOpts device.VerifyOptions
	deviceVerifyWithOptFn = func(_ context.Context, opts device.VerifyOptions, _, _ io.Writer, _ io.Reader) error {
		gotOpts = opts
		return nil
	}

	out, _, err := executeRootWithOutput(
		t, "", "verify-device",
		"--browser", "chrome",
		"--profile", "Profile 28",
		"--email", "muro@example.com",
		"--incognito",
	)
	if err != nil {
		t.Fatalf("verify-device with browser/profile flags failed: %v (out=%q)", err, out)
	}
	if gotOpts.Browser != "chrome" || gotOpts.ProfileDir != "Profile 28" || gotOpts.AutoMatchEmail != "muro@example.com" || !gotOpts.Incognito {
		t.Fatalf("unexpected device.VerifyOptions: %+v", gotOpts)
	}
}
