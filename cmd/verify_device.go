package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"github.com/ala2524/anti/internal/api"
	"github.com/ala2524/anti/internal/credstore"
	"github.com/ala2524/anti/internal/device"
)

var (
	verifyCheckOnly  bool
	verifyJSON       bool
	verifyForce      bool
	verifyNoImport   bool
	verifyRestartIDE bool
	verifyBrowser    string
	verifyProfile    string
	verifyEmail      string
	verifyIncognito  bool
	verifyNoBrowser  bool

	// Testable package hooks for offline unit tests.
	deviceCheckFn         = device.Check
	deviceVerifyFn        = device.RunInteractiveVerification
	deviceVerifyWithOptFn = device.RunInteractiveVerificationWithOptions
	deviceReadCredFn      = credstore.ReadToken
	deviceImportTokenFn   = api.ImportToken
)

func init() {
	verifyDeviceCmd.Flags().BoolVar(&verifyCheckOnly, "check", false, "Only check whether this device needs browser verification (exit 0 if verified, 1 otherwise)")
	verifyDeviceCmd.Flags().BoolVar(&verifyJSON, "json", false, "Output device verification status as JSON (use with --check)")
	verifyDeviceCmd.Flags().BoolVar(&verifyForce, "force", false, "Force interactive browser login & device approval even if already verified")
	verifyDeviceCmd.Flags().BoolVar(&verifyNoImport, "no-import", false, "Skip importing the signed-in account into the local database after verification")
	verifyDeviceCmd.Flags().BoolVar(&verifyRestartIDE, "restart-ide", false, "If Antigravity is running, close it before browser device login and reopen afterward")
	verifyDeviceCmd.Flags().StringVar(&verifyBrowser, "browser", "", "Target browser for verification URL (auto|chrome|edge|brave|firefox|default)")
	verifyDeviceCmd.Flags().StringVar(&verifyProfile, "profile", "", "Target Chromium profile directory (e.g. Default, 'Profile 4')")
	verifyDeviceCmd.Flags().StringVar(&verifyEmail, "email", "", "Auto-match Chromium browser profile for this email")
	verifyDeviceCmd.Flags().BoolVar(&verifyIncognito, "incognito", false, "Open verification URL in an Incognito/InPrivate window (optional)")
	verifyDeviceCmd.Flags().BoolVar(&verifyNoBrowser, "no-browser", false, "Run `agy login --no-browser` (manual code paste mode)")
	RootCmd.AddCommand(verifyDeviceCmd)
}

var verifyDeviceCmd = &cobra.Command{
	Use:     "verify-device",
	Aliases: []string{"verify", "device-verify"},
	Short:   "Check or complete first-time Antigravity device verification in browser",
	Long: "Checks whether this device has completed first-time Antigravity CLI login & device approval (`agy login`).\n" +
		"If already verified, skips opening the browser unless --force is specified.\n" +
		"If verification is needed, opens the official browser authentication flow and saves the resulting CLI session.",
	Args: cobra.NoArgs,
	RunE: runVerifyDevice,
}

func runVerifyDevice(cmd *cobra.Command, args []string) error {
	checkOnly := verifyCheckOnly
	if v, err := cmd.Flags().GetBool("check"); err == nil {
		checkOnly = v
	}
	asJSON := verifyJSON
	if v, err := cmd.Flags().GetBool("json"); err == nil {
		asJSON = v
	}
	force := verifyForce
	if v, err := cmd.Flags().GetBool("force"); err == nil {
		force = v
	}
	noImport := verifyNoImport
	if v, err := cmd.Flags().GetBool("no-import"); err == nil {
		noImport = v
	}
	restartIDE := verifyRestartIDE
	if v, err := cmd.Flags().GetBool("restart-ide"); err == nil {
		restartIDE = v
	}
	browserVal := verifyBrowser
	if f := cmd.Flags().Lookup("browser"); f != nil && f.Changed {
		if v, err := cmd.Flags().GetString("browser"); err == nil {
			browserVal = strings.TrimSpace(v)
		}
	}
	profileVal := verifyProfile
	if f := cmd.Flags().Lookup("profile"); f != nil && f.Changed {
		if v, err := cmd.Flags().GetString("profile"); err == nil {
			profileVal = strings.TrimSpace(v)
		}
	}
	emailVal := verifyEmail
	if f := cmd.Flags().Lookup("email"); f != nil && f.Changed {
		if v, err := cmd.Flags().GetString("email"); err == nil {
			emailVal = strings.TrimSpace(v)
		}
	}
	incognitoVal := verifyIncognito
	if f := cmd.Flags().Lookup("incognito"); f != nil && f.Changed {
		if v, err := cmd.Flags().GetBool("incognito"); err == nil {
			incognitoVal = v
		}
	}
	noBrowserVal := verifyNoBrowser
	if f := cmd.Flags().Lookup("no-browser"); f != nil && f.Changed {
		if v, err := cmd.Flags().GetBool("no-browser"); err == nil {
			noBrowserVal = v
		}
	}

	ctx := cmd.Context()
	if ctx == nil {
		ctx = context.Background()
	}

	out := cmd.OutOrStdout()
	st := deviceCheckFn(ctx)

	if checkOnly {
		if asJSON {
			enc, err := json.MarshalIndent(st, "", "  ")
			if err != nil {
				return err
			}
			fmt.Fprintln(out, string(enc))
		} else {
			printDeviceStatus(out, st)
		}
		if !st.Verified {
			return fmt.Errorf("device verification required: %s", st.Reason)
		}
		return nil
	}

	if !st.AgyInstalled {
		return fmt.Errorf("Antigravity CLI (agy) bulunamadı — önce Antigravity CLI kurun")
	}
	if st.Verified && !force {
		fmt.Fprintln(out, "✓ Bu cihaz Antigravity CLI için zaten doğrulanmış (ek işlem gerekmiyor).")
		return nil
	}

	if st.Reason != "" {
		fmt.Fprintf(out, "⚠ %s\n", st.Reason)
	}
	restartedIDE := false
	if getIDEStatusFn().Running {
		if restartIDE {
			fmt.Fprintln(out, "Antigravity çalışıyor; cihaz doğrulaması öncesi kimlik çakışmasını önlemek için kapatılıyor…")
			if err := killIDEFn(); err != nil {
				return fmt.Errorf("stop Antigravity before device verification: %w", err)
			}
			restartedIDE = true
		} else {
			fmt.Fprintln(out, "⚠ Uyarı: Antigravity şu an açık ve CLI ile aynı kimlik deposunu paylaşıyor; çakışma yaşamamak için kapatmanız veya --restart-ide kullanmanız önerilir.")
		}
	}

	fmt.Fprintln(out, "→ Tarayıcı üzerinden Antigravity girişi ve cihaz onayı başlatılıyor (agy login)...")
	var verifyErr error
	if browserVal != "" || profileVal != "" || emailVal != "" || incognitoVal || noBrowserVal {
		verifyErr = deviceVerifyWithOptFn(ctx, device.VerifyOptions{
			Browser:        browserVal,
			ProfileDir:     profileVal,
			AutoMatchEmail: emailVal,
			Incognito:      incognitoVal,
			NoBrowser:      noBrowserVal,
		}, out, cmd.ErrOrStderr(), cmd.InOrStdin())
	} else {
		verifyErr = deviceVerifyFn(ctx, out, cmd.ErrOrStderr(), cmd.InOrStdin())
	}
	if restartedIDE {
		if sErr := startIDEFn(); sErr != nil {
			fmt.Fprintf(cmd.ErrOrStderr(), "Uyarı: Antigravity yeniden başlatılamadı: %v\n", sErr)
		} else {
			fmt.Fprintln(out, "  ✓ Antigravity yeniden açıldı")
		}
	}
	if verifyErr != nil {
		return verifyErr
	}
	if !noImport {
		if email := tryImportVerifiedCred(out); email != "" {
			fmt.Fprintf(out, "✓ Doğrulanan oturum kaydedildi: %s\n", email)
		}
	}
	fmt.Fprintln(out, "✓ Cihaz doğrulaması tamamlandı! Artık CLI geçişleri sorunsuz çalışır.")
	return nil
}

func printDeviceStatus(out io.Writer, st device.Status) {
	if out == nil {
		out = os.Stdout
	}
	statusLabel := "İLK ONAY GEREKLİ"
	if st.Verified {
		statusLabel = "DOĞRULANDI"
	} else if !st.AgyInstalled {
		statusLabel = "AGY CLI EKSİK"
	}
	fmt.Fprintf(out, "Device Verification: %s\n", statusLabel)
	if st.AgyPath != "" {
		fmt.Fprintf(out, "  agy binary:   %s\n", st.AgyPath)
	} else {
		fmt.Fprintln(out, "  agy binary:   not found")
	}
	fmt.Fprintf(out, "  CLI auth:     %v\n", st.CLIAuthenticated)
	fmt.Fprintf(out, "  Cred store:   %v\n", st.CredStorePresent)
	fmt.Fprintf(out, "  Device state: %v (machine marker: %v)\n", st.DeviceStatePresent, st.MachineMarker)
	if st.Reason != "" {
		fmt.Fprintf(out, "  Reason:       %s\n", st.Reason)
	}
}

func tryImportVerifiedCred(out io.Writer) string {
	tok, err := deviceReadCredFn()
	if err != nil || tok == nil {
		return ""
	}
	imported, err := deviceImportTokenFn(tok, "", "")
	if err != nil || imported == nil {
		return ""
	}
	return strings.TrimSpace(imported.Email)
}

// ensureDeviceVerifiedForCLI checks whether this machine already passed first-time
// Antigravity CLI verification. If needed, it runs interactive `agy login` in the
// browser before overwriting credstore so CLI switching works immediately afterward.
func ensureDeviceVerifiedForCLI(ctx context.Context, out, errOut io.Writer, in io.Reader) (string, error) {
	if out == nil {
		out = os.Stdout
	}
	if errOut == nil {
		errOut = os.Stderr
	}
	if in == nil {
		in = os.Stdin
	}
	if ctx == nil {
		ctx = context.Background()
	}

	st := deviceCheckFn(ctx)
	if st.Verified {
		return "", nil
	}
	if !st.AgyInstalled {
		return "", fmt.Errorf("Antigravity CLI (agy) bulunamadı — önce Antigravity CLI kurun (veya --skip-device-check kullanın)")
	}

	fmt.Fprintf(out, "⚠ Bu cihazda Antigravity ilk doğrulaması henüz tamamlanmamış: %s\n", st.Reason)
	fmt.Fprintln(out, "→ CLI geçişi öncesi tarayıcıdan giriş ve cihaz onayı başlatılıyor (agy login)...")
	if err := deviceVerifyFn(ctx, out, errOut, in); err != nil {
		return "", fmt.Errorf("device verification failed before CLI switch: %w", err)
	}
	importedEmail := tryImportVerifiedCred(out)
	if importedEmail != "" {
		fmt.Fprintf(out, "✓ Cihaz doğrulaması tamamlandı (%s); şimdi seçilen hesaba geçiş yapılıyor...\n", importedEmail)
	} else {
		fmt.Fprintln(out, "✓ Cihaz doğrulaması tamamlandı; şimdi seçilen hesaba geçiş yapılıyor...")
	}
	return importedEmail, nil
}
