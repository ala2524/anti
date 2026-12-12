package db

import (
	"path/filepath"
	"strings"
	"sync"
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
	if err := SetConnectionCooldown(ws1.ID, 0, ""); err != nil {
		t.Fatalf("SetConnectionCooldown clear: %v", err)
	}
	cleared, _ := GetProviderConnection(ws1.ID)
	if cleared.Workspaces[1].IsInCooldown() {
		t.Fatalf("expected SetConnectionCooldown(0) to clear workspace cooldowns too: %#v", cleared.Workspaces)
	}
	if err := UpdateWorkspaceQuota(ws1.ID, "ws-personal", &Quota{Models: map[string]ModelQuota{"codex_5h": {Percentage: 88}}}, "plus"); err != nil {
		t.Fatalf("UpdateWorkspaceQuota: %v", err)
	}
	if err := UpdateConnectionWorkspace(ws1.ID, "ws-personal", ""); err != nil {
		t.Fatalf("UpdateConnectionWorkspace: %v", err)
	}
	switchedWS, _ := GetProviderConnection(ws1.ID)
	if switchedWS.WorkspaceID != "ws-personal" || switchedWS.Quota == nil || switchedWS.Quota.Models["codex_5h"].Percentage != 88 {
		t.Fatalf("expected UpdateConnectionWorkspace to sync quota from ws-personal, got %#v", switchedWS.Quota)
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

func TestWorkspaceRenameHideAndDelete(t *testing.T) {
	setupGatewayTestDB(t)

	conn, err := UpsertProviderConnection(&ProviderConnection{
		ProviderID:    "codex",
		Adapter:       "codex_oauth",
		Label:         "user@example.com",
		Email:         "user@example.com",
		WorkspaceID:   "ws-1",
		WorkspaceName: "Personal",
		Workspaces: []WorkspaceInfo{
			{ID: "ws-1", Name: "Personal", Enabled: true, IsDefault: true},
			{ID: "ws-2", Name: "Sop07", Enabled: true},
			{ID: "ws-3", Name: "Sop11", Enabled: false},
		},
		AuthType: "oauth_pkce",
		Enabled:  true,
		Auth:     &ConnectionAuth{AccessToken: "acc"},
	})
	if err != nil {
		t.Fatalf("UpsertProviderConnection: %v", err)
	}

	// Rename active workspace and verify active WorkspaceName updates and survives MergeWorkspaces.
	newName := "Ana Çalışma Alanı"
	updated, err := UpdateWorkspaceMeta(conn.ID, "ws-1", &newName, nil)
	if err != nil {
		t.Fatalf("UpdateWorkspaceMeta rename: %v", err)
	}
	if updated.WorkspaceName != newName || updated.Workspaces[0].Name != newName || !updated.Workspaces[0].CustomName {
		t.Fatalf("expected custom rename to stick, got %#v", updated)
	}

	merged := MergeWorkspaces(updated.Workspaces, []WorkspaceInfo{
		{ID: "ws-1", Name: "Personal", PlanType: "team"},
		{ID: "ws-4", Name: "Sop99", PlanType: "team"},
	})
	if merged[0].Name != newName {
		t.Fatalf("expected MergeWorkspaces to preserve custom name %q, got %q", newName, merged[0].Name)
	}

	// Hide ws-2 -> sets Hidden=true & Enabled=false, stays disabled even under SelectAll.
	hideTrue := true
	updated, err = UpdateWorkspaceMeta(conn.ID, "ws-2", nil, &hideTrue)
	if err != nil {
		t.Fatalf("UpdateWorkspaceMeta hide: %v", err)
	}
	if !updated.Workspaces[1].Hidden || updated.Workspaces[1].Enabled {
		t.Fatalf("expected hidden workspace to be disabled: %#v", updated.Workspaces[1])
	}
	updated, err = SetWorkspacesEnabled(conn.ID, nil, true, "")
	if err != nil {
		t.Fatalf("SetWorkspacesEnabled selectAll: %v", err)
	}
	if updated.Workspaces[1].Enabled {
		t.Fatalf("hidden workspace must remain disabled under select_all")
	}

	// Unhide ws-2.
	hideFalse := false
	updated, err = UpdateWorkspaceMeta(conn.ID, "ws-2", nil, &hideFalse)
	if err != nil {
		t.Fatalf("UpdateWorkspaceMeta unhide: %v", err)
	}
	if updated.Workspaces[1].Hidden {
		t.Fatalf("expected workspace to be unhidden: %#v", updated.Workspaces[1])
	}

	// Delete active workspace ws-1 -> should remove it and fall back active WorkspaceID.
	updated, err = DeleteWorkspace(conn.ID, "ws-1")
	if err != nil {
		t.Fatalf("DeleteWorkspace active: %v", err)
	}
	if len(updated.Workspaces) != 2 || updated.WorkspaceID != "ws-3" {
		t.Fatalf("expected ws-1 deleted and fallback to ws-3 (enabled non-hidden), got id=%q ws=%#v", updated.WorkspaceID, updated.Workspaces)
	}
}

func TestGatewayCombosCRUD(t *testing.T) {
	setupGatewayTestDB(t)

	created, err := UpsertCombo(&ComboRecord{
		Name:        "combo/coding-pro",
		Description: "Codex 5-WS then DeepSeek fallback",
		Strategy:    "priority_fallback",
		Steps: []ComboStep{
			{ProviderID: "codex", Model: "gpt-5.6-sol"},
			{ProviderID: "deepseek", Model: "deepseek-chat"},
		},
		Enabled: true,
	})
	if err != nil {
		t.Fatalf("UpsertCombo: %v", err)
	}
	if created.Name != "coding-pro" || len(created.Steps) != 2 {
		t.Fatalf("unexpected combo: %#v", created)
	}

	found, err := GetComboByIDOrName("combo/coding-pro")
	if err != nil || found.ID != created.ID {
		t.Fatalf("GetComboByIDOrName failed: %#v err=%v", found, err)
	}

	list, err := ListCombos()
	if err != nil || len(list) != 1 {
		t.Fatalf("ListCombos unexpected: %#v err=%v", list, err)
	}

	if err := DeleteCombo("coding-pro"); err != nil {
		t.Fatalf("DeleteCombo: %v", err)
	}
	list2, _ := ListCombos()
	if len(list2) != 0 {
		t.Fatalf("expected 0 combos after delete, got %d", len(list2))
	}
}

func TestConcurrentWorkspaceCooldownAndQuotaTx(t *testing.T) {
	setupGatewayTestDB(t)

	conn, err := UpsertProviderConnection(&ProviderConnection{
		ProviderID:  "codex",
		Adapter:     "codex_oauth",
		Label:       "concurrent@example.com",
		AuthType:    "oauth_pkce",
		WorkspaceID: "ws-1",
		Workspaces: []WorkspaceInfo{
			{ID: "ws-1", Name: "WS1", Enabled: true},
			{ID: "ws-2", Name: "WS2", Enabled: true},
		},
		Enabled: true,
	})
	if err != nil {
		t.Fatalf("UpsertProviderConnection: %v", err)
	}

	coolUntil := time.Now().Add(10 * time.Minute).Unix()
	var wg sync.WaitGroup
	wg.Add(2)
	var err1, err2 error
	go func() {
		defer wg.Done()
		for i := 0; i < 5; i++ {
			if e := SetWorkspaceCooldown(conn.ID, "ws-1", coolUntil, "429 rate limit"); e != nil {
				err1 = e
			}
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 5; i++ {
			if e := UpdateWorkspaceQuota(conn.ID, "ws-2", &Quota{UsageGroups: []QuotaGroup{{Name: "5h", Buckets: []QuotaBucket{{ID: "b1", Window: "5h", RemainingPct: 80}}}}}, "team"); e != nil {
				err2 = e
			}
		}
	}()
	wg.Wait()
	if err1 != nil || err2 != nil {
		t.Fatalf("concurrent workspace updates failed: err1=%v err2=%v", err1, err2)
	}

	got, err := GetProviderConnection(conn.ID)
	if err != nil {
		t.Fatalf("GetProviderConnection: %v", err)
	}
	if got.Workspaces[0].CooldownUntil != coolUntil || got.Workspaces[1].Quota == nil || len(got.Workspaces[1].Quota.UsageGroups) == 0 || got.Workspaces[1].Quota.UsageGroups[0].Buckets[0].RemainingPct != 80 {
		t.Fatalf("lost-update detected across concurrent workspace tx: %#v", got.Workspaces)
	}
}

func TestMergeObservedQuotaMonotonicAndWindowReset(t *testing.T) {
	now := time.Now().UTC()
	futureReset := now.Add(2 * time.Hour).Format(time.RFC3339)
	nextWindowReset := now.Add(5 * time.Hour).Format(time.RFC3339)
	pastReset := now.Add(-1 * time.Minute).Format(time.RFC3339)

	existing := &Quota{
		UsageGroups: []QuotaGroup{{
			Name: "Codex",
			Buckets: []QuotaBucket{
				{ID: "codex_5h", Window: "5h", UsedPct: 72, RemainingPct: 28, RemainingFraction: 0.28, ResetTime: futureReset},
				{ID: "codex_weekly", Window: "weekly", UsedPct: 40, RemainingPct: 60, RemainingFraction: 0.60, ResetTime: nextWindowReset},
			},
		}},
	}

	// 1. Out-of-order lower UsedPct within the same active window MUST NOT regress higher usage,
	//    and partial incoming snapshot without weekly MUST preserve existing weekly bucket.
	staleOutOrder := &Quota{
		UsageGroups: []QuotaGroup{{
			Name: "Codex",
			Buckets: []QuotaBucket{
				{ID: "codex_5h", Window: "5h", UsedPct: 55, RemainingPct: 45, RemainingFraction: 0.45, ResetTime: futureReset},
			},
		}},
	}
	merged1 := mergeObservedQuotaAt(existing, staleOutOrder, now)
	if len(merged1.UsageGroups[0].Buckets) != 2 {
		t.Fatalf("expected missing weekly bucket preserved, got %#v", merged1.UsageGroups[0].Buckets)
	}
	if merged1.UsageGroups[0].Buckets[0].UsedPct != 72 || merged1.UsageGroups[0].Buckets[0].RemainingPct != 28 {
		t.Fatalf("expected monotonic 72%% used / 28%% remaining kept, got %#v", merged1.UsageGroups[0].Buckets[0])
	}

	// 2. When existing window reset time has already passed, incoming fresh reading (even lower usage) replaces it.
	expiredExisting := &Quota{
		UsageGroups: []QuotaGroup{{
			Name: "Codex",
			Buckets: []QuotaBucket{
				{ID: "codex_5h", Window: "5h", UsedPct: 98, RemainingPct: 2, ResetTime: pastReset},
			},
		}},
	}
	freshAfterReset := &Quota{
		UsageGroups: []QuotaGroup{{
			Name: "Codex",
			Buckets: []QuotaBucket{
				{ID: "codex_5h", Window: "5h", UsedPct: 1, RemainingPct: 99, ResetTime: nextWindowReset},
			},
		}},
	}
	merged2 := mergeObservedQuotaAt(expiredExisting, freshAfterReset, now)
	if merged2.UsageGroups[0].Buckets[0].UsedPct != 1 || merged2.UsageGroups[0].Buckets[0].RemainingPct != 99 {
		t.Fatalf("expected expired window to reset cleanly to 1%% used / 99%% remaining, got %#v", merged2.UsageGroups[0].Buckets[0])
	}
}
