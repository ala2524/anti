package cmd

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/ala2524/anti/internal/proxy"
	"github.com/spf13/cobra"
)

var (
	launchModel     string
	launchKey       string
	launchPort      int
	launchHost      string
	launchShell     string
	launchTarget    string
	launchAutoStart bool

	launchExecFn = defaultLaunchExec
)

func mergeLaunchEnv(base, extra []string, caseInsensitive bool) []string {
	normalizeKey := func(k string) string {
		if caseInsensitive {
			return strings.ToUpper(k)
		}
		return k
	}
	extraMap := make(map[string]string, len(extra))
	extraKeys := make(map[string]struct{}, len(extra))
	for _, kv := range extra {
		parts := strings.SplitN(kv, "=", 2)
		if len(parts) != 2 {
			continue
		}
		nk := normalizeKey(parts[0])
		extraMap[nk] = kv
		extraKeys[nk] = struct{}{}
	}
	out := make([]string, 0, len(base)+len(extra))
	seen := make(map[string]struct{}, len(base))
	for _, kv := range base {
		parts := strings.SplitN(kv, "=", 2)
		if len(parts) != 2 {
			out = append(out, kv)
			continue
		}
		nk := normalizeKey(parts[0])
		if _, replaced := extraKeys[nk]; replaced {
			continue
		}
		if _, dup := seen[nk]; dup {
			continue
		}
		seen[nk] = struct{}{}
		out = append(out, kv)
	}
	out = append(out, extra...)
	_ = extraMap
	return out
}

func defaultLaunchExec(bin string, args []string, extraEnv []string) error {
	path, err := exec.LookPath(bin)
	if err != nil {
		return fmt.Errorf("%q komutu PATH içinde bulunamadı: %w", bin, err)
	}
	c := exec.Command(path, args...)
	c.Stdin = os.Stdin
	c.Stdout = os.Stdout
	c.Stderr = os.Stderr
	c.Env = mergeLaunchEnv(os.Environ(), extraEnv, runtime.GOOS == "windows")
	return c.Run()
}

func resolveLaunchKey() (string, error) {
	if k := strings.TrimSpace(launchKey); k != "" {
		return k, nil
	}
	if k := strings.TrimSpace(os.Getenv("ANTI_API_KEY")); k != "" {
		return k, nil
	}
	return "", fmt.Errorf("--key veya ANTI_API_KEY gerekli; yerel anahtar oluşturmak için: anti key create --name cli")
}

func ensureLaunchGateway(cmd *cobra.Command, host string, port int) (func(), error) {
	if strings.TrimSpace(host) == "" {
		host = proxy.DefaultHost
	}
	if port <= 0 {
		port = proxy.DefaultPort
	}
	healthURL := fmt.Sprintf("http://%s:%d/health", host, port)
	client := &http.Client{Timeout: 1200 * time.Millisecond}
	resp, err := client.Get(healthURL)
	if err == nil {
		_ = resp.Body.Close()
		if resp.StatusCode >= 200 && resp.StatusCode < 400 {
			return func() {}, nil
		}
	}
	if launchAutoStart {
		mgr := proxy.NewManager()
		if sErr := mgr.Start(host, port, false); sErr != nil {
			return func() {}, fmt.Errorf("gateway otomatik başlatılamadı (%s:%d): %w", host, port, sErr)
		}
		cmd.Printf("Yerel gateway otomatik başlatıldı: http://%s:%d\n", host, port)
		return func() {
			_ = mgr.Stop(context.Background())
		}, nil
	}
	cmd.PrintErrf("Uyarı: Yerel gateway (%s) erişilemiyor. Ayrı terminalde 'anti proxy start' çalıştırın veya '--auto-start' kullanın.\n", healthURL)
	return func() {}, nil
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
		keyVal, err := resolveLaunchKey()
		if err != nil {
			return err
		}
		stopGW, err := ensureLaunchGateway(cmd, launchHost, launchPort)
		if err != nil {
			return err
		}
		defer stopGW()
		env := buildLaunchEnv("claude", launchHost, launchPort, keyVal, launchModel)
		return launchExecFn("claude", args, env)
	},
}

var launchCodexCmd = &cobra.Command{
	Use:   "codex [-- args...]",
	Short: "Launch Codex CLI routed through http://127.0.0.1:20128/v1 (/v1/responses)",
	Args:  cobra.ArbitraryArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		keyVal, err := resolveLaunchKey()
		if err != nil {
			return err
		}
		stopGW, err := ensureLaunchGateway(cmd, launchHost, launchPort)
		if err != nil {
			return err
		}
		defer stopGW()
		env := buildLaunchEnv("codex", launchHost, launchPort, keyVal, launchModel)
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
		keyVal := launchKey
		if strings.TrimSpace(keyVal) == "" {
			keyVal = os.Getenv("ANTI_API_KEY")
		}
		env := buildLaunchEnv(launchTarget, launchHost, launchPort, keyVal, launchModel)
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
		c.Flags().StringVar(&launchModel, "model", "", "Optional default model or combo (e.g. antigravity/gemini-4-neon-high or combo/smart)")
		c.Flags().StringVar(&launchKey, "key", "", "Local anti_sk_... API key (or ANTI_API_KEY env)")
		c.Flags().StringVar(&launchHost, "host", proxy.DefaultHost, "Local gateway host")
		c.Flags().IntVar(&launchPort, "port", proxy.DefaultPort, "Local gateway port")
	}
	launchClaudeCmd.Flags().BoolVar(&launchAutoStart, "auto-start", false, "Start an in-process gateway automatically if not already listening")
	launchCodexCmd.Flags().BoolVar(&launchAutoStart, "auto-start", false, "Start an in-process gateway automatically if not already listening")
	launchEnvCmd.Flags().StringVar(&launchTarget, "target", "all", "Target harness (claude|codex|all)")
	launchEnvCmd.Flags().StringVar(&launchShell, "shell", "", "Output shell syntax (ps|bash|cmd)")

	launchCmd.AddCommand(launchClaudeCmd)
	launchCmd.AddCommand(launchCodexCmd)
	launchCmd.AddCommand(launchEnvCmd)
	RootCmd.AddCommand(launchCmd)
}
