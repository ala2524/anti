package cmd

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"
	"github.com/ala2524/anti/internal/aliases"
	"github.com/ala2524/anti/internal/credstore"
	"github.com/ala2524/anti/internal/crypto"
	"github.com/ala2524/anti/internal/db"
	"github.com/ala2524/anti/internal/paths"
	"github.com/ala2524/anti/internal/process"
	"github.com/ala2524/anti/internal/target"
)

var (
	autoSwitchMin   int
	autoSwitchModel string
	autoSwitchYes   bool
	watchInterval   int
)

func init() {
	RootCmd.AddCommand(aliasCmd)
	RootCmd.AddCommand(unaliasCmd)
	RootCmd.AddCommand(exportCmd)
	RootCmd.AddCommand(importBackupCmd)

	autoSwitchCmd.Flags().IntVar(&autoSwitchMin, "min", 50, "Minimum quota score percentage")
	autoSwitchCmd.Flags().IntVar(&autoSwitchMin, "min-quota", 50, "Minimum quota score percentage")
	autoSwitchCmd.Flags().StringVar(&autoSwitchModel, "model", "", "Filter by model name (gemini|claude)")
	autoSwitchCmd.Flags().BoolVarP(&autoSwitchYes, "yes", "y", false, "Skip confirmation prompt")
	_ = autoSwitchCmd.RegisterFlagCompletionFunc("model", func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		return []string{"gemini", "claude"}, cobra.ShellCompDirectiveNoFileComp
	})
	RootCmd.AddCommand(autoSwitchCmd)

	RootCmd.AddCommand(doctorCmd)

	watchCmd.Flags().IntVarP(&watchInterval, "interval", "n", 10, "Refresh interval in seconds")
	RootCmd.AddCommand(watchCmd)
}

var aliasCmd = &cobra.Command{
	Use:   "alias [name] [email]",
	Short: "List or set aliases",
	Args:  cobra.MaximumNArgs(2),
	ValidArgsFunction: func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		if len(args) == 0 {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		if len(args) == 1 {
			var completions []string
			accounts, err := db.ListAccounts()
			if err == nil {
				for _, acc := range accounts {
					desc := "Account"
					if acc.Name != "" {
						desc = acc.Name
					}
					completions = append(completions, acc.Email+"\t"+desc)
				}
			}
			return completions, cobra.ShellCompDirectiveNoFileComp
		}
		return nil, cobra.ShellCompDirectiveNoFileComp
	},
	RunE: func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 {
			m := aliases.Load()
			if len(m) == 0 {
				fmt.Println("No aliases set.")
				return nil
			}
			keys := make([]string, 0, len(m))
			for k := range m {
				keys = append(keys, k)
			}
			slices.Sort(keys)
			fmt.Printf("%-16s %s\n", "ALIAS", "EMAIL")
			for _, k := range keys {
				fmt.Printf("%-16s %s\n", k, m[k])
			}
			return nil
		}
		if len(args) == 1 {
			return fmt.Errorf("usage: anti alias <name> <email>")
		}
		name := strings.TrimSpace(args[0])
		email := strings.TrimSpace(args[1])
		if name == "" || email == "" {
			return fmt.Errorf("alias name and email cannot be empty")
		}
		if err := aliases.Set(name, email); err != nil {
			return err
		}
		fmt.Printf("Alias '%s' → %s\n", name, email)
		return nil
	},
}

var unaliasCmd = &cobra.Command{
	Use:   "unalias <name>",
	Short: "Remove an alias",
	Args:  cobra.ExactArgs(1),
	ValidArgsFunction: func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		if len(args) > 0 {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		var completions []string
		for alias, email := range aliases.Load() {
			completions = append(completions, alias+"\t"+"Alias for "+email)
		}
		return completions, cobra.ShellCompDirectiveNoFileComp
	},
	RunE: func(cmd *cobra.Command, args []string) error {
		name := strings.TrimSpace(args[0])
		if name == "" {
			return fmt.Errorf("alias name cannot be empty")
		}
		if !aliases.Remove(name) {
			return fmt.Errorf("alias %q not found", name)
		}
		fmt.Printf("Removed alias '%s'\n", name)
		return nil
	},
}

var exportCmd = &cobra.Command{
	Use:   "export [file]",
	Short: "Export accounts to JSON",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		out := "accounts_backup.json"
		if len(args) > 0 {
			out = strings.TrimSpace(args[0])
		}
		if out == "" {
			return fmt.Errorf("output path cannot be empty")
		}
		if err := db.ExportRawAccounts(out); err != nil {
			return err
		}
		fmt.Printf("Exported accounts to %s\n", out)
		return nil
	},
}

var importBackupCmd = &cobra.Command{
	Use:     "import-backup <file>",
	Aliases: []string{"import"},
	Short:   "Import accounts from backup",
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		in := strings.TrimSpace(args[0])
		if in == "" {
			return fmt.Errorf("input path cannot be empty")
		}
		n, err := db.ImportRawAccounts(in)
		if err != nil {
			return err
		}
		fmt.Printf("Imported %d account(s).\n", n)
		return nil
	},
}

var autoSwitchCmd = &cobra.Command{
	Use:   "auto-switch",
	Short: "Switch to the best account based on available quota",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		minScore := autoSwitchMin
		if cmd.Flags().Changed("min") {
			if v, err := cmd.Flags().GetInt("min"); err == nil {
				minScore = v
			}
		} else if cmd.Flags().Changed("min-quota") {
			if v, err := cmd.Flags().GetInt("min-quota"); err == nil {
				minScore = v
			}
		}
		if minScore < 0 || minScore > 100 {
			return fmt.Errorf("--min must be between 0 and 100 (got %d)", minScore)
		}

		modelFilter := autoSwitchModel
		if v, err := cmd.Flags().GetString("model"); err == nil {
			modelFilter = v
		}
		modelFilter = strings.ToLower(strings.TrimSpace(modelFilter))

		accounts, err := db.ListAccounts()
		if err != nil {
			return err
		}
		var best *db.Account
		bestScore := -1
		for i := range accounts {
			a := &accounts[i]
			if a.IsPending() || a.Quota == nil || len(a.Quota.Models) == 0 {
				continue
			}
			var vals []int
			for name, m := range a.Quota.Models {
				if modelFilter != "" && !strings.Contains(strings.ToLower(name), modelFilter) {
					continue
				}
				vals = append(vals, m.Percentage)
			}
			if len(vals) == 0 {
				continue
			}
			score := vals[0]
			for _, v := range vals[1:] {
				if v < score {
					score = v
				}
			}
			if score >= minScore && score > bestScore {
				best = a
				bestScore = score
			}
		}
		if best == nil {
			if modelFilter != "" {
				return fmt.Errorf("no account found with %q quota >= %d%%", modelFilter, minScore)
			}
			return fmt.Errorf("no account found with quota >= %d%%", minScore)
		}
		cmd.Printf("Best account: %s (score %d%%)\n", best.Email, bestScore)
		yes := autoSwitchYes
		if v, err := cmd.Flags().GetBool("yes"); err == nil {
			yes = v
		}
		if !yes && !confirmPrompt(cmd.InOrStdin(), "Switch to this account? [y/N]: ") {
			cmd.Println("Cancelled.")
			return nil
		}
		return switchAccountToTarget(best, target.All)
	},
}

var doctorCmd = &cobra.Command{
	Use:   "doctor",
	Short: "Diagnostics",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		fmt.Println("Running diagnostics...")

		type check struct {
			name string
			ok   bool
			warn bool
			msg  string
		}
		var checks []check

		ensureErr := db.EnsureStore()

		agentDir := paths.AgentDir()
		checks = append(checks, check{"mode", true, false, dataModeLabel()})
		if info, err := os.Stat(agentDir); err != nil {
			checks = append(checks, check{"data_dir", false, false, err.Error()})
		} else if !info.IsDir() {
			checks = append(checks, check{"data_dir", false, false, agentDir + " is not a directory"})
		} else {
			checks = append(checks, check{"data_dir", true, false, agentDir})
		}

		dbPath := paths.CloudAccountsDBPath()
		if ensureErr != nil {
			checks = append(checks, check{"database", false, false, ensureErr.Error()})
		} else if _, err := os.Stat(dbPath); err != nil {
			if found := paths.FindDBPath(); found != "" {
				checks = append(checks, check{"database", true, false, found})
			} else {
				checks = append(checks, check{"database", false, false, err.Error()})
			}
		} else {
			checks = append(checks, check{"database", true, false, dbPath})
		}

		if src := crypto.KeySource(); src != "" {
			if _, err := crypto.LoadMasterKey(); err == nil {
				checks = append(checks, check{"master_key", true, false, src})
			} else {
				checks = append(checks, check{"master_key", false, false, err.Error()})
			}
		} else if _, err := crypto.EnsureMasterKey(); err == nil {
			checks = append(checks, check{"master_key", true, false, paths.MasterKeyPath()})
		} else {
			checks = append(checks, check{"master_key", false, false, err.Error()})
		}

		if p := paths.FindStateDB("ide"); p != "" {
			checks = append(checks, check{"ide_db", true, false, p})
		} else {
			checks = append(checks, check{"ide_db", false, true, "not found (needed for --target ide)"})
		}

		if p := process.FindAgyExecutable(); p != "" {
			checks = append(checks, check{"agy_exe", true, false, p})
		} else {
			checks = append(checks, check{"agy_exe", false, true, "not found (install Antigravity CLI)"})
		}

		if present, detail := credstore.Status(); present {
			checks = append(checks, check{"cli_creds", true, false, detail})
		} else {
			checks = append(checks, check{"cli_creds", false, true, detail})
		}

		if p := paths.FindExecutableForProduct("ide"); p != "" {
			checks = append(checks, check{"ide_exe", true, false, p})
		} else {
			checks = append(checks, check{"ide_exe", false, true, "not found"})
		}

		accounts, err := db.ListAccounts()
		if err != nil {
			checks = append(checks, check{"accounts", false, false, err.Error()})
		} else if len(accounts) == 0 {
			checks = append(checks, check{"accounts", false, true, "0 — run anti login"})
		} else {
			checks = append(checks, check{"accounts", true, false, fmt.Sprintf("%d", len(accounts))})
		}

		errCount := 0
		for _, c := range checks {
			icon := "✓"
			if !c.ok && c.warn {
				icon = "⚠"
			} else if !c.ok {
				icon = "✗"
				errCount++
			}
			cmd.Printf("%s %s: %s\n", icon, strings.ToUpper(c.name), c.msg)
		}
		cmd.Println()
		if errCount > 0 {
			return fmt.Errorf("diagnostics found %d error(s)", errCount)
		}
		return nil
	},
}

var watchCmd = &cobra.Command{
	Use:   "watch",
	Short: "Live list refresh",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		interval := watchInterval
		if v, err := cmd.Flags().GetInt("interval"); err == nil {
			interval = v
		}
		if interval <= 0 {
			return fmt.Errorf("interval must be at least 1 second (got %d)", interval)
		}
		baseCtx := cmd.Context()
		if baseCtx == nil {
			baseCtx = context.Background()
		}
		ctx, stop := signal.NotifyContext(baseCtx, os.Interrupt, syscall.SIGTERM)
		defer stop()

		for {
			fmt.Print("\033[H\033[2J")
			fmt.Printf("Press Ctrl+C to stop. Refreshing every %ds...\n\n", interval)
			if err := runList(); err != nil {
				return err
			}
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(time.Duration(interval) * time.Second):
			}
		}
	},
}
