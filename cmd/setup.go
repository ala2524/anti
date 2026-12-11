package cmd

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	"github.com/ala2524/anti/internal/api"
	"github.com/ala2524/anti/internal/browser"
	"github.com/ala2524/anti/internal/credstore"
	"github.com/ala2524/anti/internal/db"
	"github.com/ala2524/anti/internal/paths"
	"github.com/ala2524/anti/internal/target"
)

var (
	loginEmailHint string
	loginTierTag   string
	loginBrowser   string
	loginProfile   string
	loginNoOpen    bool
	loginIncognito bool

	loginAndSaveWithHintFn    = api.LoginAndSaveWithHint
	loginAndSaveWithOptionsFn = api.LoginAndSaveWithOptions
)

func init() {
	loginCmd.Flags().StringVar(&loginEmailHint, "email", "", "Pre-fill Google login screen with this email (login_hint)")
	loginCmd.Flags().StringVar(&loginTierTag, "tier", "", "Assign plan tier after login (ultra|pro|student|plus|free)")
	loginCmd.Flags().StringVar(&loginBrowser, "browser", "", "Target browser (auto|chrome|edge|brave|firefox|default)")
	loginCmd.Flags().StringVar(&loginProfile, "profile", "", "Target Chromium profile directory (e.g. Default, 'Profile 4')")
	loginCmd.Flags().BoolVar(&loginNoOpen, "no-open", false, "Start OAuth callback listener and print URL without auto-opening browser (for 2-step mail-first login)")
	loginCmd.Flags().BoolVar(&loginIncognito, "incognito", false, "Open Google OAuth in an Incognito/InPrivate window (optional)")
	RootCmd.AddCommand(initCmd)
	RootCmd.AddCommand(loginCmd)
	RootCmd.AddCommand(importIDECmd)
	RootCmd.AddCommand(importCLICmd)
}

var initCmd = &cobra.Command{
	Use:   "init",
	Short: "Create data dir, key, and empty database",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := db.EnsureStore(); err != nil {
			return err
		}
		cmd.Println("Standalone store ready:")
		cmd.Printf("  mode:       %s\n", dataModeLabel())
		cmd.Printf("  data dir:   %s\n", paths.AgentDir())
		cmd.Printf("  database:   %s\n", paths.CloudAccountsDBPath())
		cmd.Printf("  master key: %s\n", paths.MasterKeyPath())
		cmd.Println("\nNext: anti login  |  anti import-cli  |  anti import-ide")
		return nil
	},
}

var loginCmd = &cobra.Command{
	Use:     "login [email]",
	Aliases: []string{"add"},
	Short:   "Add a Google account (browser OAuth)",
	Args:    cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		emailHint := ""
		if f := cmd.Flags().Lookup("email"); f != nil && f.Changed {
			if v, err := cmd.Flags().GetString("email"); err == nil {
				emailHint = strings.TrimSpace(v)
			}
		} else if strings.TrimSpace(loginEmailHint) != "" {
			emailHint = strings.TrimSpace(loginEmailHint)
		}
		if emailHint == "" && len(args) == 1 {
			emailHint = strings.TrimSpace(args[0])
		}
		if emailHint != "" {
			if resolved := strings.TrimSpace(resolve(emailHint)); resolved != "" {
				emailHint = resolved
			}
		}

		tierTag := loginTierTag
		if v, err := cmd.Flags().GetString("tier"); err == nil {
			tierTag = v
		}
		browserVal := loginBrowser
		if f := cmd.Flags().Lookup("browser"); f != nil && f.Changed {
			if v, err := cmd.Flags().GetString("browser"); err == nil {
				browserVal = strings.TrimSpace(v)
			}
		}
		profileVal := loginProfile
		if f := cmd.Flags().Lookup("profile"); f != nil && f.Changed {
			if v, err := cmd.Flags().GetString("profile"); err == nil {
				profileVal = strings.TrimSpace(v)
			}
		}
		noOpenVal := loginNoOpen
		if f := cmd.Flags().Lookup("no-open"); f != nil && f.Changed {
			if v, err := cmd.Flags().GetBool("no-open"); err == nil {
				noOpenVal = v
			}
		}
		incognitoVal := loginIncognito
		if f := cmd.Flags().Lookup("incognito"); f != nil && f.Changed {
			if v, err := cmd.Flags().GetBool("incognito"); err == nil {
				incognitoVal = v
			}
		}
		normTier, err := db.NormalizeTier(tierTag)
		if err != nil {
			return err
		}

		if noOpenVal {
			fmt.Println("Starting Google OAuth listener (manual / 2-step mode — browser will not auto-open)…")
		} else if profileVal != "" {
			fmt.Printf("Starting Google OAuth login in profile %q…\n", profileVal)
		} else if emailHint != "" && !incognitoVal && browserVal != "default" {
			if matched := browser.FindProfileByEmail(emailHint, browserVal); matched != nil {
				fmt.Printf("Matched browser profile: %s (%s · %s)\n", matched.BrowserName, matched.ProfileDir, matched.Email)
			} else {
				fmt.Println("Starting Google OAuth login…")
			}
		} else if incognitoVal {
			fmt.Println("Starting Google OAuth login in Incognito/InPrivate window…")
		} else {
			fmt.Println("Starting Google OAuth login…")
		}
		onURL := func(u string) {
			fmt.Println("Open this URL if the browser does not open:")
			fmt.Println(u)
			fmt.Println()
		}
		var acc *db.Account
		if incognitoVal || noOpenVal || browserVal != "" || profileVal != "" {
			acc, err = loginAndSaveWithOptionsFn(api.LoginOptions{
				LoginHint:  emailHint,
				Browser:    browserVal,
				ProfileDir: profileVal,
				NoOpen:     noOpenVal,
				Incognito:  incognitoVal,
			}, onURL)
		} else {
			acc, err = loginAndSaveWithHintFn(emailHint, onURL)
		}
		if err != nil {
			return err
		}
		if acc == nil {
			return fmt.Errorf("login completed without returning an account")
		}
		if normTier != "" {
			if err := db.UpdateAccountTier(acc.Email, normTier); err == nil {
				acc.Tier = normTier
			}
		}
		fmt.Printf("Logged in as %s\n", acc.Email)
		if acc.Tier != "" {
			fmt.Printf("Tier: %s\n", acc.Tier)
		}
		if acc.Quota != nil {
			fmt.Println("Quota snapshot stored. Run: anti info " + acc.Email)
		}
		return nil
	},
}

var importIDECmd = &cobra.Command{
	Use:   "import-ide",
	Short: "Import account from Antigravity IDE (state.vscdb)",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		fmt.Println("Importing active account from Antigravity IDE…")
		acc, err := api.ImportFromIDE()
		if err != nil {
			return err
		}
		if acc == nil {
			return fmt.Errorf("IDE import completed without returning an account")
		}
		fmt.Printf("Imported %s\n", acc.Email)
		if acc.ID != "" {
			_ = db.SetActiveForTarget(string(target.IDE), acc.ID)
		}
		return nil
	},
}

var importCLICmd = &cobra.Command{
	Use:     "import-cli",
	Aliases: []string{"import-agy"},
	Short:   "Import account from Antigravity CLI credential store (agy)",
	Args:    cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		fmt.Println("Importing account from Antigravity CLI credential store…")
		tok, err := credstore.ReadToken()
		if err != nil {
			return fmt.Errorf("read credential store: %w", err)
		}
		acc, err := api.ImportToken(tok, "", "")
		if err != nil {
			return err
		}
		if acc == nil {
			return fmt.Errorf("CLI import completed without returning an account")
		}
		fmt.Printf("Imported %s (from agy keychain)\n", acc.Email)
		if acc.ID != "" {
			_ = db.SetActiveForTarget(string(target.Agy), acc.ID)
		}
		_ = db.SetActive(acc.Email)
		return nil
	},
}
