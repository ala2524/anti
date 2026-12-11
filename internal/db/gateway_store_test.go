package db

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func setupGatewayTestDB(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "cloud_accounts.db")
	t.Setenv("ANTI_DATA_DIR", dir)
	t.Setenv("ANTI_DB_PATH", dbPath)
	t.Setenv("AGM_DATA_DIR", "")
	t.Setenv("AGM_DB_PATH", "")
	t.Setenv("ANTIGRAVITY_AGENT_DIR", "")
	if err := EnsureStore(); err != nil {
		t.Fatalf("EnsureStore: %v", err)
	}
	return dbPath
}

func TestGatewayStoreEncryptionAndMultiWorkspace(t *testing.T) {
	dbPath := setupGatewayTestDB(t)

	// Existing Antigravity accounts table still works independently.
	if err := UpsertAccount("agm@example.com", "AGM User", "", &Token{
		AccessToken:     "agm-acc",
		RefreshToken:    "agm-ref",
		ExpiryTimestamp: time.Now().Add(time.Hour).Unix(),
	}, nil); err != nil {
		t.Fatalf("UpsertAccount: %v", err)
	}

	ws1, err := UpsertProviderConnection(&ProviderConnection{
		ProviderID:    "codex",
		Adapter:       "codex_oauth",
		Label:         "dev@example.com (Personal)",
		Email:         "dev@example.com",
		WorkspaceID:   "ws-personal",
		WorkspaceName: "Personal",
		Workspaces: []WorkspaceInfo{
			{ID: "ws-personal", Name: "Personal", PlanType: "plus", IsDefault: true},
			{ID: "ws-team", Name: "Acme Team", PlanType: "team"},
		},
		PlanType: "plus",
		AuthType: "oauth_pkce",
		Enabled:  true,
		Auth: &ConnectionAuth{
			AccessToken:  "codex-acc-1",
			RefreshToken: "codex-ref-1",
		},
	})
	if err != nil {
		t.Fatalf("UpsertProviderConnection ws1: %v", err)
	}

	ws2, err := UpsertProviderConnection(&ProviderConnection{
		ProviderID:    "codex",
		Adapter:       "codex_oauth",
		Label:         "dev@example.com (Acme Team)",
		Email:         "dev@example.com",
		WorkspaceID:   "ws-team",
		WorkspaceName: "Acme Team",
		Workspaces: []WorkspaceInfo{
			{ID: "ws-team", Name: "Acme Team", PlanType: "team", Enabled: true},
		},
		PlanType: "team",
		AuthType: "oauth_pkce",
		Enabled:  true,
		Auth: &ConnectionAuth{
			AccessToken:  "codex-acc-2",
			RefreshToken: "codex-ref-2",
		},
	})
	if err != nil {
		t.Fatalf("UpsertProviderConnection ws2: %v", err)
	}
	if ws1.ID != ws2.ID {
		t.Fatalf("expected same email codex upsert to share 1 connection ID (%s vs %s)", ws1.ID, ws2.ID)
	}

	// Verify secret_json is encrypted at rest in SQLite.
	conn, err := openSQLite(dbPath, false)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	var rawSecret string
	if err := conn.QueryRow(`SELECT secret_json FROM provider_connections WHERE id = ?`, ws1.ID).Scan(&rawSecret); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(rawSecret, "anti_enc_v1:") {
		t.Fatalf("expected anti_enc_v1 encryption prefix, got %q", rawSecret)
	}
	if strings.Contains(rawSecret, "codex-acc-2") {
		t.Fatalf("secret plaintext leaked in raw DB row")
	}

	// Verify single merged connection with decrypted latest token and multi-workspace selection/cooldown isolation.
	list, err := ListProviderConnections("codex")
	if err != nil {
		t.Fatalf("ListProviderConnections: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("expected 1 merged codex connection for same email, got %d", len(list))
	}
	if list[0].Auth == nil || list[0].Auth.AccessToken != "codex-acc-2" {
		t.Fatalf("expected decrypted access token, got %#v", list[0].Auth)
	}

	updated, err := SetWorkspacesEnabled(ws1.ID, []string{"ws-team"}, false, "ws-team")
	if err != nil {
		t.Fatalf("SetWorkspacesEnabled: %v", err)
	}
	if updated.WorkspaceID != "ws-team" || len(updated.Workspaces) != 2 || updated.Workspaces[0].Enabled || !updated.Workspaces[1].Enabled {
		t.Fatalf("unexpected workspace selection state: %#v", updated.Workspaces)
	}

	if err := SetWorkspaceCooldown(ws1.ID, "ws-team", time.Now().Add(time.Minute).Unix(), "429"); err != nil {
		t.Fatalf("SetWorkspaceCooldown: %v", err)
	}
	got, err := GetProviderConnection(ws1.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Workspaces[0].IsInCooldown() || !got.Workspaces[1].IsInCooldown() {
		t.Fatalf("expected isolated cooldown only on ws-team: %#v", got.Workspaces)
	}

	// Verify existing accounts table was unaffected.
	accs, err := ListAccounts()
	if err != nil || len(accs) != 1 || accs[0].Email != "agm@example.com" {
		t.Fatalf("antigravity accounts affected unexpectedly: %#v, err=%v", accs, err)
	}
}

func TestGatewayAPIKeysAndUsageLogs(t *testing.T) {
	setupGatewayTestDB(t)

	rec, err := CreateAPIKey(&APIKeyRecord{
		Name:               "cursor-work",
		KeyPrefix:          "anti_sk_demo12",
		KeyHash:            "hash-abc-123",
		RoutingMode:        "pinned",
		PinnedConnectionID: "conn-1",
		PinnedWorkspaceID:  "ws-1",
		AllowedProviders:   []string{"codex"},
		AllowedModels:      []string{"gpt-5.6-sol"},
		RPMLimit:           15,
		DailyReqLimit:      100,
		MinQuotaPct:        15,
		Enabled:            true,
	})
	if err != nil {
		t.Fatalf("CreateAPIKey: %v", err)
	}

	found, err := FindAPIKeyByHash("hash-abc-123")
	if err != nil {
		t.Fatalf("FindAPIKeyByHash: %v", err)
	}
	if found.ID != rec.ID || found.RPMLimit != 15 || found.MinQuotaPct != 15 {
		t.Fatalf("unexpected api key lookup result: %#v", found)
	}

	now := time.Now().Unix()
	_ = RecordProxyUsage(&ProxyUsageLog{
		Timestamp:        now - 10,
		APIKeyID:         rec.ID,
		ConnectionID:     "conn-1",
		ProviderID:       "codex",
		WorkspaceID:      "ws-1",
		Model:            "gpt-5.6-sol",
		Endpoint:         "/v1/chat/completions",
		StatusCode:       200,
		PromptTokens:     120,
		CompletionTokens: 80,
		LatencyMS:        450,
	})
	_ = RecordProxyUsage(&ProxyUsageLog{
		Timestamp:    now,
		APIKeyID:     rec.ID,
		ConnectionID: "conn-1",
		ProviderID:   "codex",
		WorkspaceID:  "ws-1",
		Model:        "gpt-5.6-sol",
		Endpoint:     "/v1/chat/completions",
		StatusCode:   429,
		LatencyMS:    50,
		ErrorCode:    "rate_limit",
	})

	cnt, err := CountAPIKeyDailyRequests(rec.ID, now-3600)
	if err != nil || cnt != 2 {
		t.Fatalf("expected daily count=2, got %d (err=%v)", cnt, err)
	}

	sum, err := QueryProxyUsageSummary(now-3600, rec.ID)
	if err != nil {
		t.Fatalf("QueryProxyUsageSummary: %v", err)
	}
	if sum.TotalRequests != 2 || sum.SuccessRequests != 1 || sum.RateLimitedCount != 1 || sum.PromptTokens != 120 {
		t.Fatalf("unexpected summary: %#v", sum)
	}

	if err := SetAPIKeyEnabled(rec.ID, false); err != nil {
		t.Fatalf("SetAPIKeyEnabled: %v", err)
	}
	found2, _ := FindAPIKeyByIDOrName("cursor-work")
	if found2.Enabled {
		t.Fatalf("expected key to be disabled")
	}
}
