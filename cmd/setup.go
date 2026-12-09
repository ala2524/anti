package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
	"github.com/ala2524/agyred/internal/api"
	"github.com/ala2524/agyred/internal/credstore"
	"github.com/ala2524/agyred/internal/db"
	"github.com/ala2524/agyred/internal/paths"
	"github.com/ala2524/agyred/internal/target"
)

func init() {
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
	Use:     "login",
	Aliases: []string{"add"},
	Short:   "Add a Google account (browser OAuth)",
	Args:    cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		fmt.Println("Starting Google OAuth login…")
		acc, err := api.LoginAndSave(func(u string) {
			fmt.Println("Open this URL if the browser does not open:")
			fmt.Println(u)
			fmt.Println()
		})
		if err != nil {
			return err
		}
		if acc == nil {
			return fmt.Errorf("login completed without returning an account")
		}
		fmt.Printf("Logged in as %s\n", acc.Email)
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
