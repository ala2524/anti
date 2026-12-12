package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ala2524/anti/internal/apikey"
	"github.com/ala2524/anti/internal/db"
	"github.com/ala2524/anti/internal/provider"
)

func setupProxyTestDB(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("ANTI_DATA_DIR", dir)
	t.Setenv("ANTI_DB_PATH", filepath.Join(dir, "cloud_accounts.db"))
	t.Setenv("AGM_DATA_DIR", "")
	t.Setenv("AGM_DB_PATH", "")
	t.Setenv("ANTIGRAVITY_AGENT_DIR", "")
	if err := db.EnsureStore(); err != nil {
		t.Fatalf("EnsureStore: %v", err)
	}
}

func TestProxyLoopbackSafetyAndStartStop(t *testing.T) {
	mgr := NewManager()
	if err := mgr.Start("0.0.0.0", 0, false); err == nil {
		t.Fatalf("expected non-loopback host to be refused")
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	freePort := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	if err := mgr.Start("127.0.0.1", freePort, false); err != nil {
		t.Fatalf("Start loopback failed: %v", err)
	}
	defer func() { _ = mgr.Stop(context.Background()) }()

	st := mgr.Status()
	if !st.Running || st.Port <= 0 || !strings.HasPrefix(st.BaseURL, "http://127.0.0.1:") {
		t.Fatalf("unexpected proxy status: %#v", st)
	}
	resp, err := http.Get("http://127.0.0.1:" + strings.TrimPrefix(st.BaseURL, "http://127.0.0.1:"))
	_ = resp
	_ = err
	healthResp, err := http.Get(strings.TrimSuffix(st.BaseURL, "/v1") + "/health")
	if err != nil {
		t.Fatalf("GET /health: %v", err)
	}
	_ = healthResp.Body.Close()
	if healthResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /health, got %d", healthResp.StatusCode)
	}
}

func TestProxyAuthRPMPinnedAndFallback(t *testing.T) {
	setupProxyTestDB(t)

	var codexCalls atomic.Int32
	var compatCalls atomic.Int32
	var forceCodex429 atomic.Bool

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/codex/responses":
			codexCalls.Add(1)
			if forceCodex429.Load() {
				w.Header().Set("Retry-After", "60")
				w.WriteHeader(http.StatusTooManyRequests)
				_, _ = io.WriteString(w, `{"error":{"code":"rate_limit_exceeded","message":"Too many requests"}}`)
				return
			}
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, "event: response.created\ndata: {\"type\":\"response.created\",\"response\":{\"id\":\"resp_1\"}}\n\n")
			_, _ = io.WriteString(w, "event: response.output_text.delta\ndata: {\"type\":\"response.output_text.delta\",\"delta\":\"Codex Reply\"}\n\n")
			_, _ = io.WriteString(w, "event: response.completed\ndata: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_1\",\"status\":\"completed\",\"usage\":{\"input_tokens\":8,\"output_tokens\":4,\"total_tokens\":12}}}\n\n")
			_, _ = io.WriteString(w, "data: [DONE]\n\n")
		case "/compat/v1/chat/completions":
			compatCalls.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":     "cmpl-fb",
				"object": "chat.completion",
				"choices": []map[string]any{
					{"index": 0, "message": map[string]any{"role": "assistant", "content": "Fallback Compat Reply"}, "finish_reason": "stop"},
				},
				"usage": map[string]any{"prompt_tokens": 6, "completion_tokens": 3, "total_tokens": 9},
			})
		}
	}))
	defer upstream.Close()

	// Seed 2 connections: Codex (priority 50) + OpenRouter compat (priority 100)
	codexConn, err := db.UpsertProviderConnection(&db.ProviderConnection{
		ProviderID:    "codex",
		Adapter:       "codex_oauth",
		Label:         "a@example.com",
		Email:         "a@example.com",
		WorkspaceID:   "ws-1",
		WorkspaceName: "Personal",
		Models:        []string{"gpt-5.6-sol"},
		Priority:      50,
		Enabled:       true,
		AuthType:      "oauth_pkce",
		Auth: &db.ConnectionAuth{
			AccessToken:     "acc-1",
			RefreshToken:    "ref-1",
			ExpiryTimestamp: time.Now().Add(time.Hour).Unix(),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	compatAuth := &db.ConnectionAuth{}
	compatAuth.StaticAuth = strings.Join([]string{"test", "compat"}, "-")
	compatConn, err := db.UpsertProviderConnection(&db.ProviderConnection{
		ProviderID: "openrouter",
		Adapter:    "openai_compat",
		Label:      "openrouter-backup",
		BaseURL:    upstream.URL + "/compat/v1",
		Models:     []string{"anthropic/claude-sonnet-4"},
		Priority:   100,
		Enabled:    true,
		AuthType:   "api_key",
		Auth:       compatAuth,
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = compatConn

	// Wire test adapters pointing at mock upstream
	codexAdapter := &provider.CodexAdapter{Client: upstream.Client()}
	compatAdapter := &provider.OpenAICompatAdapter{Client: upstream.Client()}
	_ = codexAdapter
	// Point Codex responses URL to mock via test-only proxy server adapter override:
	srvMgr := NewManager()
	srvMgr.adapterResolver = func(id string) (provider.Provider, error) {
		if id == "openai_compat" {
			return compatAdapter, nil
		}
		return provider.GetAdapter(id)
	}
	_ = codexConn

	// Create pinned key (RPM=2) and fallback key
	pinnedPlain, pinnedPfx, pinnedHash, _ := apikey.GenerateKey()
	_, err = db.CreateAPIKey(&db.APIKeyRecord{
		Name:               "pinned-key",
		KeyPrefix:          pinnedPfx,
		KeyHash:            pinnedHash,
		RoutingMode:        "pinned",
		PinnedConnectionID: codexConn.ID,
		AllowedProviders:   []string{"codex"},
		RPMLimit:           2,
		Enabled:            true,
	})
	if err != nil {
		t.Fatal(err)
	}

	fbPlain, fbPfx, fbHash, _ := apikey.GenerateKey()
	_, err = db.CreateAPIKey(&db.APIKeyRecord{
		Name:        "fallback-key",
		KeyPrefix:   fbPfx,
		KeyHash:     fbHash,
		RoutingMode: "fallback",
		RPMLimit:    10,
		Enabled:     true,
	})
	if err != nil {
		t.Fatal(err)
	}

	gw := httptest.NewServer(srvMgr.Handler())
	defer gw.Close()

	// 1. Missing auth returns 401
	res, err := http.Get(gw.URL + "/v1/models")
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without Bearer key, got %d", res.StatusCode)
	}

	// 2. /v1/models with pinned key only returns codex models
	req, _ := http.NewRequest(http.MethodGet, gw.URL+"/v1/models", nil)
	req.Header.Set("Authorization", "Bearer "+pinnedPlain)
	mResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	mBody, _ := io.ReadAll(mResp.Body)
	_ = mResp.Body.Close()
	if mResp.StatusCode != http.StatusOK || !strings.Contains(string(mBody), "codex/gpt-5.6-sol") || strings.Contains(string(mBody), "openrouter/") {
		t.Fatalf("unexpected /v1/models for pinned key: %d %s", mResp.StatusCode, mBody)
	}

	// 3. Fallback routing when primary connection is in cooldown (openrouter handles chat completions)
	_ = db.SetConnectionCooldown(codexConn.ID, time.Now().Add(2*time.Minute).Unix(), "test cooldown")
	chatBody := []byte(`{"model":"codex/gpt-5.6-sol","messages":[{"role":"user","content":"hi"}]}`)
	cReq, _ := http.NewRequest(http.MethodPost, gw.URL+"/v1/chat/completions", bytes.NewReader(chatBody))
	cReq.Header.Set("Authorization", "Bearer "+fbPlain)
	cReq.Header.Set("Content-Type", "application/json")
	cResp, err := http.DefaultClient.Do(cReq)
	if err != nil {
		t.Fatal(err)
	}
	cOut, _ := io.ReadAll(cResp.Body)
	_ = cResp.Body.Close()
	if cResp.StatusCode != http.StatusOK || !strings.Contains(string(cOut), "Fallback Compat Reply") || compatCalls.Load() != 1 {
		t.Fatalf("expected fallback to openrouter, got status=%d body=%s compatCalls=%d", cResp.StatusCode, cOut, compatCalls.Load())
	}

	// 4. Pinned key must NOT failover to openrouter when codexConn is in cooldown
	pReq, _ := http.NewRequest(http.MethodPost, gw.URL+"/v1/chat/completions", bytes.NewReader(chatBody))
	pReq.Header.Set("Authorization", "Bearer "+pinnedPlain)
	pReq.Header.Set("Content-Type", "application/json")
	pResp, err := http.DefaultClient.Do(pReq)
	if err != nil {
		t.Fatal(err)
	}
	_ = pResp.Body.Close()
	if pResp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 when pinned connection is in cooldown, got %d", pResp.StatusCode)
	}
}

func TestRouterQuotaAwareAndRoundRobinAndMinQuota(t *testing.T) {
	conns := []db.ProviderConnection{
		{
			ID:         "c1",
			ProviderID: "codex",
			Label:      "low-quota",
			Enabled:    true,
			Priority:   10,
			Quota: &db.Quota{
				UsageGroups: []db.QuotaGroup{{
					Name:    "Codex",
					Buckets: []db.QuotaBucket{{ID: "5h", RemainingPct: 8}},
				}},
			},
		},
		{
			ID:         "c2",
			ProviderID: "codex",
			Label:      "mid-quota",
			Enabled:    true,
			Priority:   20,
			Quota: &db.Quota{
				UsageGroups: []db.QuotaGroup{{
					Name:    "Codex",
					Buckets: []db.QuotaBucket{{ID: "5h", RemainingPct: 45}},
				}},
			},
		},
		{
			ID:         "c3",
			ProviderID: "codex",
			Label:      "high-quota",
			Enabled:    true,
			Priority:   30,
			Quota: &db.Quota{
				UsageGroups: []db.QuotaGroup{{
					Name:    "Codex",
					Buckets: []db.QuotaBucket{{ID: "5h", RemainingPct: 90}},
				}},
			},
		},
	}

	qaKey := &db.APIKeyRecord{RoutingMode: "quota_aware", MinQuotaPct: 10}
	cands, err := SelectCandidates(qaKey, "codex", "gpt-5.6-sol", conns)
	if err != nil {
		t.Fatalf("SelectCandidates quota_aware: %v", err)
	}
	if len(cands) != 2 || cands[0].ID != "c3" || cands[1].ID != "c2" {
		t.Fatalf("expected [c3, c2] with c1 filtered below 10%%, got %#v", cands)
	}

	rrKey := &db.APIKeyRecord{RoutingMode: "round_robin", MinQuotaPct: 10}
	first, _ := SelectCandidates(rrKey, "codex", "gpt-5.6-sol", conns)
	second, _ := SelectCandidates(rrKey, "codex", "gpt-5.6-sol", conns)
	if first[0].ID == second[0].ID {
		t.Fatalf("expected round_robin to rotate starting candidate, got %s twice", first[0].ID)
	}
}

type mockWorkspaceSwitchAdapter struct {
	failWS string
	seenWS []string
}

func (m *mockWorkspaceSwitchAdapter) AdapterID() string { return "codex_oauth" }
func (m *mockWorkspaceSwitchAdapter) EnsureFreshAuth(_ context.Context, conn *db.ProviderConnection) (*db.ConnectionAuth, error) {
	return conn.Auth, nil
}
func (m *mockWorkspaceSwitchAdapter) FetchQuota(_ context.Context, _ *db.ProviderConnection) (*db.Quota, error) {
	return nil, nil
}
func (m *mockWorkspaceSwitchAdapter) DiscoverModels(_ context.Context, _ *db.ProviderConnection) ([]provider.ModelInfo, error) {
	return nil, nil
}
func (m *mockWorkspaceSwitchAdapter) ExecuteResponses(_ context.Context, _ *db.ProviderConnection, _ []byte, _ string, _ bool) (*provider.StreamOrJSON, error) {
	return nil, nil
}
func (m *mockWorkspaceSwitchAdapter) ExecuteChat(_ context.Context, conn *db.ProviderConnection, _ []byte, _ string, _ bool) (*provider.StreamOrJSON, error) {
	m.seenWS = append(m.seenWS, conn.WorkspaceID)
	if conn.WorkspaceID == m.failWS {
		return nil, &provider.UpstreamError{
			ProviderID: "codex",
			StatusCode: http.StatusTooManyRequests,
			Code:       "rate_limit",
			Message:    "ws1 busy",
			RetryAfter: time.Minute,
		}
	}
	return &provider.StreamOrJSON{
		StatusCode:  http.StatusOK,
		ContentType: "application/json",
		JSONBody:    []byte(`{"id":"ok","object":"chat.completion","choices":[{"index":0,"message":{"role":"assistant","content":"WS-2 OK"},"finish_reason":"stop"}]}`),
	}, nil
}

func TestWorkspaceLevelCooldownIsolation(t *testing.T) {
	setupProxyTestDB(t)

	conn, err := db.UpsertProviderConnection(&db.ProviderConnection{
		ProviderID:  "codex",
		Adapter:     "codex_oauth",
		Label:       "outlook@example.com",
		Email:       "outlook@example.com",
		WorkspaceID: "ws-1",
		Workspaces: []db.WorkspaceInfo{
			{ID: "ws-1", Name: "Personal", Enabled: true, IsDefault: true},
			{ID: "ws-2", Name: "Team Alpha", Enabled: true},
		},
		Models:   []string{"gpt-5.6-sol"},
		Enabled:  true,
		AuthType: "oauth_pkce",
		Auth:     &db.ConnectionAuth{AccessToken: "tok-shared", RefreshToken: "ref-shared"},
	})
	if err != nil {
		t.Fatal(err)
	}

	plain, pfx, hash, _ := apikey.GenerateKey()
	_, err = db.CreateAPIKey(&db.APIKeyRecord{
		Name:               "pinned-account-pool",
		KeyPrefix:          pfx,
		KeyHash:            hash,
		RoutingMode:        "pinned",
		PinnedConnectionID: conn.ID,
		RPMLimit:           20,
		Enabled:            true,
	})
	if err != nil {
		t.Fatal(err)
	}

	mock := &mockWorkspaceSwitchAdapter{failWS: "ws-1"}
	mgr := NewManager()
	mgr.adapterResolver = func(string) (provider.Provider, error) { return mock, nil }
	gw := httptest.NewServer(mgr.Handler())
	defer gw.Close()

	reqBody := []byte(`{"model":"codex/gpt-5.6-sol","messages":[{"role":"user","content":"hi"}]}`)
	req, _ := http.NewRequest(http.MethodPost, gw.URL+"/v1/chat/completions", bytes.NewReader(reqBody))
	req.Header.Set("Authorization", "Bearer "+plain)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	out, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()

	if resp.StatusCode != http.StatusOK || !strings.Contains(string(out), "WS-2 OK") {
		t.Fatalf("expected failover to ws-2 within same pinned account, got %d %s", resp.StatusCode, out)
	}
	if len(mock.seenWS) != 2 || mock.seenWS[0] != "ws-1" || mock.seenWS[1] != "ws-2" {
		t.Fatalf("expected [ws-1 ws-2] attempts, got %v", mock.seenWS)
	}

	updated, _ := db.GetProviderConnection(conn.ID)
	if !updated.Workspaces[0].IsInCooldown() || updated.Workspaces[1].IsInCooldown() {
		t.Fatalf("expected only ws-1 in cooldown: %#v", updated.Workspaces)
	}
}

type mockConcurrencyQuotaAdapter struct {
	inFlight    atomic.Int32
	maxInFlight atomic.Int32
}

func (m *mockConcurrencyQuotaAdapter) AdapterID() string { return "codex_oauth" }
func (m *mockConcurrencyQuotaAdapter) EnsureFreshAuth(_ context.Context, conn *db.ProviderConnection) (*db.ConnectionAuth, error) {
	return conn.Auth, nil
}
func (m *mockConcurrencyQuotaAdapter) FetchQuota(_ context.Context, _ *db.ProviderConnection) (*db.Quota, error) {
	return nil, nil
}
func (m *mockConcurrencyQuotaAdapter) DiscoverModels(_ context.Context, _ *db.ProviderConnection) ([]provider.ModelInfo, error) {
	return nil, nil
}
func (m *mockConcurrencyQuotaAdapter) ExecuteResponses(_ context.Context, _ *db.ProviderConnection, _ []byte, _ string, _ bool) (*provider.StreamOrJSON, error) {
	return nil, nil
}
func (m *mockConcurrencyQuotaAdapter) ExecuteChat(_ context.Context, _ *db.ProviderConnection, _ []byte, _ string, _ bool) (*provider.StreamOrJSON, error) {
	cur := m.inFlight.Add(1)
	for {
		prev := m.maxInFlight.Load()
		if cur <= prev || m.maxInFlight.CompareAndSwap(prev, cur) {
			break
		}
	}
	time.Sleep(40 * time.Millisecond)
	m.inFlight.Add(-1)
	return &provider.StreamOrJSON{
		StatusCode:  http.StatusOK,
		ContentType: "application/json",
		JSONBody:    []byte(`{"id":"ok","object":"chat.completion","choices":[{"index":0,"message":{"role":"assistant","content":"OK"},"finish_reason":"stop"}]}`),
		ObservedQuota: &db.Quota{
			UsageGroups: []db.QuotaGroup{{
				Name:    "Codex",
				Buckets: []db.QuotaBucket{{ID: "codex_5h", Window: "5h", RemainingPct: 77, UsedPct: 23}},
			}},
			UpdatedAt: time.Now().UTC().Format(time.RFC3339),
		},
	}, nil
}

func TestPassiveQuotaPersistenceAndConcurrencyGuard(t *testing.T) {
	setupProxyTestDB(t)

	conn, err := db.UpsertProviderConnection(&db.ProviderConnection{
		ProviderID:  "codex",
		Adapter:     "codex_oauth",
		Label:       "guard@example.com",
		Email:       "guard@example.com",
		WorkspaceID: "ws-1",
		Workspaces: []db.WorkspaceInfo{
			{ID: "ws-1", Name: "Primary", Enabled: true, IsDefault: true},
		},
		Models:   []string{"gpt-5.6-sol"},
		Enabled:  true,
		AuthType: "oauth_pkce",
		Auth:     &db.ConnectionAuth{AccessToken: "tok", RefreshToken: "ref"},
	})
	if err != nil {
		t.Fatal(err)
	}
	plain, pfx, hash, _ := apikey.GenerateKey()
	_, err = db.CreateAPIKey(&db.APIKeyRecord{
		Name:        "burst-key",
		KeyPrefix:   pfx,
		KeyHash:     hash,
		RoutingMode: "pinned",
		RPMLimit:    60,
		Enabled:     true,
	})
	if err != nil {
		t.Fatal(err)
	}

	mock := &mockConcurrencyQuotaAdapter{}
	mgr := NewManager()
	mgr.codexMaxInFly = 2
	mgr.adapterResolver = func(string) (provider.Provider, error) { return mock, nil }
	gw := httptest.NewServer(mgr.Handler())
	defer gw.Close()

	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			reqBody := []byte(`{"model":"codex/gpt-5.6-sol","messages":[{"role":"user","content":"hi"}]}`)
			req, _ := http.NewRequest(http.MethodPost, gw.URL+"/v1/chat/completions", bytes.NewReader(reqBody))
			req.Header.Set("Authorization", "Bearer "+plain)
			req.Header.Set("Content-Type", "application/json")
			resp, rErr := http.DefaultClient.Do(req)
			if rErr != nil {
				t.Errorf("request failed: %v", rErr)
				return
			}
			_ = resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				t.Errorf("expected 200, got %d", resp.StatusCode)
			}
		}()
	}
	wg.Wait()

	if gotMax := mock.maxInFlight.Load(); gotMax > 2 {
		t.Fatalf("expected Codex concurrency capped at 2, observed %d", gotMax)
	}

	updated, _ := db.GetProviderConnection(conn.ID)
	if updated.Workspaces[0].Quota == nil || updated.Workspaces[0].Quota.UsageGroups[0].Buckets[0].RemainingPct != 77 {
		t.Fatalf("expected passive ObservedQuota persisted on ws-1 (77%%), got %#v", updated.Workspaces[0].Quota)
	}
}

func TestStickyDrainRoutingAndThresholdShift(t *testing.T) {
	ClearStickyChoices()
	t.Cleanup(ClearStickyChoices)

	mkQuota := func(pct int) *db.Quota {
		return &db.Quota{
			UsageGroups: []db.QuotaGroup{{
				Name:    "Codex",
				Buckets: []db.QuotaBucket{{ID: "codex_5h", Window: "5h", RemainingPct: pct}},
			}},
		}
	}

	conns := []db.ProviderConnection{
		{
			ID:         "conn-codex",
			ProviderID: "codex",
			Label:      "Main Codex",
			Enabled:    true,
			Priority:   10,
			Workspaces: []db.WorkspaceInfo{
				{ID: "ws-1", Name: "Sop07", Enabled: true, Quota: mkQuota(90)},
				{ID: "ws-2", Name: "Sop11", Enabled: true, Quota: mkQuota(85)},
				{ID: "ws-3", Name: "Sop32", Enabled: true, Quota: mkQuota(80)},
			},
		},
	}

	key := &db.APIKeyRecord{
		ID:          "key-sticky-1",
		RoutingMode: "sticky_drain",
		MinQuotaPct: 15,
	}

	// 1. First pick locks onto highest quota (ws-1 at 90%).
	cands, err := SelectCandidates(key, "codex", "gpt-5.6-sol", conns)
	if err != nil || len(cands) != 3 || cands[0].WorkspaceID != "ws-1" {
		t.Fatalf("expected initial sticky lock on ws-1, got %#v err=%v", cands, err)
	}

	// 2. ws-1 drops to 40% (below ws-2's 85%, but STILL above min_quota_pct=15%).
	// sticky_drain MUST stay locked on ws-1 instead of hopping to ws-2!
	conns[0].Workspaces[0].Quota = mkQuota(40)
	cands, err = SelectCandidates(key, "codex", "gpt-5.6-sol", conns)
	if err != nil || cands[0].WorkspaceID != "ws-1" {
		t.Fatalf("expected sticky_drain to stay on ws-1 at 40%%, got %s", cands[0].WorkspaceID)
	}

	// 3. ws-1 drops to 10% (below min_quota_pct=15%).
	// sticky_drain smoothly drains to ws-2 (85%) and updates lock!
	conns[0].Workspaces[0].Quota = mkQuota(10)
	cands, err = SelectCandidates(key, "codex", "gpt-5.6-sol", conns)
	if err != nil || len(cands) != 2 || cands[0].WorkspaceID != "ws-2" {
		t.Fatalf("expected smooth shift to ws-2 when ws-1 < 15%%, got %#v err=%v", cands, err)
	}
	_, lockedWS := GetStickyChoice(key.ID, "codex")
	if lockedWS != "ws-2" {
		t.Fatalf("expected sticky lock updated to ws-2, got %q", lockedWS)
	}
}

type mockComboAdapter struct {
	failCodex bool
	calls     []string
}

func (m *mockComboAdapter) AdapterID() string { return "mock_combo" }
func (m *mockComboAdapter) EnsureFreshAuth(_ context.Context, conn *db.ProviderConnection) (*db.ConnectionAuth, error) {
	return conn.Auth, nil
}
func (m *mockComboAdapter) FetchQuota(_ context.Context, _ *db.ProviderConnection) (*db.Quota, error) {
	return nil, nil
}
func (m *mockComboAdapter) DiscoverModels(_ context.Context, _ *db.ProviderConnection) ([]provider.ModelInfo, error) {
	return nil, nil
}
func (m *mockComboAdapter) ExecuteResponses(_ context.Context, _ *db.ProviderConnection, _ []byte, _ string, _ bool) (*provider.StreamOrJSON, error) {
	return nil, nil
}
func (m *mockComboAdapter) ExecuteChat(_ context.Context, conn *db.ProviderConnection, _ []byte, model string, _ bool) (*provider.StreamOrJSON, error) {
	m.calls = append(m.calls, conn.ProviderID+"/"+model+"@"+conn.WorkspaceID)
	if m.failCodex && conn.ProviderID == "codex" {
		return nil, &provider.UpstreamError{
			ProviderID: "codex",
			StatusCode: http.StatusTooManyRequests,
			Code:       "rate_limit",
			Message:    "codex exhausted",
			RetryAfter: time.Minute,
		}
	}
	return &provider.StreamOrJSON{
		StatusCode:  http.StatusOK,
		ContentType: "application/json",
		JSONBody:    []byte(`{"id":"ok","object":"chat.completion","choices":[{"index":0,"message":{"role":"assistant","content":"Combo Fallback OK"},"finish_reason":"stop"}]}`),
	}, nil
}

func TestProxyComboModelsAndMultiProviderFailover(t *testing.T) {
	setupProxyTestDB(t)
	ClearStickyChoices()
	t.Cleanup(ClearStickyChoices)

	_, err := db.UpsertProviderConnection(&db.ProviderConnection{
		ProviderID:  "codex",
		Adapter:     "codex_oauth",
		Label:       "Main Codex",
		Email:       "combo@example.com",
		WorkspaceID: "ws-1",
		Workspaces: []db.WorkspaceInfo{
			{ID: "ws-1", Name: "Sop07", Enabled: true},
			{ID: "ws-2", Name: "Sop11", Enabled: true},
		},
		Models:   []string{"gpt-5.6-sol"},
		Enabled:  true,
		AuthType: "oauth_pkce",
		Auth:     &db.ConnectionAuth{AccessToken: "tok"},
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.UpsertProviderConnection(&db.ProviderConnection{
		ProviderID: "deepseek",
		Adapter:    "openai_compat",
		Label:      "DeepSeek Backup",
		BaseURL:    "https://api.deepseek.com/v1",
		Models:     []string{"deepseek-chat"},
		Enabled:    true,
		AuthType:   "api_key",
		Auth:       &db.ConnectionAuth{StaticAuth: "ds-cred"},
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.UpsertCombo(&db.ComboRecord{
		Name:     "coding-pro",
		Strategy: "priority_fallback",
		Steps: []db.ComboStep{
			{ProviderID: "codex", Model: "gpt-5.6-sol"},
			{ProviderID: "deepseek", Model: "deepseek-chat"},
		},
		Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	plain, pfx, hash, _ := apikey.GenerateKey()
	_, err = db.CreateAPIKey(&db.APIKeyRecord{
		Name:        "combo-key",
		KeyPrefix:   pfx,
		KeyHash:     hash,
		RoutingMode: "sticky_drain",
		RPMLimit:    30,
		Enabled:     true,
	})
	if err != nil {
		t.Fatal(err)
	}

	mock := &mockComboAdapter{failCodex: true}
	mgr := NewManager()
	mgr.adapterResolver = func(string) (provider.Provider, error) { return mock, nil }
	gw := httptest.NewServer(mgr.Handler())
	defer gw.Close()

	// 1. /v1/models must expose combo/coding-pro
	mReq, _ := http.NewRequest(http.MethodGet, gw.URL+"/v1/models", nil)
	mReq.Header.Set("Authorization", "Bearer "+plain)
	mResp, err := http.DefaultClient.Do(mReq)
	if err != nil {
		t.Fatal(err)
	}
	mBody, _ := io.ReadAll(mResp.Body)
	_ = mResp.Body.Close()
	if mResp.StatusCode != http.StatusOK || !strings.Contains(string(mBody), `"combo/coding-pro"`) {
		t.Fatalf("expected combo/coding-pro in /v1/models, got %d %s", mResp.StatusCode, mBody)
	}

	// 2. Request combo/coding-pro -> drains both Codex workspaces (429), then seamlessly falls back to deepseek/deepseek-chat!
	reqBody := []byte(`{"model":"combo/coding-pro","messages":[{"role":"user","content":"hi"}]}`)
	req, _ := http.NewRequest(http.MethodPost, gw.URL+"/v1/chat/completions", bytes.NewReader(reqBody))
	req.Header.Set("Authorization", "Bearer "+plain)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	out, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(out), "Combo Fallback OK") {
		t.Fatalf("expected combo failover to deepseek, got %d %s", resp.StatusCode, out)
	}
	if len(mock.calls) != 3 || mock.calls[2] != "deepseek/deepseek-chat@" {
		t.Fatalf("expected 2 codex workspace attempts + 1 deepseek fallback, got %v", mock.calls)
	}
}

func TestSmartOrchestrateComplexityAndQuotaDownshift(t *testing.T) {
	ClearStickyChoices()
	t.Cleanup(ClearStickyChoices)

	steps := []db.ComboStep{
		{ProviderID: "codex", Model: "gpt-6.3-astra"},
		{ProviderID: "codex", Model: "gpt-6.2-sol"},
		{ProviderID: "codex", Model: "gpt-6.1-terra"},
		{ProviderID: "codex", Model: "gpt-6-luna"},
		{ProviderID: "deepseek", Model: "deepseek-v4-pro"},
	}

	mkConn := func(pct int) []db.ProviderConnection {
		return []db.ProviderConnection{{
			ID:         "c-codex",
			ProviderID: "codex",
			Enabled:    true,
			Workspaces: []db.WorkspaceInfo{{
				ID:      "ws-1",
				Enabled: true,
				Quota: &db.Quota{
					UsageGroups: []db.QuotaGroup{{
						Name:    "Codex",
						Buckets: []db.QuotaBucket{{ID: "codex_5h", Window: "5h", RemainingPct: pct}},
					}},
				},
			}},
		}}
	}

	key := &db.APIKeyRecord{ID: "k-smart", RoutingMode: "sticky_drain"}

	// 1. Short/simple prompt -> picks cheapest model (gpt-6-luna)
	lightBody := []byte(`{"model":"combo/coding-pro","messages":[{"role":"user","content":"Merhaba, şu değişken adını kısaca çevir"}]}`)
	lightOrder := OrderComboStepsForSmartOrchestration(steps, lightBody, mkConn(90), key)
	if lightOrder[0].Model != "gpt-6-luna" {
		t.Fatalf("expected light prompt to pick gpt-6-luna, got %s", lightOrder[0].Model)
	}
	if lightOrder[len(lightOrder)-1].ProviderID != "deepseek" {
		t.Fatalf("expected cross-provider fallback preserved at end, got %#v", lightOrder)
	}

	// 2. Heavy architecture/refactor prompt with healthy 90% quota -> picks flagship (gpt-6.3-astra)
	heavyBody := []byte(`{"model":"combo/coding-pro","reasoning_effort":"high","messages":[{"role":"user","content":"Design a distributed concurrency architecture and refactor this security migration plan with root cause analysis."}]}`)
	heavyOrder := OrderComboStepsForSmartOrchestration(steps, heavyBody, mkConn(90), key)
	if heavyOrder[0].Model != "gpt-6.3-astra" {
		t.Fatalf("expected heavy prompt at 90%% quota to pick gpt-6.3-astra, got %s", heavyOrder[0].Model)
	}

	// 3. Same heavy prompt when remaining quota drops to 30% (<40%) -> automatically downshifts to balanced (gpt-6.2-sol)
	downshiftOrder := OrderComboStepsForSmartOrchestration(steps, heavyBody, mkConn(30), key)
	if downshiftOrder[0].Model != "gpt-6.2-sol" {
		t.Fatalf("expected quota < 40%% downshift to gpt-6.2-sol, got %s", downshiftOrder[0].Model)
	}

	// 4. Same heavy prompt when remaining quota drops to 20% (<25%) -> downshifts to light (gpt-6-luna)
	lowQuotaOrder := OrderComboStepsForSmartOrchestration(steps, heavyBody, mkConn(20), key)
	if lowQuotaOrder[0].Model != "gpt-6-luna" {
		t.Fatalf("expected quota < 25%% downshift to gpt-6-luna, got %s", lowQuotaOrder[0].Model)
	}

	// 5. Explicit user-defined roles (plan / code / debug / fast) route directly to assigned models!
	roleSteps := []db.ComboStep{
		{ProviderID: "codex", Model: "gpt-6.3-astra", Role: "plan"},
		{ProviderID: "codex", Model: "gpt-6.2-sol", Role: "code"},
		{ProviderID: "codex", Model: "gpt-6.1-terra", Role: "debug"},
		{ProviderID: "codex", Model: "gpt-6-luna", Role: "fast"},
	}
	planReq := []byte(`{"model":"combo/coding-pro","messages":[{"role":"user","content":"Bu proje için kapsamlı mimari plan tasarla"}]}`)
	if got := OrderComboStepsForSmartOrchestration(roleSteps, planReq, mkConn(90), key)[0].Model; got != "gpt-6.3-astra" {
		t.Fatalf("expected plan intent -> gpt-6.3-astra, got %s", got)
	}
	debugReq := []byte(`{"model":"combo/coding-pro","messages":[{"role":"user","content":"Bu Go servisinde nil pointer panic error var, kök neden debug edip fix et"}]}`)
	if got := OrderComboStepsForSmartOrchestration(roleSteps, debugReq, mkConn(90), key)[0].Model; got != "gpt-6.1-terra" {
		t.Fatalf("expected debug intent -> gpt-6.1-terra, got %s", got)
	}
	codeReq := []byte(`{"model":"combo/coding-pro","messages":[{"role":"user","content":"Yeni bir HTTP endpoint fonksiyonu implement et ve unit test yaz"}]}`)
	if got := OrderComboStepsForSmartOrchestration(roleSteps, codeReq, mkConn(90), key)[0].Model; got != "gpt-6.2-sol" {
		t.Fatalf("expected code intent -> gpt-6.2-sol, got %s", got)
	}
	fastReq := []byte(`{"model":"combo/coding-pro","messages":[{"role":"user","content":"Şu cümleyi İngilizceye kısaca çevir"}]}`)
	if got := OrderComboStepsForSmartOrchestration(roleSteps, fastReq, mkConn(90), key)[0].Model; got != "gpt-6-luna" {
		t.Fatalf("expected fast intent -> gpt-6-luna, got %s", got)
	}
}

func TestExtractSSELineUsage(t *testing.T) {
	chatLine := `data: {"id":"cmpl-1","choices":[],"usage":{"prompt_tokens":1250,"completion_tokens":340,"total_tokens":1590}}`
	u := extractSSELineUsage(chatLine)
	if u == nil || u.PromptTokens != 1250 || u.CompletionTokens != 340 {
		t.Fatalf("expected chat SSE usage 1250/340, got %#v", u)
	}

	respLine := `data: {"type":"response.completed","response":{"id":"r1","usage":{"input_tokens":800,"output_tokens":210}}}`
	u2 := extractSSELineUsage(respLine)
	if u2 == nil || u2.PromptTokens != 800 || u2.CompletionTokens != 210 {
		t.Fatalf("expected responses SSE usage 800/210, got %#v", u2)
	}
}

func TestPinnedWorkspaceCooldownNeverBypassed(t *testing.T) {
	conns := []db.ProviderConnection{
		{
			ID:          "conn-codex",
			ProviderID:  "codex",
			Adapter:     "codex_oauth",
			Label:       "team",
			Enabled:     true,
			Status:      "active",
			WorkspaceID: "ws-1",
			Workspaces: []db.WorkspaceInfo{
				{
					ID:            "ws-1",
					Name:          "WS1",
					Enabled:       true,
					CooldownUntil: time.Now().Add(5 * time.Minute).Unix(),
				},
			},
		},
	}
	pinnedKey := &db.APIKeyRecord{
		ID:                 "key-pinned-ws1",
		RoutingMode:        "pinned",
		PinnedConnectionID: "conn-codex",
		PinnedWorkspaceID:  "ws-1",
	}
	cands, err := SelectCandidates(pinnedKey, "codex", "gpt-6.2-sol", conns)
	if err == nil || len(cands) > 0 {
		t.Fatalf("expected pinned cooled-down workspace to be rejected, got cands=%#v err=%v", cands, err)
	}
}

func TestMultiProviderSmartOrchestrationAndGemini4Pricing(t *testing.T) {
	ClearStickyChoices()
	t.Cleanup(ClearStickyChoices)

	// Multi-provider pool (1 step per provider/model mix: heavy antigravity vs lighter codex)
	steps := []db.ComboStep{
		{ProviderID: "antigravity", Model: "gemini-4-hydrogen-high"},
		{ProviderID: "codex", Model: "gpt-5-mini"},
	}
	conns := []db.ProviderConnection{
		{ID: "c-anti", ProviderID: "antigravity", Enabled: true, Status: "active"},
		{ID: "c-codex", ProviderID: "codex", Enabled: true, Status: "active"},
	}
	key := &db.APIKeyRecord{ID: "k-multi", RoutingMode: "sticky_drain"}

	lightReq := []byte(`{"model":"combo/multi","messages":[{"role":"user","content":"Merhaba, şu kelimeyi çevir"}]}`)
	lightOut := OrderComboStepsForSmartOrchestration(steps, lightReq, conns, key)
	if lightOut[0].Model != "gpt-5-mini" {
		t.Fatalf("expected multi-provider light request to pick gpt-5-mini, got %+v", lightOut)
	}

	heavyReq := []byte(`{"model":"combo/multi","reasoning_effort":"xhigh","messages":[{"role":"user","content":"Design a distributed transaction security architecture and migration roadmap."}]}`)
	heavyOut := OrderComboStepsForSmartOrchestration(steps, heavyReq, conns, key)
	if heavyOut[0].Model != "gemini-4-hydrogen-high" {
		t.Fatalf("expected multi-provider heavy/xhigh request to pick gemini-4-hydrogen-high, got %+v", heavyOut)
	}

	// Verify explicit cross-provider roles also route accurately even with large system prompts.
	bigSys := strings.Repeat("Rule line for workspace context.\n", 40)
	roleSteps := []db.ComboStep{
		{ProviderID: "antigravity", Model: "gemini-4-hydrogen-high", Role: "plan"},
		{ProviderID: "codex", Model: "gpt-5.4", Role: "code"},
		{ProviderID: "antigravity", Model: "gemini-4-carbon-low", Role: "fast"},
	}
	fastWithBigSys := []byte(`{"model":"combo/multi","messages":[{"role":"system","content":"` + strings.ReplaceAll(bigSys, "\n", `\n`) + `"},{"role":"user","content":"Merhaba kısaca çevir"}]}`)
	fastRoleOut := OrderComboStepsForSmartOrchestration(roleSteps, fastWithBigSys, conns, key)
	if fastRoleOut[0].Model != "gemini-4-carbon-low" {
		t.Fatalf("expected user-short prompt with large system prompt to pick fast role gemini-4-carbon-low, got %+v", fastRoleOut)
	}
}

func TestProxyMaxBytesReaderAndRoutingHeaders(t *testing.T) {
	setupProxyTestDB(t)

	mgr := NewManager()
	mgr.adapterResolver = func(id string) (provider.Provider, error) {
		return &fakeHeaderProxyAdapter{}, nil
	}

	if _, err := db.UpsertProviderConnection(&db.ProviderConnection{
		ID:         "conn-hdr",
		ProviderID: "antigravity",
		Adapter:    "antigravity_acp",
		Label:      "Antigravity",
		Enabled:    true,
		Status:     "active",
		Models:     []string{"gemini-4-neon-high"},
	}); err != nil {
		t.Fatalf("seed conn: %v", err)
	}
	rawKey, keyPfx, keyHash, err := apikey.GenerateKey()
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	if _, err := db.CreateAPIKey(&db.APIKeyRecord{
		Name:        "hdr-test",
		KeyPrefix:   keyPfx,
		KeyHash:     keyHash,
		RoutingMode: "sticky_drain",
		RPMLimit:    60,
		Enabled:     true,
	}); err != nil {
		t.Fatalf("create key: %v", err)
	}
	h := mgr.Handler()

	// 1. Oversized request (> maxProxyReqBytes) returns 413 Payload Too Large.
	bigBody := bytes.Repeat([]byte("a"), maxProxyReqBytes+128)
	reqBig := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(bigBody))
	reqBig.Header.Set("Authorization", "Bearer "+rawKey)
	recBig := httptest.NewRecorder()
	h.ServeHTTP(recBig, reqBig)
	if recBig.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413 RequestEntityTooLarge for oversized body, got %d (%s)", recBig.Code, recBig.Body.String())
	}

	// 2. Successful response carries X-Anti-Provider and X-Anti-Model routing headers.
	reqOK := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"antigravity/gemini-4-neon-high","messages":[{"role":"user","content":"hi"}]}`))
	reqOK.Header.Set("Authorization", "Bearer "+rawKey)
	recOK := httptest.NewRecorder()
	h.ServeHTTP(recOK, reqOK)
	if recOK.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d (%s)", recOK.Code, recOK.Body.String())
	}
	if recOK.Header().Get("X-Anti-Provider") != "antigravity" || recOK.Header().Get("X-Anti-Model") != "gemini-4-neon-high" {
		t.Fatalf("expected X-Anti-Provider=antigravity & X-Anti-Model=gemini-4-neon-high, got provider=%q model=%q",
			recOK.Header().Get("X-Anti-Provider"), recOK.Header().Get("X-Anti-Model"))
	}
}

type fakeHeaderProxyAdapter struct{}

func (f *fakeHeaderProxyAdapter) AdapterID() string { return "antigravity_acp" }
func (f *fakeHeaderProxyAdapter) EnsureFreshAuth(context.Context, *db.ProviderConnection) (*db.ConnectionAuth, error) {
	return &db.ConnectionAuth{}, nil
}
func (f *fakeHeaderProxyAdapter) FetchQuota(context.Context, *db.ProviderConnection) (*db.Quota, error) {
	return nil, nil
}
func (f *fakeHeaderProxyAdapter) DiscoverModels(context.Context, *db.ProviderConnection) ([]provider.ModelInfo, error) {
	return nil, nil
}
func (f *fakeHeaderProxyAdapter) ExecuteResponses(context.Context, *db.ProviderConnection, []byte, string, bool) (*provider.StreamOrJSON, error) {
	return f.ExecuteChat(context.Background(), nil, nil, "gemini-4-neon-high", false)
}
func (f *fakeHeaderProxyAdapter) ExecuteChat(_ context.Context, _ *db.ProviderConnection, _ []byte, model string, _ bool) (*provider.StreamOrJSON, error) {
	return &provider.StreamOrJSON{
		StatusCode:  http.StatusOK,
		ContentType: "application/json",
		IsStream:    false,
		JSONBody:    []byte(`{"id":"chatcmpl-hdr","object":"chat.completion","model":"` + model + `","choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}]}`),
	}, nil
}

func TestQuotaShieldExpiredResetAutoRecoveryAndPreExhaustionFloor(t *testing.T) {
	setupProxyTestDB(t)
	ClearStickyChoices()
	t.Cleanup(ClearStickyChoices)

	now := time.Now().UTC()
	expiredReset := now.Add(-2 * time.Minute).Format(time.RFC3339)
	activeReset := now.Add(2 * time.Hour).Format(time.RFC3339)

	conns := []db.ProviderConnection{
		{
			ID:         "c-near-exhausted",
			ProviderID: "codex",
			Adapter:    "codex_oauth",
			Label:      "codex-low",
			Enabled:    true,
			Status:     "active",
			Workspaces: []db.WorkspaceInfo{
				{
					ID:      "ws-low-active",
					Name:    "Near Limit",
					Enabled: true,
					Quota: &db.Quota{UsageGroups: []db.QuotaGroup{{
						Name:    "Codex",
						Buckets: []db.QuotaBucket{{ID: "codex_5h", Window: "5h", RemainingPct: 3, UsedPct: 97, ResetTime: activeReset}},
					}}},
				},
				{
					ID:      "ws-expired-recovered",
					Name:    "Reset Done",
					Enabled: true,
					Quota: &db.Quota{UsageGroups: []db.QuotaGroup{{
						Name:    "Codex",
						Buckets: []db.QuotaBucket{{ID: "codex_5h", Window: "5h", RemainingPct: 1, UsedPct: 99, ResetTime: expiredReset}},
					}}},
				},
			},
		},
	}

	// Even with key MinQuotaPct=0, PreExhaustionFloorPct (default 5%) protects ws-low-active (3% remaining),
	// while ws-expired-recovered auto-recovers to 100% because its reset_time already passed!
	key := &db.APIKeyRecord{ID: "k-shield", RoutingMode: "sticky_drain", MinQuotaPct: 0}
	cands, err := SelectCandidates(key, "codex", "gpt-5.4", conns)
	if err != nil {
		t.Fatalf("SelectCandidates failed: %v", err)
	}
	if len(cands) != 1 || cands[0].WorkspaceID != "ws-expired-recovered" {
		t.Fatalf("expected only recovered ws-expired-recovered (ws-low-active shielded at 3%% < 5%%), got %#v", cands)
	}

	// Setting ANTI_QUOTA_SHIELD_PCT=0 disables the global reserve floor.
	t.Setenv("ANTI_QUOTA_SHIELD_PCT", "0")
	candsAll, err := SelectCandidates(key, "codex", "gpt-5.4", conns)
	if err != nil || len(candsAll) != 2 {
		t.Fatalf("expected both workspaces when shield=0, got len=%d err=%v", len(candsAll), err)
	}
}
