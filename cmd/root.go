package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"github.com/ala2524/agyred/internal/aliases"
	"github.com/ala2524/agyred/internal/db"
)

// Version is the CLI version string (overridable at build time via -ldflags).
var Version = "dev"

var RootCmd = &cobra.Command{
	Use:     "anti",
	Aliases: []string{"agyred", "agm"},
	Version: Version,
	Short:   "anti — multi-account CLI for Antigravity (agy / IDE / desktop)",
	Long: `anti — multi-account CLI for Antigravity (agy / IDE / desktop)

Data: ~/.antigravity-agent/`,
	SilenceErrors: true,
	SilenceUsage:  true,
	PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		if shouldSkipStoreInit(cmd) {
			return nil
		}
		return db.EnsureStore()
	},
}

func shouldSkipStoreInit(cmd *cobra.Command) bool {
	if cmd == nil {
		return true
	}
	for c := cmd; c != nil; c = c.Parent() {
		switch c.Name() {
		case "help", "completion", "version", cobra.ShellCompRequestCmd, cobra.ShellCompNoDescRequestCmd:
			return true
		}
	}
	if flag, err := cmd.Flags().GetBool("help"); err == nil && flag {
		return true
	}
	if flag, err := cmd.Flags().GetBool("version"); err == nil && flag {
		return true
	}
	return false
}

func Execute() {
	if err := RootCmd.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func resolve(pattern string) string {
	return aliases.Resolve(pattern)
}
