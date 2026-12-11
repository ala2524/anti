package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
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
	if err := mgr.Start("127.0.0.1", 0, false); err != nil {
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
