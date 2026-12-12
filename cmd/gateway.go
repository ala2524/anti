package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/ala2524/anti/internal/apikey"
	"github.com/ala2524/anti/internal/db"
	"github.com/ala2524/anti/internal/provider"
	"github.com/ala2524/anti/internal/proxy"
	"github.com/spf13/cobra"
)

var (
	codexBrowserOpt   string
	codexProfileOpt   string
	codexIncognitoOpt bool
	codexNoOpenOpt    bool
	codexWorkspaceOpt string

	provAddName     string
	provAddBaseURL  string
	provAddToken    string
	provAddModels   string
	provAddPriority int

	provListFilter string
	provListJSON   bool
	provRemoveYes  bool
	wsDiscoverOpt  bool
	wsSelectAll    bool
	wsSelectIDs    string
	wsDefaultID    string

	keyCreateName       string
	keyCreateMode       string
	keyCreateConn       string
	keyCreateWorkspace  string
	keyCreateProviders  string
	keyCreateModels     string
	keyCreateRPM        int
	keyCreateDailyLimit int
	keyCreateMinQuota   int
	keyListJSON         bool

	proxyHostOpt        string
	proxyPortOpt        int
	proxyAllowNonLoop   bool
	proxyTestKey        string
	proxyTestModel      string
	proxyTestBaseURL    string

	comboCreateName     string
	comboCreateSteps    string
	comboCreateStrategy string
	comboCreateDesc     string
	comboListJSON       bool
)

func init() {
	RootCmd.AddCommand(providerCmd)
	RootCmd.AddCommand(keyCmd)
	RootCmd.AddCommand(proxyCmd)
	RootCmd.AddCommand(comboCmd)

	providerCmd.AddCommand(providerPresetsCmd)

	providerAddCodexCmd.Flags().StringVar(&codexWorkspaceOpt, "workspace", "", "Preferred Codex workspace ID (ChatGPT-Account-ID)")
	providerAddCodexCmd.Flags().StringVar(&codexBrowserOpt, "browser", "", "Target browser (auto|chrome|edge|brave|firefox|default)")
	providerAddCodexCmd.Flags().StringVar(&codexProfileOpt, "profile", "", "Target Chromium profile directory")
	providerAddCodexCmd.Flags().BoolVar(&codexIncognitoOpt, "incognito", false, "Open Codex OAuth in Incognito/InPrivate window")
	providerAddCodexCmd.Flags().BoolVar(&codexNoOpenOpt, "no-open", false, "Print Codex OAuth URL without auto-opening browser")
	providerCmd.AddCommand(providerAddCodexCmd)
	providerCmd.AddCommand(providerImportCodexCLICmd)

	providerAddCmd.Flags().StringVar(&provAddName, "name", "", "Display label for this provider connection")
	providerAddCmd.Flags().StringVar(&provAddBaseURL, "base-url", "", "OpenAI-compatible base URL (overrides preset default)")
	providerAddCmd.Flags().StringVar(&provAddToken, "api-key", "", "Provider API key (encrypted at rest)")
	providerAddCmd.Flags().StringVar(&provAddModels, "models", "", "Comma-separated model IDs")
	providerAddCmd.Flags().IntVar(&provAddPriority, "priority", 100, "Fallback priority (lower runs first)")
	providerCmd.AddCommand(providerAddCmd)

	providerListCmd.Flags().StringVar(&provListFilter, "provider", "", "Filter by provider ID (e.g. codex, openrouter)")
	providerListCmd.Flags().BoolVar(&provListJSON, "json", false, "Output connections as JSON")
	providerCmd.AddCommand(providerListCmd)

	providerWorkspacesCmd.Flags().BoolVar(&wsDiscoverOpt, "discover", false, "Discover all active workspaces via existing token without re-login")
	providerCmd.AddCommand(providerWorkspacesCmd)
	providerCmd.AddCommand(providerSetWorkspaceCmd)
	providerSelectWorkspacesCmd.Flags().BoolVar(&wsSelectAll, "all", false, "Enable all discovered workspaces on this connection")
	providerSelectWorkspacesCmd.Flags().StringVar(&wsSelectIDs, "ids", "", "Comma-separated workspace IDs to enable")
	providerSelectWorkspacesCmd.Flags().StringVar(&wsDefaultID, "default", "", "Optional default workspace ID")
	providerCmd.AddCommand(providerSelectWorkspacesCmd)
	providerCmd.AddCommand(providerRefreshCmd)
	providerCmd.AddCommand(providerTestCmd)

	providerRemoveCmd.Flags().BoolVarP(&provRemoveYes, "yes", "y", false, "Skip confirmation")
	providerCmd.AddCommand(providerRemoveCmd)

	keyCreateCmd.Flags().StringVar(&keyCreateName, "name", "", "Name for this local API key (required)")
	keyCreateCmd.Flags().StringVar(&keyCreateMode, "mode", "sticky_drain", "Routing mode (sticky_drain|pinned|quota_aware|round_robin|fallback)")
	keyCreateCmd.Flags().StringVar(&keyCreateConn, "connection", "", "Pinned or primary provider connection ID/label/email")
	keyCreateCmd.Flags().StringVar(&keyCreateWorkspace, "workspace", "", "Pinned Codex workspace ID (ChatGPT-Account-ID)")
	keyCreateCmd.Flags().StringVar(&keyCreateProviders, "providers", "", "Comma-separated allowed provider IDs")
	keyCreateCmd.Flags().StringVar(&keyCreateModels, "models", "", "Comma-separated allowed model IDs or prefixes (e.g. gpt-5.6-*)")
	keyCreateCmd.Flags().IntVar(&keyCreateRPM, "rpm", 20, "Requests per minute limit")
	keyCreateCmd.Flags().IntVar(&keyCreateDailyLimit, "daily-limit", 0, "Daily request cap (0 = unlimited)")
	keyCreateCmd.Flags().IntVar(&keyCreateMinQuota, "min-quota", 10, "Minimum remaining quota percentage required (0..100)")
	keyCmd.AddCommand(keyCreateCmd)

	keyListCmd.Flags().BoolVar(&keyListJSON, "json", false, "Output local API keys as JSON")
	keyCmd.AddCommand(keyListCmd)
	keyCmd.AddCommand(keyPauseCmd)
	keyCmd.AddCommand(keyResumeCmd)
	keyCmd.AddCommand(keyRevokeCmd)
	keyCmd.AddCommand(keyUsageCmd)

	comboCreateCmd.Flags().StringVar(&comboCreateName, "name", "", "Combo name (exposed as combo/<name>, required)")
	comboCreateCmd.Flags().StringVar(&comboCreateSteps, "steps", "", "Comma-separated provider/model[:role] steps (e.g. antigravity/gemini-4-hydrogen-high:plan,codex/gpt-5.4:code)")
	comboCreateCmd.Flags().StringVar(&comboCreateStrategy, "strategy", "smart_orchestrate", "Combo strategy (smart_orchestrate|priority_fallback)")
	comboCreateCmd.Flags().StringVar(&comboCreateDesc, "desc", "", "Optional description")
	comboCmd.AddCommand(comboCreateCmd)
	comboListCmd.Flags().BoolVar(&comboListJSON, "json", false, "Output combos as JSON")
	comboCmd.AddCommand(comboListCmd)
	comboCmd.AddCommand(comboRemoveCmd)

	proxyStartCmd.Flags().StringVar(&proxyHostOpt, "host", proxy.DefaultHost, "Bind host (default 127.0.0.1)")
	proxyStartCmd.Flags().IntVar(&proxyPortOpt, "port", proxy.DefaultPort, "Bind TCP port (default 20128)")
	proxyStartCmd.Flags().BoolVar(&proxyAllowNonLoop, "allow-non-loopback", false, "Allow binding outside loopback interfaces")
	proxyCmd.AddCommand(proxyStartCmd)
	proxyStatusCmd.Flags().StringVar(&proxyHostOpt, "host", proxy.DefaultHost, "Gateway host to check (default 127.0.0.1)")
	proxyStatusCmd.Flags().IntVar(&proxyPortOpt, "port", proxy.DefaultPort, "Gateway port to check (default 20128)")
	proxyCmd.AddCommand(proxyStatusCmd)

	proxyTestCmd.Flags().StringVar(&proxyTestKey, "key", "", "Local anti_sk_... API key")
	proxyTestCmd.Flags().StringVar(&proxyTestModel, "model", "", "Target model (e.g. codex/gpt-5.4 or antigravity/gemini-4-neon-high)")
	proxyTestCmd.Flags().StringVar(&proxyTestBaseURL, "base-url", fmt.Sprintf("http://%s:%d/v1", proxy.DefaultHost, proxy.DefaultPort), "Local gateway /v1 base URL")
	proxyCmd.AddCommand(proxyTestCmd)
}

var providerCmd = &cobra.Command{
	Use:   "provider",
	Short: "Manage Codex OAuth & OpenAI-compatible AI provider connections",
}

var providerPresetsCmd = &cobra.Command{
	Use:   "presets",
	Short: "List supported built-in provider presets",
	Args:  cobra.NoArgs,
	Run: func(cmd *cobra.Command, args []string) {
		for _, p := range provider.ListPresets() {
			cmd.Printf("%-12s  %-22s  %-10s  %s\n", p.ID, p.DisplayName, p.AuthKind, p.DefaultBaseURL)
		}
	},
}

var providerAddCodexCmd = &cobra.Command{
	Use:   "add-codex [email]",
	Short: "Add a ChatGPT/Codex account via browser OAuth (PKCE + multi-workspace)",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		email := ""
		if len(args) == 1 {
			email = strings.TrimSpace(args[0])
		}
		conn, err := provider.LoginCodexOAuth(cmd.Context(), provider.CodexLoginOptions{
			Email:         email,
			WorkspaceID:   codexWorkspaceOpt,
			Browser:       codexBrowserOpt,
			ProfileDir:    codexProfileOpt,
			Incognito:     codexIncognitoOpt,
			NoBrowserOpen: codexNoOpenOpt,
		}, cmd.OutOrStdout())
		if err != nil {
			return err
		}
		cmd.Printf("Codex bağlantısı kaydedildi:\n  ID:        %s\n  Email:     %s\n  Plan:      %s\n  Workspace: %s (%s)\n",
			conn.ID, conn.Email, conn.PlanType, conn.WorkspaceName, conn.WorkspaceID)
		if len(conn.Workspaces) > 1 {
			cmd.Printf("  Mevcut çalışma alanları (%d): %s\n", len(conn.Workspaces), formatWorkspaceList(conn.Workspaces))
		}
		return nil
	},
}

var providerImportCodexCLICmd = &cobra.Command{
	Use:   "import-codex-cli",
	Short: "Import active Codex CLI session from ~/.codex/auth.json",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		conn, err := provider.ImportCodexCLIAuth(cmd.Context())
		if err != nil {
			return err
		}
		cmd.Printf("Codex CLI oturumu içe aktarıldı: %s (workspace: %s)\n", conn.Label, conn.WorkspaceID)
		return nil
	},
}

var providerAddCmd = &cobra.Command{
	Use:   "add <preset|custom>",
	Short: "Add an OpenAI-compatible provider connection (openai, openrouter, deepseek, groq, ollama, custom...)",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		provID := strings.ToLower(strings.TrimSpace(args[0]))
		preset, known := provider.GetPreset(provID)
		if provID == "codex" {
			return fmt.Errorf("Codex OAuth için 'anti provider add-codex [email]' komutunu kullanın")
		}

		baseURL := strings.TrimRight(strings.TrimSpace(provAddBaseURL), "/")
		if baseURL == "" && known {
			baseURL = preset.DefaultBaseURL
		}
		if baseURL == "" {
			return fmt.Errorf("--base-url gerekli (ör. https://api.openai.com/v1 veya http://127.0.0.1:11434/v1)")
		}

		authType := string(provider.AuthAPIKey)
		if known && preset.AuthKind == provider.AuthNone && strings.TrimSpace(provAddToken) == "" {
			authType = string(provider.AuthNone)
		}

		var models []string
		if strings.TrimSpace(provAddModels) != "" {
			for _, m := range strings.Split(provAddModels, ",") {
				if t := strings.TrimSpace(m); t != "" {
					models = append(models, t)
				}
			}
		} else if known {
			models = append(models, preset.DefaultModels...)
		}

		label := strings.TrimSpace(provAddName)
		if label == "" {
			if known {
				label = preset.DisplayName
			} else {
				label = provID
			}
		}

		auth := &db.ConnectionAuth{}
		auth.StaticAuth = strings.TrimSpace(provAddToken)

		adapterID := "openai_compat"
		if known && strings.TrimSpace(preset.Adapter) != "" {
			adapterID = preset.Adapter
		}
		conn, err := db.UpsertProviderConnection(&db.ProviderConnection{
			ProviderID: provID,
			Adapter:    adapterID,
			Label:      label,
			BaseURL:    baseURL,
			AuthType:   authType,
			Models:     models,
			Priority:   provAddPriority,
			Enabled:    true,
			Auth:       auth,
		})
		if err != nil {
			return err
		}
		cmd.Printf("Sağlayıcı eklendi: %s [%s] -> %s\n", conn.Label, conn.ProviderID, conn.BaseURL)
		return nil
	},
}

var providerListCmd = &cobra.Command{
	Use:     "list",
	Aliases: []string{"ls"},
	Short:   "List configured provider connections",
	Args:    cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		conns, err := db.ListProviderConnections(provListFilter)
		if err != nil {
			return err
		}
		if provListJSON {
			enc := json.NewEncoder(cmd.OutOrStdout())
			enc.SetIndent("", "  ")
			return enc.Encode(conns)
		}
		if len(conns) == 0 {
			cmd.Println("Kayıtlı sağlayıcı bağlantısı yok. Başlamak için: anti provider add-codex | anti provider add openrouter ...")
			return nil
		}
		for _, c := range conns {
			state := "aktif"
			if !c.Enabled {
				state = "pasif"
			} else if c.IsInCooldown() {
				state = "cooldown"
			} else if c.Status != "" && c.Status != "active" {
				state = c.Status
			}
			ws := ""
			if c.WorkspaceID != "" {
				ws = fmt.Sprintf("  ws=%s", firstNonEmptyCmd(c.WorkspaceName, c.WorkspaceID))
			}
			cmd.Printf("%-10s  %-26s  %-8s  pri=%-3d  %-10s%s\n",
				c.ProviderID, c.Label, state, c.Priority, c.PlanType, ws)
		}
		return nil
	},
}

var providerWorkspacesCmd = &cobra.Command{
	Use:   "workspaces <id|email|label>",
	Short: "List (or --discover) available workspaces for a provider connection",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		conn, err := db.GetProviderConnection(args[0])
		if err != nil {
			return err
		}
		if wsDiscoverOpt && conn.ProviderID == "codex" {
			if _, dErr := provider.DiscoverCodexWorkspaces(cmd.Context(), conn, nil); dErr != nil {
				return dErr
			}
			conn, err = db.GetProviderConnection(conn.ID)
			if err != nil {
				return err
			}
		}
		if len(conn.Workspaces) == 0 {
			cmd.Printf("Aktif workspace: %s (%s)\n", conn.WorkspaceName, conn.WorkspaceID)
			return nil
		}
		for _, ws := range conn.Workspaces {
			mark := "[ ]"
			if ws.Enabled {
				mark = "[x]"
			}
			defMark := " "
			if ws.ID == conn.WorkspaceID {
				defMark = "*"
			}
			cmd.Printf("%s%s %-38s  %s (%s)\n", mark, defMark, ws.ID, firstNonEmptyCmd(ws.Name, "Workspace"), firstNonEmptyCmd(ws.PlanType, ws.Role))
		}
		return nil
	},
}

var providerSelectWorkspacesCmd = &cobra.Command{
	Use:   "select-workspaces <id|email|label>",
	Short: "Enable specific workspaces or --all on a single Codex OAuth connection",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		conn, err := db.GetProviderConnection(args[0])
		if err != nil {
			return err
		}
		if !wsSelectAll && strings.TrimSpace(wsSelectIDs) == "" {
			return fmt.Errorf("--all veya --ids ws1,ws2 belirtin")
		}
		updated, err := db.SetWorkspacesEnabled(conn.ID, splitCSV(wsSelectIDs), wsSelectAll, wsDefaultID)
		if err != nil {
			return err
		}
		enabledCount := 0
		for _, ws := range updated.Workspaces {
			if ws.Enabled {
				enabledCount++
			}
		}
		cmd.Printf("Çalışma alanları güncellendi (%s): %d/%d etkin\n", updated.Label, enabledCount, len(updated.Workspaces))
		return nil
	},
}

var providerSetWorkspaceCmd = &cobra.Command{
	Use:   "set-workspace <id|email|label> <workspace_id>",
	Short: "Select active workspace (ChatGPT-Account-ID) for a Codex connection",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		conn, err := db.GetProviderConnection(args[0])
		if err != nil {
			return err
		}
		wsID := strings.TrimSpace(args[1])
		wsName := wsID
		for _, ws := range conn.Workspaces {
			if ws.ID == wsID && ws.Name != "" {
				wsName = ws.Name
				break
			}
		}
		if err := db.UpdateConnectionWorkspace(conn.ID, wsID, wsName); err != nil {
			return err
		}
		cmd.Printf("Aktif çalışma alanı güncellendi: %s -> %s (%s)\n", conn.Label, wsName, wsID)
		return nil
	},
}

var providerRefreshCmd = &cobra.Command{
	Use:   "refresh <id|email|label>",
	Short: "Refresh OAuth credentials and live quota for a provider connection",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		conn, err := db.GetProviderConnection(args[0])
		if err != nil {
			return err
		}
		adapter, err := provider.GetAdapter(conn.Adapter)
		if err != nil {
			return err
		}
		if _, err := adapter.EnsureFreshAuth(cmd.Context(), conn); err != nil {
			return err
		}
		q, err := adapter.FetchQuota(cmd.Context(), conn)
		if err != nil {
			return err
		}
		if q != nil {
			_ = db.UpdateConnectionQuota(conn.ID, q, conn.PlanType)
		}
		if conn.Adapter == "codex_oauth" {
			if _, wErr := provider.RefreshCodexWorkspacesQuotas(cmd.Context(), conn, nil); wErr != nil {
				cmd.PrintErrf("Uyarı: çalışma alanı kotaları kısmen yenilenemedi: %v\n", wErr)
			}
		}
		models, err := adapter.DiscoverModels(cmd.Context(), conn)
		if err == nil && len(models) > 0 {
			var ids []string
			for _, m := range models {
				ids = append(ids, m.ID)
			}
			_ = db.UpdateConnectionModels(conn.ID, ids)
		}
		cmd.Printf("Yenilendi: %s (%s)\n", conn.Label, conn.ProviderID)
		return nil
	},
}

var providerTestCmd = &cobra.Command{
	Use:   "test <id|email|label>",
	Short: "Test connectivity and discover models for a provider connection",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		conn, err := db.GetProviderConnection(args[0])
		if err != nil {
			return err
		}
		adapter, err := provider.GetAdapter(conn.Adapter)
		if err != nil {
			return err
		}
		models, err := adapter.DiscoverModels(cmd.Context(), conn)
		if err != nil {
			return err
		}
		var ids []string
		for _, m := range models {
			ids = append(ids, m.ID)
		}
		if len(ids) > 0 {
			_ = db.UpdateConnectionModels(conn.ID, ids)
		}
		cmd.Printf("Bağlantı başarılı (%s): %d model bulundu.\n", conn.Label, len(models))
		return nil
	},
}

var providerRemoveCmd = &cobra.Command{
	Use:     "remove <id|email|label>",
	Aliases: []string{"rm"},
	Short:   "Remove a provider connection",
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		conn, err := db.GetProviderConnection(args[0])
		if err != nil {
			return err
		}
		if !provRemoveYes {
			return fmt.Errorf("silmek için -y/--yes ekleyin: %s (%s)", conn.Label, conn.ID)
		}
		if err := db.DeleteProviderConnection(conn.ID); err != nil {
			return err
		}
		cmd.Printf("Sağlayıcı bağlantısı silindi: %s\n", conn.Label)
		return nil
	},
}

var keyCmd = &cobra.Command{
	Use:   "key",
	Short: "Manage controlled local gateway API keys (anti_sk_...)",
}

var keyCreateCmd = &cobra.Command{
	Use:   "create",
	Short: "Create a new controlled local API key",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		if strings.TrimSpace(keyCreateName) == "" {
			return fmt.Errorf("--name zorunludur")
		}
		mode := strings.ToLower(strings.TrimSpace(keyCreateMode))
		switch mode {
		case "pinned", "sticky_drain", "quota_aware", "round_robin", "fallback":
		default:
			return fmt.Errorf("geçersiz --mode %q (pinned|sticky_drain|quota_aware|round_robin|fallback)", keyCreateMode)
		}

		pinnedConnID := ""
		if strings.TrimSpace(keyCreateConn) != "" {
			c, err := db.GetProviderConnection(keyCreateConn)
			if err != nil {
				return err
			}
			pinnedConnID = c.ID
		}

		plain, prefix, hash, err := apikey.GenerateKey()
		if err != nil {
			return err
		}

		rec, err := db.CreateAPIKey(&db.APIKeyRecord{
			Name:               keyCreateName,
			KeyPrefix:          prefix,
			KeyHash:            hash,
			RoutingMode:        mode,
			PinnedConnectionID: pinnedConnID,
			PinnedWorkspaceID:  strings.TrimSpace(keyCreateWorkspace),
			AllowedProviders:   splitCSV(keyCreateProviders),
			AllowedModels:      splitCSV(keyCreateModels),
			RPMLimit:           keyCreateRPM,
			DailyReqLimit:      keyCreateDailyLimit,
			MinQuotaPct:        keyCreateMinQuota,
			Enabled:            true,
		})
		if err != nil {
			return err
		}
		cmd.Printf("Yerel API anahtarı oluşturuldu (yalnızca şimdi gösterilir):\n  Name:    %s\n  Mode:    %s\n  RPM:     %d\n  Key:     %s\n",
			rec.Name, rec.RoutingMode, rec.RPMLimit, plain)
		return nil
	},
}

var keyListCmd = &cobra.Command{
	Use:     "list",
	Aliases: []string{"ls"},
	Short:   "List local gateway API keys",
	Args:    cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		keys, err := db.ListAPIKeys()
		if err != nil {
			return err
		}
		if keyListJSON {
			enc := json.NewEncoder(cmd.OutOrStdout())
			enc.SetIndent("", "  ")
			return enc.Encode(keys)
		}
		if len(keys) == 0 {
			cmd.Println("Yerel API anahtarı yok. Oluşturmak için: anti key create --name cursor --connection <id>")
			return nil
		}
		for _, k := range keys {
			st := "aktif"
			if !k.Enabled {
				st = "duraklatıldı"
			}
			cmd.Printf("%-18s  %-16s  %-11s  rpm=%-3d  minQuota=%d%%  %s\n",
				k.Name, k.KeyPrefix+"...", k.RoutingMode, k.RPMLimit, k.MinQuotaPct, st)
		}
		return nil
	},
}

var keyPauseCmd = &cobra.Command{
	Use:   "pause <id|name>",
	Short: "Pause a local API key",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		k, err := db.FindAPIKeyByIDOrName(args[0])
		if err != nil {
			return err
		}
		if err := db.SetAPIKeyEnabled(k.ID, false); err != nil {
			return err
		}
		cmd.Printf("API anahtarı duraklatıldı: %s\n", k.Name)
		return nil
	},
}

var keyResumeCmd = &cobra.Command{
	Use:   "resume <id|name>",
	Short: "Resume a paused local API key",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		k, err := db.FindAPIKeyByIDOrName(args[0])
		if err != nil {
			return err
		}
		if err := db.SetAPIKeyEnabled(k.ID, true); err != nil {
			return err
		}
		cmd.Printf("API anahtarı yeniden etkinleştirildi: %s\n", k.Name)
		return nil
	},
}

var keyRevokeCmd = &cobra.Command{
	Use:     "revoke <id|name>",
	Aliases: []string{"rm", "delete"},
	Short:   "Permanently delete a local API key",
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		k, err := db.FindAPIKeyByIDOrName(args[0])
		if err != nil {
			return err
		}
		if err := db.DeleteAPIKey(k.ID); err != nil {
			return err
		}
		cmd.Printf("API anahtarı iptal edildi: %s\n", k.Name)
		return nil
	},
}

var keyUsageCmd = &cobra.Command{
	Use:   "usage [id|name]",
	Short: "Show 24-hour proxy usage summary (optionally filtered by API key)",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		keyID := ""
		if len(args) == 1 {
			k, err := db.FindAPIKeyByIDOrName(args[0])
			if err != nil {
				return err
			}
			keyID = k.ID
		}
		sum, err := db.QueryProxyUsageSummary(time.Now().Add(-24*time.Hour).Unix(), keyID)
		if err != nil {
			return err
		}
		cmd.Printf("Son 24 Saat Kullanımı:\n  Toplam İstek: %d (Başarılı: %d, Hata: %d, 429: %d)\n  Token: %d prompt + %d completion\n  Ort. Gecikme: %d ms\n",
			sum.TotalRequests, sum.SuccessRequests, sum.ErrorRequests, sum.RateLimitedCount,
			sum.PromptTokens, sum.CompletionTokens, sum.AvgLatencyMS)
		return nil
	},
}

var proxyCmd = &cobra.Command{
	Use:   "proxy",
	Short: "Run and inspect the local OpenAI-compatible API gateway (127.0.0.1:20128)",
}

var proxyStartCmd = &cobra.Command{
	Use:   "start",
	Short: "Start the local OpenAI-compatible proxy in foreground",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		mgr := proxy.NewManager()
		if err := mgr.Start(proxyHostOpt, proxyPortOpt, proxyAllowNonLoop); err != nil {
			return err
		}
		st := mgr.Status()
		cmd.Printf("anti API Gateway dinliyor: %s (durdurmak için Ctrl+C)\n", st.BaseURL)

		ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		<-ctx.Done()

		shutCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		return mgr.Stop(shutCtx)
	},
}

var proxyStatusCmd = &cobra.Command{
	Use:   "status",
	Short: "Check whether the local API gateway is responding",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		host := strings.TrimSpace(proxyHostOpt)
		if host == "" {
			host = proxy.DefaultHost
		}
		port := proxyPortOpt
		if port <= 0 {
			port = proxy.DefaultPort
		}
		base := fmt.Sprintf("http://%s:%d/health", host, port)
		client := &http.Client{Timeout: 2 * time.Second}
		resp, err := client.Get(base)
		if err != nil {
			cmd.Printf("Gateway kapalı (%s erişilemiyor)\n", base)
			return nil
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
		cmd.Printf("Gateway çalışıyor (%d): %s\n", resp.StatusCode, strings.TrimSpace(string(body)))
		return nil
	},
}

var proxyTestCmd = &cobra.Command{
	Use:   "test",
	Short: "Send a small smoke test request through the local API gateway",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		if strings.TrimSpace(proxyTestKey) == "" {
			return fmt.Errorf("--key anti_sk_... gerekli")
		}
		base := strings.TrimRight(strings.TrimSpace(proxyTestBaseURL), "/")
		model := strings.TrimSpace(proxyTestModel)
		if model == "" {
			model = "codex/gpt-5.4"
		}
		payload, _ := json.Marshal(map[string]any{
			"model": model,
			"messages": []map[string]any{
				{"role": "user", "content": "Reply with OK."},
			},
		})
		req, err := http.NewRequestWithContext(cmd.Context(), http.MethodPost, base+"/chat/completions", bytes.NewReader(payload))
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(proxyTestKey))
		req.Header.Set("Content-Type", "application/json")

		resp, err := (&http.Client{Timeout: 45 * time.Second}).Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		if prov := resp.Header.Get("X-Anti-Provider"); prov != "" {
			cmd.Printf("Yönlendirilen: provider=%s model=%s workspace=%s fast_lane=%s\n",
				prov, resp.Header.Get("X-Anti-Model"), resp.Header.Get("X-Anti-Workspace"), resp.Header.Get("X-Anti-Fast-Lane"))
		}
		cmd.Printf("HTTP %d:\n%s\n", resp.StatusCode, string(body))
		if resp.StatusCode >= 400 {
			return fmt.Errorf("proxy test HTTP %d döndürdü", resp.StatusCode)
		}
		return nil
	},
}

var comboCmd = &cobra.Command{
	Use:   "combo",
	Short: "Manage 9Router-style named model combos (combo/<name>)",
}

var comboCreateCmd = &cobra.Command{
	Use:   "create",
	Short: "Create or update a named model combo chain",
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := db.EnsureStore(); err != nil {
			return err
		}
		var steps []db.ComboStep
		for _, item := range splitCSV(comboCreateSteps) {
			parts := strings.SplitN(item, "/", 2)
			if len(parts) != 2 {
				return fmt.Errorf("geçersiz adım %q (beklenen: provider/model[:role], örn. codex/gpt-5.4:code)", item)
			}
			provID := strings.TrimSpace(parts[0])
			modelPart := strings.TrimSpace(parts[1])
			role := ""
			if colonIdx := strings.LastIndex(modelPart, ":"); colonIdx > 0 {
				candidateRole := strings.ToLower(strings.TrimSpace(modelPart[colonIdx+1:]))
				switch candidateRole {
				case "plan", "code", "debug", "fast":
					role = candidateRole
					modelPart = strings.TrimSpace(modelPart[:colonIdx])
				}
			}
			steps = append(steps, db.ComboStep{
				ProviderID: provID,
				Model:      modelPart,
				Role:       role,
			})
		}
		saved, err := db.UpsertCombo(&db.ComboRecord{
			Name:        comboCreateName,
			Description: comboCreateDesc,
			Strategy:    comboCreateStrategy,
			Steps:       steps,
			Enabled:     true,
		})
		if err != nil {
			return err
		}
		cmd.Printf("Combo kaydedildi: combo/%s (%d adım)\n", saved.Name, len(saved.Steps))
		return nil
	},
}

var comboListCmd = &cobra.Command{
	Use:   "list",
	Short: "List configured model combos",
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := db.EnsureStore(); err != nil {
			return err
		}
		list, err := db.ListCombos()
		if err != nil {
			return err
		}
		if comboListJSON {
			b, _ := json.MarshalIndent(list, "", "  ")
			cmd.Println(string(b))
			return nil
		}
		if len(list) == 0 {
			cmd.Println("Henüz combo tanımlı değil. Oluşturmak için: anti combo create --name coding-pro --steps codex/gpt-5.4:code,antigravity/gemini-4-neon-high:fast")
			return nil
		}
		for _, c := range list {
			var parts []string
			for _, s := range c.Steps {
				parts = append(parts, s.ProviderID+"/"+s.Model)
			}
			cmd.Printf("combo/%-18s [%s] -> %s\n", c.Name, c.Strategy, strings.Join(parts, " -> "))
		}
		return nil
	},
}

var comboRemoveCmd = &cobra.Command{
	Use:   "remove <id-or-name>",
	Short: "Delete a model combo",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := db.EnsureStore(); err != nil {
			return err
		}
		if err := db.DeleteCombo(args[0]); err != nil {
			return err
		}
		cmd.Printf("Combo silindi: %s\n", args[0])
		return nil
	},
}

func splitCSV(raw string) []string {
	var out []string
	for _, part := range strings.Split(raw, ",") {
		if t := strings.TrimSpace(part); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func formatWorkspaceList(items []db.WorkspaceInfo) string {
	var parts []string
	for _, ws := range items {
		if ws.Name != "" {
			parts = append(parts, ws.Name+" ["+ws.ID+"]")
		} else {
			parts = append(parts, ws.ID)
		}
	}
	return strings.Join(parts, ", ")
}

func firstNonEmptyCmd(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}
