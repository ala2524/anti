package cmd

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	"github.com/ala2524/anti/internal/api"
	"github.com/ala2524/anti/internal/browser"
	"github.com/ala2524/anti/internal/db"
)

var (
	verifyAccountNoOpen    bool
	verifyAccountCheck     bool
	verifyAccountIncognito bool
	verifyAccountBrowser   string
	verifyAccountProfile   string
	openBrowserURLFn       = api.OpenBrowserURL
	openBrowserIncognitoFn = api.OpenBrowserIncognitoURL
	openBrowserOptsFn      = api.OpenBrowserWithOptions
)

func init() {
	verifyAccountCmd.Flags().BoolVar(&verifyAccountNoOpen, "no-open", false, "Print the targeted AccountChooser URL without opening the browser")
	verifyAccountCmd.Flags().BoolVar(&verifyAccountCheck, "check", false, "Only check live eligibility status without opening browser verification")
	verifyAccountCmd.Flags().BoolVar(&verifyAccountIncognito, "incognito", false, "Open verification URL in an Incognito/InPrivate browser window")
	verifyAccountCmd.Flags().StringVar(&verifyAccountBrowser, "browser", "", "Target browser (auto|chrome|edge|brave|firefox|default)")
	verifyAccountCmd.Flags().StringVar(&verifyAccountProfile, "profile", "", "Target Chromium profile directory (e.g. Default, 'Profile 4')")
	RootCmd.AddCommand(verifyAccountCmd)
}

var verifyAccountCmd = &cobra.Command{
	Use:               "verify-account <email|alias>",
	Aliases:           []string{"verify-url"},
	Short:             "Check or open browser verification for an account needing first-time/Antigravity approval",
	Args:              cobra.ExactArgs(1),
	ValidArgsFunction: completeAccountsAndAliases,
	RunE: func(cmd *cobra.Command, args []string) error {
		noOpen := verifyAccountNoOpen
		if v, err := cmd.Flags().GetBool("no-open"); err == nil {
			noOpen = v
		}
		checkOnly := verifyAccountCheck
		if v, err := cmd.Flags().GetBool("check"); err == nil {
			checkOnly = v
		}
		incognitoVal := verifyAccountIncognito
		if f := cmd.Flags().Lookup("incognito"); f != nil && f.Changed {
			if v, err := cmd.Flags().GetBool("incognito"); err == nil {
				incognitoVal = v
			}
		}
		browserVal := verifyAccountBrowser
		if f := cmd.Flags().Lookup("browser"); f != nil && f.Changed {
			if v, err := cmd.Flags().GetString("browser"); err == nil {
				browserVal = strings.TrimSpace(v)
			}
		}
		profileVal := verifyAccountProfile
		if f := cmd.Flags().Lookup("profile"); f != nil && f.Changed {
			if v, err := cmd.Flags().GetString("profile"); err == nil {
				profileVal = strings.TrimSpace(v)
			}
		}

		acc, err := findAccount(args[0])
		if err != nil {
			return err
		}
		out := cmd.OutOrStdout()
		if acc.IsPending() {
			return fmt.Errorf("account %s is not logged in yet — run: anti login %s", acc.Email, acc.Email)
		}
		if acc.Token == nil {
			return fmt.Errorf("could not decrypt token for %s", acc.Email)
		}
		if db.IsTokenExpired(acc.Token) {
			if _, _, err := api.ValidateAccount(acc); err != nil {
				return fmt.Errorf("refresh token before verification check: %w", err)
			}
		}

		eligSt, eligReason, eligValURL, eligErr := checkEligibilityForValidate(acc)
		switch eligSt {
		case "validation_required":
			if eligValURL == "" {
				eligValURL = strings.TrimSpace(acc.ValidationURL)
			}
			_ = db.UpdateAccountStatusWithURL(acc.Email, "validation_required", eligReason, eligValURL)
			fmt.Fprintf(out, "⚠ %s: %s\n", acc.Email, eligReason)
			if eligValURL == "" {
				fmt.Fprintf(out, "→ Bu hesap için sunucu henüz özel bir doğrulama linki vermedi.\n")
				fmt.Fprintf(out, "→ Bilgisayar doğrulaması için: anti verify-device\n")
				return nil
			}
			targetedURL := api.BuildAccountChooserURL(acc.Email, eligValURL)
			fmt.Fprintf(out, "→ Doğrulama adresi (hedef hesap: %s):\n  %s\n", acc.Email, targetedURL)
			if checkOnly || noOpen {
				return nil
			}
			var openErr error
			if browserVal != "" || profileVal != "" {
				openErr = openBrowserOptsFn(targetedURL, browser.OpenOptions{
					Browser:        browserVal,
					ProfileDir:     profileVal,
					AutoMatchEmail: acc.Email,
					Incognito:      incognitoVal,
				})
			} else if incognitoVal {
				openErr = openBrowserIncognitoFn(targetedURL)
			} else {
				openErr = openBrowserURLFn(targetedURL)
			}
			if openErr != nil {
				return fmt.Errorf("open verification URL in browser: %w", openErr)
			}
			fmt.Fprintf(out, "✓ Tarayıcı açıldı. Doğrulamayı tamamladıktan sonra `anti refresh %s` veya `anti validate` çalıştırın.\n", acc.Email)
			return nil
		case "blocked":
			_ = db.UpdateAccountStatus(acc.Email, "blocked", eligReason)
			return fmt.Errorf("account %s is blocked: %s", acc.Email, eligReason)
		case "reauth_required":
			_ = db.UpdateAccountStatus(acc.Email, "reauth_required", eligReason)
			return fmt.Errorf("account %s requires OAuth re-login (`anti login %s`): %s", acc.Email, acc.Email, eligReason)
		case "paid_disabled":
			_ = db.UpdateAccountStatus(acc.Email, "paid_disabled", eligReason)
			fmt.Fprintf(out, "⚠ %s: %s\n", acc.Email, eligReason)
			return nil
		case "cooldown":
			return fmt.Errorf("account %s is in rate-limit cooldown: %s", acc.Email, eligReason)
		case "active":
			if acc.Status != "" && acc.Status != "active" && !api.IsStickyBlocked(acc) {
				_ = db.UpdateAccountStatus(acc.Email, "active", "")
			}
			fmt.Fprintf(out, "✓ %s doğrulandı ve kullanıma hazır (ek hesap onayı gerekmiyor).\n", acc.Email)
			return nil
		default:
			if eligErr != nil {
				return eligErr
			}
			fmt.Fprintf(out, "○ %s durumu kontrol edilemedi.\n", acc.Email)
			return nil
		}
	},
}

func checkEligibilityForValidate(acc *db.Account) (status, reason, validationURL string, err error) {
	if validateEligibilityFn != nil {
		st, rsn, e := validateEligibilityFn(acc)
		return st, rsn, api.ExtractHTTPURL(rsn), e
	}
	if validateEligibilityWithURLFn != nil {
		return validateEligibilityWithURLFn(acc)
	}
	return "", "", "", nil
}
