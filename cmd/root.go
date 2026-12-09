package cmd

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"github.com/ala2524/agyred/internal/aliases"
	"github.com/ala2524/agyred/internal/db"
	"github.com/ala2524/agyred/internal/paths"
	"github.com/ala2524/agyred/internal/version"
)

var (
	flagPortable bool
	flagDataDir  string
)

func init() {
	RootCmd.Version = version.String()
	RootCmd.PersistentFlags().BoolVar(&flagPortable, "portable", false, "Use portable data directory next to executable")
	RootCmd.PersistentFlags().StringVar(&flagDataDir, "data-dir", "", "Override data directory path")
	RootCmd.AddCommand(versionCmd)
}

var versionCmd = &cobra.Command{
	Use:   "version",
	Short: "Show anti version and build details",
	Args:  cobra.NoArgs,
	Run: func(cmd *cobra.Command, args []string) {
		cmd.Printf("anti %s\n", version.Detailed())
	},
}

var RootCmd = &cobra.Command{
	Use:     "anti",
	Aliases: []string{"agyred", "agm"},
	Version: version.String(),
	Short:   "anti — multi-account CLI for Antigravity (agy / IDE / desktop)",
	Long: `anti — multi-account CLI for Antigravity (agy / IDE / desktop)

Data: ~/.antigravity-agent/ (or ./data/ in portable mode)`,
	SilenceErrors: true,
	SilenceUsage:  true,
	PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		applyPathFlags(cmd)
		if shouldSkipStoreInit(cmd) {
			return nil
		}
		return db.EnsureStore()
	},
}

func applyPathFlags(cmd *cobra.Command) {
	dataDir := flagDataDir
	portable := flagPortable
	if cmd != nil {
		if f := cmd.Flags().Lookup("data-dir"); f != nil && f.Changed {
			dataDir = f.Value.String()
		}
		if f := cmd.Flags().Lookup("portable"); f != nil && f.Changed {
			if v, err := cmd.Flags().GetBool("portable"); err == nil {
				portable = v
			}
		}
	}
	paths.SetDataDirOverride(strings.TrimSpace(dataDir))
	paths.SetPortableOverride(portable)
}

func dataModeLabel() string {
	if paths.IsPortable() {
		return fmt.Sprintf("portable (%s)", paths.AgentDir())
	}
	return fmt.Sprintf("standard (%s)", paths.AgentDir())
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
	RootCmd.Version = version.String()
	if err := RootCmd.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func resolve(pattern string) string {
	return aliases.Resolve(pattern)
}
