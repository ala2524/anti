package proxy

import (
	"testing"
	"time"

	"github.com/ala2524/anti/internal/api"
	"github.com/ala2524/anti/internal/db"
)

func TestAntigravityModelGroupQuotaRouting(t *testing.T) {
	setupProxyTestDB(t)

	agConn := db.ProviderConnection{
		ID:         "conn-ag-group",
		ProviderID: "antigravity",
		Adapter:    "antigravity_acp",
		Label:      "Google Antigravity",
		Enabled:    true,
		Status:     "healthy",
		Quota: &db.Quota{
			UsageGroups: []db.QuotaGroup{
				{
					Name: "Gemini Models",
					Buckets: []db.QuotaBucket{
						{ID: "gem_5h", Name: "Five Hour", Window: "5h", RemainingPct: 2},
						{ID: "gem_wk", Name: "Weekly", Window: "weekly", RemainingPct: 18},
					},
				},
				{
					Name: "Claude & GPT Models",
					Buckets: []db.QuotaBucket{
						{ID: "cl_5h", Name: "Five Hour", Window: "5h", RemainingPct: 100},
						{ID: "cl_wk", Name: "Weekly", Window: "weekly", RemainingPct: 100},
					},
				},
			},
		},
	}

	key := &db.APIKeyRecord{
		ID:          "key-ag-group",
		RoutingMode: "pinned",
		MinQuotaPct: 5,
		Enabled:     true,
	}

	// Gemini is at 2% < 5% -> Gemini request should be rejected.
	if _, err := SelectCandidates(key, "antigravity", "gemini-4-neon", []db.ProviderConnection{agConn}); err == nil {
		t.Fatalf("expected gemini-4-neon to be skipped when Gemini group is at 2%% (< 5%%)")
	}

	// Claude & GPT group is at 100% -> Claude request must remain eligible!
	cands, err := SelectCandidates(key, "antigravity", "claude-sonnet-5-5-medium", []db.ProviderConnection{agConn})
	if err != nil {
		t.Fatalf("expected claude-sonnet-5-5-medium to remain eligible when Claude & GPT group is at 100%%, got err: %v", err)
	}
	if len(cands) != 1 || cands[0].ID != agConn.ID {
		t.Fatalf("unexpected candidates: %#v", cands)
	}

	// Invert quotas: Claude at 1%, Gemini at 85% -> Claude skipped, Gemini eligible.
	agConn.Quota.UsageGroups[0].Buckets[0].RemainingPct = 85
	agConn.Quota.UsageGroups[0].Buckets[1].RemainingPct = 90
	agConn.Quota.UsageGroups[1].Buckets[0].RemainingPct = 1
	if _, err := SelectCandidates(key, "antigravity", "claude-opus-5-5-medium", []db.ProviderConnection{agConn}); err == nil {
		t.Fatalf("expected claude-opus-5-5-medium to be skipped when Claude & GPT group is at 1%%")
	}
	cands, err = SelectCandidates(key, "antigravity", "gemini-4-hydrogen", []db.ProviderConnection{agConn})
	if err != nil || len(cands) != 1 {
		t.Fatalf("expected gemini-4-hydrogen to stay eligible (85%%), got len=%d err=%v", len(cands), err)
	}
}

func TestSelectBestAntigravityAccount(t *testing.T) {
	now := time.Unix(1_760_000_000, 0)
	tok := func() *db.Token {
		return &db.Token{
			AccessToken:     "tok-access",
			RefreshToken:    "tok-refresh",
			ExpiryTimestamp: now.Add(time.Hour).Unix(),
		}
	}
	quotaPair := func(gemPct, claudePct int) *db.Quota {
		return &db.Quota{
			UsageGroups: []db.QuotaGroup{
				{Name: "Gemini Models", Buckets: []db.QuotaBucket{{Window: "5h", RemainingPct: gemPct}}},
				{Name: "Claude & GPT Models", Buckets: []db.QuotaBucket{{Window: "5h", RemainingPct: claudePct}}},
			},
		}
	}

	accounts := []db.Account{
		{ID: "active-1", Email: "active@example.com", Status: "healthy", Token: tok(), Quota: quotaPair(99, 99)},
		{ID: "blocked-2", Email: "blocked@example.com", Status: "blocked", Token: tok(), Quota: quotaPair(100, 100)},
		{ID: "val-3", Email: "val@example.com", Status: "validation_required", Token: tok(), Quota: quotaPair(100, 100)},
		{ID: "cool-4", Email: "cool@example.com", Status: "healthy", CooldownUntil: now.Add(time.Minute).Unix(), Token: tok(), Quota: quotaPair(100, 100)},
		{ID: "lowgem-5", Email: "lowgem@example.com", Status: "healthy", Token: tok(), Quota: quotaPair(3, 100)},
		{ID: "bestgem-6", Email: "bestgem@example.com", Status: "healthy", Token: tok(), Quota: quotaPair(88, 20)},
		{ID: "midgem-7", Email: "midgem@example.com", Status: "healthy", Token: tok(), Quota: quotaPair(60, 95)},
	}

	picked, score := selectBestAntigravityAccount(accounts, "active-1", "gemini-4-neon", 5, now)
	if picked == nil || picked.ID != "bestgem-6" || score != 88 {
		t.Fatalf("for gemini expected bestgem-6 (score 88), got %#v score=%d", picked, score)
	}

	// For a Claude model, lowgem-5 (100% Claude) and midgem-7 (95% Claude) should win over bestgem-6 (20% Claude).
	pickedClaude, cScore := selectBestAntigravityAccount(accounts, "active-1", "claude-sonnet-5-5-medium", 5, now)
	if pickedClaude == nil || pickedClaude.ID != "lowgem-5" || cScore != 100 {
		t.Fatalf("for claude expected lowgem-5 (score 100), got %#v score=%d", pickedClaude, cScore)
	}
}

func TestTryAutoSwitchAntigravityAccountAndHourlyCap(t *testing.T) {
	setupProxyTestDB(t)
	t.Setenv("ANTI_ANTIGRAVITY_AUTO_SWITCH", "")

	origNow := antigravityNowFn
	origWrite := antigravityWriteCredFn
	origClose := antigravityCloseACPFn
	origRefresh := antigravityRefreshTokenFn
	antigravitySwitchMu.Lock()
	antigravitySwitchTimes = nil
	antigravitySwitchMu.Unlock()
	t.Cleanup(func() {
		antigravityNowFn = origNow
		antigravityWriteCredFn = origWrite
		antigravityCloseACPFn = origClose
		antigravityRefreshTokenFn = origRefresh
		antigravitySwitchMu.Lock()
		antigravitySwitchTimes = nil
		antigravitySwitchMu.Unlock()
	})

	if AntigravityAutoSwitchEnabled() {
		t.Fatalf("expected antigravity auto-switch disabled by default")
	}
	if err := SetAntigravityAutoSwitchEnabled(true); err != nil {
		t.Fatalf("SetAntigravityAutoSwitchEnabled: %v", err)
	}
	if !AntigravityAutoSwitchEnabled() {
		t.Fatalf("expected antigravity auto-switch enabled after SetAntigravityAutoSwitchEnabled(true)")
	}

	fixedNow := time.Now().Truncate(time.Second)
	antigravityNowFn = func() time.Time { return fixedNow }
	antigravityRefreshTokenFn = func(rt string) (*api.TokenResponse, error) {
		return &api.TokenResponse{
			AccessToken:  "refreshed-" + rt,
			RefreshToken: rt,
			ExpiresIn:    3600,
		}, nil
	}

	var writtenEmails []string
	closeCount := 0
	antigravityWriteCredFn = func(tok *db.Token) error {
		writtenEmails = append(writtenEmails, tok.Email)
		return nil
	}
	antigravityCloseACPFn = func() { closeCount++ }

	seedAcc := func(email string, gemPct int) *db.Account {
		tok := &db.Token{
			Email:           email,
			AccessToken:     "tok-access-" + email,
			RefreshToken:    "tok-refresh-" + email,
			ExpiryTimestamp: fixedNow.Add(time.Hour).Unix(),
		}
		q := &db.Quota{
			UsageGroups: []db.QuotaGroup{
				{Name: "Gemini Models", Buckets: []db.QuotaBucket{{Window: "5h", RemainingPct: gemPct}}},
			},
		}
		if err := db.UpsertAccount(email, email, "", tok, q); err != nil {
			t.Fatalf("UpsertAccount %s: %v", email, err)
		}
		acc, err := db.FindAccount(email)
		if err != nil {
			t.Fatalf("FindAccount %s: %v", email, err)
		}
		return acc
	}

	acc1 := seedAcc("first@example.com", 2)
	_ = seedAcc("second@example.com", 95)
	_ = seedAcc("third@example.com", 75)
	_ = db.SetActiveForTarget("agy", acc1.ID)

	agConn, err := db.UpsertProviderConnection(&db.ProviderConnection{
		ProviderID: "antigravity",
		Adapter:    "antigravity_acp",
		Label:      "Google Antigravity",
		Enabled:    true,
		Status:     "healthy",
	})
	if err != nil {
		t.Fatalf("UpsertProviderConnection: %v", err)
	}

	// Switch 1: first -> second (95%)
	sw1, err := TryAutoSwitchAntigravityAccount(agConn.ID, "gemini-4-neon", 5)
	if err != nil || sw1.Email != "second@example.com" {
		t.Fatalf("switch 1 expected second@example.com, got sw=%v err=%v", sw1, err)
	}
	if db.GetActiveForTarget("agy") != sw1.ID {
		t.Fatalf("expected active agy updated to %s", sw1.ID)
	}
	if closeCount != 1 || len(writtenEmails) != 1 || writtenEmails[0] != "second@example.com" {
		t.Fatalf("unexpected write/close side effects: closeCount=%d written=%v", closeCount, writtenEmails)
	}

	// Switch 2 & Switch 3 allowed within hour (rotating remaining accounts above threshold)
	sw2, err := TryAutoSwitchAntigravityAccount(agConn.ID, "gemini-4-neon", 5)
	if err != nil || sw2.Email != "third@example.com" {
		t.Fatalf("switch 2 expected third@example.com, got sw=%v err=%v", sw2, err)
	}
	sw3, err := TryAutoSwitchAntigravityAccount(agConn.ID, "gemini-4-neon", 5)
	if err != nil || sw3.Email != "second@example.com" {
		t.Fatalf("switch 3 expected second@example.com, got sw=%v err=%v", sw3, err)
	}

	// Switch 4 within same hour must be blocked by 3/hr safety cap!
	if _, err := TryAutoSwitchAntigravityAccount(agConn.ID, "gemini-4-neon", 5); err == nil {
		t.Fatalf("expected 4th switch within 1h to fail hourly safety limit")
	}
}
