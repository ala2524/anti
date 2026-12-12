package cmd

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"github.com/ala2524/anti/internal/proxy"
	"github.com/spf13/cobra"
)

var (
	launchModel  string
	launchKey    string
	launchPort   int
	launchHost   string
	launchShell  string
	launchTarget string

	launchExecFn = defaultLaunchExec
)

func defaultLaunchExec(bin string, args []string, extraEnv []string) error {
	path, err := exec.LookPath(bin)
	if err != nil {
		return fmt.Errorf("%q komutu PATH içinde bulunamadı: %w", bin, err)
	}
	c := exec.Command(path, args...)
	c.Stdin = os.Stdin
	c.Stdout = os.Stdout
	c.Stderr = os.Stderr
	c.Env = append(os.Environ(), extraEnv...)
	return c.Run()
}

func buildLaunchEnv(harness, host string, port int, apiKey, model string) []string {
	if strings.TrimSpace(host) == "" {
		host = proxy.DefaultHost
	}
	if port <= 0 {
		port = proxy.DefaultPort
	}
	baseRoot := fmt.Sprintf("http://%s:%d", host, port)
	tokenVal := strings.TrimSpace(apiKey)
	if tokenVal == "" {
		tokenVal = "<local-gateway-key>"
	}
	var env []string
	switch strings.ToLower(strings.TrimSpace(harness)) {
	case "claude":
		env = append(env,
			"ANTHROPIC_BASE_URL="+baseRoot,
			"ANTHROPIC_AUTH_TOKEN="+tokenVal,
			"ANTHROPIC_API_KEY="+tokenVal,
		)
		if strings.TrimSpace(model) != "" {
			env = append(env, "ANTHROPIC_MODEL="+strings.TrimSpace(model))
		}
	case "codex":
		env = append(env,
			"OPENAI_BASE_URL="+baseRoot+"/v1",
			"OPENAI_API_KEY="+tokenVal,
		)
		if strings.TrimSpace(model) != "" {
			env = append(env, "OPENAI_MODEL="+strings.TrimSpace(model))
		}
	default:
		env = append(env,
			"ANTHROPIC_BASE_URL="+baseRoot,
			"ANTHROPIC_AUTH_TOKEN="+tokenVal,
			"OPENAI_BASE_URL="+baseRoot+"/v1",
			"OPENAI_API_KEY="+tokenVal,
		)
		if strings.TrimSpace(model) != "" {
			env = append(env,
				"ANTHROPIC_MODEL="+strings.TrimSpace(model),
				"OPENAI_MODEL="+strings.TrimSpace(model),
			)
		}
	}
	return env
}

var launchCmd = &cobra.Command{
	Use:   "launch",
	Short: "Launch Claude Code or Codex CLI against the local anti gateway with zero config pollution",
}

var launchClaudeCmd = &cobra.Command{
	Use:   "claude [-- args...]",
	Short: "Launch Claude Code routed through http://127.0.0.1:20128 (/v1/messages)",
	Args:  cobra.ArbitraryArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		env := buildLaunchEnv("claude", launchHost, launchPort, launchKey, launchModel)
		return launchExecFn("claude", args, env)
	},
}

var launchCodexCmd = &cobra.Command{
	Use:   "codex [-- args...]",
	Short: "Launch Codex CLI routed through http://127.0.0.1:20128/v1 (/v1/responses)",
	Args:  cobra.ArbitraryArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		env := buildLaunchEnv("codex", launchHost, launchPort, launchKey, launchModel)
		return launchExecFn("codex", args, env)
	},
}

var launchEnvCmd = &cobra.Command{
	Use:   "env",
	Short: "Print copy-pasteable environment variables for Claude Code / Codex CLI / SDKs",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		sh := strings.ToLower(strings.TrimSpace(launchShell))
		if sh == "" {
			if runtime.GOOS == "windows" {
				sh = "ps"
			} else {
				sh = "bash"
			}
		}
		env := buildLaunchEnv(launchTarget, launchHost, launchPort, launchKey, launchModel)
		for _, kv := range env {
			parts := strings.SplitN(kv, "=", 2)
			if len(parts) != 2 {
				continue
			}
			k, v := parts[0], parts[1]
			switch sh {
			case "ps", "powershell":
				cmd.Printf("$env:%s = %q\n", k, v)
			case "cmd":
				cmd.Printf("set %s=%s\n", k, v)
			default:
				cmd.Printf("export %s=%q\n", k, v)
			}
		}
		return nil
	},
}

func init() {
	for _, c := range []*cobra.Command{launchClaudeCmd, launchCodexCmd, launchEnvCmd} {
		c.Flags().StringVar(&launchModel, "model", "", "Optional default model or combo (e.g. antigravity/gemini-4-neon or combo/smart)")
		c.Flags().StringVar(&launchKey, "key", "", "Local anti_sk_... API key")
		c.Flags().StringVar(&launchHost, "host", proxy.DefaultHost, "Local gateway host")
		c.Flags().IntVar(&launchPort, "port", proxy.DefaultPort, "Local gateway port")
	}
	launchEnvCmd.Flags().StringVar(&launchTarget, "target", "all", "Target harness (claude|codex|all)")
	launchEnvCmd.Flags().StringVar(&launchShell, "shell", "", "Output shell syntax (ps|bash|cmd)")

	launchCmd.AddCommand(launchClaudeCmd)
	launchCmd.AddCommand(launchCodexCmd)
	launchCmd.AddCommand(launchEnvCmd)
	RootCmd.AddCommand(launchCmd)
}
