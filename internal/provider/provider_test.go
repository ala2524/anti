package provider

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ala2524/anti/internal/db"
)

func setupProviderTestDB(t *testing.T) {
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

func makeTestJWT(t *testing.T, claims map[string]any) string {
	t.Helper()
	hdr := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","typ":"JWT"}`))
	bodyBytes, err := json.Marshal(claims)
	if err != nil {
		t.Fatal(err)
	}
	body := base64.RawURLEncoding.EncodeToString(bodyBytes)
	return hdr + "." + body + ".sig"
}

func TestRegistryPresetsAndAdapters(t *testing.T) {
	presets := ListPresets()
	if len(presets) < 10 {
		t.Fatalf("expected >= 10 presets, got %d", len(presets))
	}
	if presets[0].ID != "codex" {
		t.Fatalf("expected codex preset first, got %q", presets[0].ID)
	}
	if _, ok := GetPreset("openrouter"); !ok {
		t.Fatalf("expected openrouter preset to exist")
	}
	if _, err := GetAdapter("codex_oauth"); err != nil {
		t.Fatalf("GetAdapter codex_oauth: %v", err)
	}
	if _, err := GetAdapter("openai_compat"); err != nil {
		t.Fatalf("GetAdapter openai_compat: %v", err)
	}
}

func TestPKCEAndExtractCodexClaims(t *testing.T) {
	v, ch, st, err := GeneratePKCE()
	if err != nil {
		t.Fatal(err)
	}
	if v == "" || ch == "" || st == "" || v == ch {
		t.Fatalf("invalid PKCE output")
	}

	authURL := BuildCodexAuthorizeURL("http://localhost:1455/auth/callback", st, ch, "user@example.com")
	if !strings.Contains(authURL, "login_hint=user%40example.com") || !strings.Contains(authURL, "id_token_add_organizations=true") {
		t.Fatalf("unexpected authorize url: %s", authURL)
	}

	idTok := makeTestJWT(t, map[string]any{
		"email": "coder@example.com",
		"https://api.openai.com/auth": map[string]any{
			"chatgpt_account_id": "org-personal",
			"chatgpt_plan_type":  "plus",
			"organizations": []map[string]any{
				{"id": "org-personal", "title": "Personal", "role": "owner", "is_default": true},
				{"id": "org-team", "title": "Acme Team", "role": "member", "is_default": false},
			},
		},
	})
	claims := ExtractCodexClaims(idTok, "")
	if claims.Email != "coder@example.com" || claims.ChatGPTAccountID != "org-personal" || claims.PlanType != "plus" {
		t.Fatalf("unexpected claims: %#v", claims)
	}
	if len(claims.Workspaces) != 2 || claims.Workspaces[1].Name != "Acme Team" {
		t.Fatalf("expected 2 workspaces, got %#v", claims.Workspaces)
	}
}

func TestSingleFlightCodexRefresh(t *testing.T) {
	setupProviderTestDB(t)

	origTokenURL := codexTokenURLFn
	t.Cleanup(func() { codexTokenURLFn = origTokenURL })

	var refreshCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := refreshCalls.Add(1)
		time.Sleep(30 * time.Millisecond)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token":  "fresh-acc",
			"refresh_token": "fresh-ref",
			"expires_in":    3600,
			"call":          n,
		})
	}))
	defer srv.Close()
	codexTokenURLFn = func() string { return srv.URL }

	saved, err := db.UpsertProviderConnection(&db.ProviderConnection{
		ProviderID:  "codex",
		Adapter:     "codex_oauth",
		Label:       "refresh-test",
		Email:       "refresh@example.com",
		WorkspaceID: "ws-1",
		AuthType:    "oauth_pkce",
		Enabled:     true,
		Auth: &db.ConnectionAuth{
			AccessToken:     "old-acc",
			RefreshToken:    "old-ref",
			ExpiryTimestamp: time.Now().Add(2 * time.Minute).Unix(), // within 10m lead
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c := *saved
			authCopy := *saved.Auth
			c.Auth = &authCopy
			auth, err := EnsureFreshCodexAuth(context.Background(), &c, srv.Client())
			if err != nil {
				t.Errorf("EnsureFreshCodexAuth: %v", err)
				return
			}
			if auth.AccessToken != "fresh-acc" || auth.RefreshToken != "fresh-ref" {
				t.Errorf("unexpected auth: %#v", auth)
			}
		}()
	}
	wg.Wait()

	if got := refreshCalls.Load(); got != 1 {
		t.Fatalf("expected single-flight refresh to call upstream once, got %d", got)
	}
}

func TestCodexUsageAndExecutionAndTranslation(t *testing.T) {
	setupProviderTestDB(t)

	origUsageURL := codexUsageURLFn
	origRespURL := codexResponsesURLFn
	t.Cleanup(func() {
		codexUsageURLFn = origUsageURL
		codexResponsesURLFn = origRespURL
	})

	var gotAccountHeader string
	var gotOriginator string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/wham/usage":
			gotAccountHeader = r.Header.Get("ChatGPT-Account-ID")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"plan_type": "pro",
				"rate_limit": map[string]any{
					"primary_window": map[string]any{
						"used_percent": 25.0,
						"reset_at":     1800000000.0,
					},
					"secondary_window": map[string]any{
						"used_percent": 40.0,
						"reset_at":     1800500000.0,
					},
				},
			})
		case "/codex/responses":
			gotAccountHeader = r.Header.Get("ChatGPT-Account-ID")
			gotOriginator = r.Header.Get("originator")
			raw, _ := io.ReadAll(r.Body)
			if strings.Contains(string(raw), `"mode":"overload"`) {
				w.Header().Set("Content-Type", "text/event-stream")
				_, _ = io.WriteString(w, "event: response.created\ndata: {\"type\":\"response.created\",\"response\":{\"id\":\"resp_1\"}}\n\n")
				_, _ = io.WriteString(w, "event: error\ndata: {\"type\":\"error\",\"error\":{\"code\":\"server_is_overloaded\",\"message\":\"Overloaded\"}}\n\n")
				return
			}
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, "event: response.created\ndata: {\"type\":\"response.created\",\"response\":{\"id\":\"resp_ok\"}}\n\n")
			_, _ = io.WriteString(w, "event: response.output_text.delta\ndata: {\"type\":\"response.output_text.delta\",\"delta\":\"Hello \"}\n\n")
			_, _ = io.WriteString(w, "event: response.output_text.delta\ndata: {\"type\":\"response.output_text.delta\",\"delta\":\"Codex!\"}\n\n")
			_, _ = io.WriteString(w, "event: response.completed\ndata: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_ok\",\"status\":\"completed\",\"usage\":{\"input_tokens\":10,\"output_tokens\":5,\"total_tokens\":15}}}\n\n")
			_, _ = io.WriteString(w, "data: [DONE]\n\n")
		}
	}))
	defer srv.Close()
	codexUsageURLFn = func() string { return srv.URL + "/wham/usage" }
	codexResponsesURLFn = func() string { return srv.URL + "/codex/responses" }

	conn := &db.ProviderConnection{
		ID:          "conn-codex-1",
		ProviderID:  "codex",
		Adapter:     "codex_oauth",
		WorkspaceID: "ws-team-42",
		Auth: &db.ConnectionAuth{
			AccessToken:     "tok-ok",
			RefreshToken:    "ref-ok",
			ExpiryTimestamp: time.Now().Add(time.Hour).Unix(),
		},
	}

	adapter := &CodexAdapter{Client: srv.Client()}
	q, err := adapter.FetchQuota(context.Background(), conn)
	if err != nil {
		t.Fatalf("FetchQuota: %v", err)
	}
	if conn.PlanType != "pro" || len(q.UsageGroups) == 0 || len(q.UsageGroups[0].Buckets) != 2 {
		t.Fatalf("unexpected quota: plan=%s q=%#v", conn.PlanType, q)
	}
	if q.UsageGroups[0].Buckets[0].RemainingPct != 75 || q.UsageGroups[0].Buckets[1].RemainingPct != 60 {
		t.Fatalf("unexpected window percentages: %#v", q.UsageGroups[0].Buckets)
	}

	// Non-stream Chat Completions via Codex Responses
	chatReq := []byte(`{"model":"gpt-5.6-sol","messages":[{"role":"system","content":"Be concise."},{"role":"user","content":"Hi"}]}`)
	res, err := adapter.ExecuteChat(context.Background(), conn, chatReq, "gpt-5.6-sol", false)
	if err != nil {
		t.Fatalf("ExecuteChat non-stream: %v", err)
	}
	if gotAccountHeader != "ws-team-42" || gotOriginator != "codex_cli_rs" {
		t.Fatalf("missing codex headers: account=%q originator=%q", gotAccountHeader, gotOriginator)
	}
	if !strings.Contains(string(res.JSONBody), "Hello Codex!") || res.Usage == nil || res.Usage.TotalTokens != 15 {
		t.Fatalf("unexpected non-stream chat response: %s usage=%#v", res.JSONBody, res.Usage)
	}

	// Stream Chat Completions via Codex Responses
	streamRes, err := adapter.ExecuteChat(context.Background(), conn, chatReq, "gpt-5.6-sol", true)
	if err != nil {
		t.Fatalf("ExecuteChat stream: %v", err)
	}
	streamBytes, _ := io.ReadAll(streamRes.Body)
	_ = streamRes.Body.Close()
	if !strings.Contains(string(streamBytes), `"chat.completion.chunk"`) || !strings.Contains(string(streamBytes), "data: [DONE]") {
		t.Fatalf("unexpected SSE chat stream: %s", streamBytes)
	}

	// SSE handshake overload peek must surface an UpstreamError before committing 200
	_, overloadErr := adapter.ExecuteResponses(context.Background(), conn, []byte(`{"model":"gpt-5.6-sol","input":"hi","text":{"mode":"overload"}}`), "gpt-5.6-sol", true)
	if overloadErr == nil {
		t.Fatalf("expected overload error from SSE handshake peek")
	}
	upErr, ok := overloadErr.(*UpstreamError)
	if !ok || !upErr.Overloaded || !upErr.ShouldCooldown() {
		t.Fatalf("expected UpstreamError with Overloaded=true, got %#v", overloadErr)
	}
}

func TestOpenAICompatDiscoverAndChat(t *testing.T) {
	testCred := strings.Join([]string{"compat", "key"}, "-")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+testCred {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/v1/models":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": []map[string]any{
					{"id": "deepseek-chat", "owned_by": "deepseek"},
					{"id": "deepseek-reasoner", "owned_by": "deepseek"},
				},
			})
		case "/v1/chat/completions":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":     "cmpl-1",
				"object": "chat.completion",
				"choices": []map[string]any{
					{"index": 0, "message": map[string]any{"role": "assistant", "content": "Compat OK"}, "finish_reason": "stop"},
				},
				"usage": map[string]any{"prompt_tokens": 5, "completion_tokens": 2, "total_tokens": 7},
			})
		}
	}))
	defer srv.Close()

	adapter := &OpenAICompatAdapter{Client: srv.Client()}
	authCfg := &db.ConnectionAuth{}
	authCfg.StaticAuth = testCred
	conn := &db.ProviderConnection{
		ID:         "conn-ds",
		ProviderID: "deepseek",
		Adapter:    "openai_compat",
		BaseURL:    srv.URL + "/v1",
		Auth:       authCfg,
	}

	models, err := adapter.DiscoverModels(context.Background(), conn)
	if err != nil || len(models) != 2 || models[0].ID != "deepseek-chat" {
		t.Fatalf("DiscoverModels unexpected: %#v err=%v", models, err)
	}

	res, err := adapter.ExecuteChat(context.Background(), conn, []byte(`{"model":"ignored","messages":[{"role":"user","content":"hi"}]}`), "deepseek-chat", false)
	if err != nil || !strings.Contains(string(res.JSONBody), "Compat OK") || res.Usage.TotalTokens != 7 {
		t.Fatalf("ExecuteChat unexpected: %#v err=%v", res, err)
	}
}

func TestDiscoverCodexWorkspacesAndPerWorkspaceQuotas(t *testing.T) {
	setupProviderTestDB(t)

	origCheck := codexAccountsCheckURLFn
	origUsage := codexUsageURLFn
	origSpacing := codexWorkspaceQuotaSpacing
	t.Cleanup(func() {
		codexAccountsCheckURLFn = origCheck
		codexUsageURLFn = origUsage
		codexWorkspaceQuotaSpacing = origSpacing
	})
	codexWorkspaceQuotaSpacing = 0

	var seenUsageAccounts []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/accounts/check":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"account_ordering": []string{"ws-personal", "ws-team-a", "ws-dead"},
				"accounts": map[string]any{
					"ws-personal": map[string]any{
						"account": map[string]any{
							"account_id": "ws-personal",
							"name":       "Personal",
							"structure":  "personal",
							"plan_type":  "plus",
							"is_default": true,
						},
					},
					"ws-team-a": map[string]any{
						"account": map[string]any{
							"account_id": "ws-team-a",
							"name":       "Team Alpha",
							"structure":  "workspace",
							"plan_type":  "team",
						},
					},
					"ws-dead": map[string]any{
						"account": map[string]any{
							"account_id":     "ws-dead",
							"name":           "Deactivated",
							"is_deactivated": true,
						},
					},
				},
			})
		case "/wham/usage":
			acct := r.Header.Get("ChatGPT-Account-ID")
			seenUsageAccounts = append(seenUsageAccounts, acct)
			used := 10.0
			if acct == "ws-team-a" {
				used = 35.0
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"plan_type": "plus",
				"rate_limit": map[string]any{
					"primary_window": map[string]any{"used_percent": used},
				},
			})
		}
	}))
	defer srv.Close()
	codexAccountsCheckURLFn = func() string { return srv.URL + "/accounts/check" }
	codexUsageURLFn = func() string { return srv.URL + "/wham/usage" }

	saved, err := db.UpsertProviderConnection(&db.ProviderConnection{
		ProviderID: "codex",
		Adapter:    "codex_oauth",
		Label:      "outlook@example.com",
		Email:      "outlook@example.com",
		AuthType:   "oauth_pkce",
		Enabled:    true,
		Auth: &db.ConnectionAuth{
			AccessToken:     "tok-single",
			RefreshToken:    "ref-single",
			ExpiryTimestamp: time.Now().Add(time.Hour).Unix(),
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	workspaces, err := DiscoverCodexWorkspaces(context.Background(), saved, srv.Client())
	if err != nil {
		t.Fatalf("DiscoverCodexWorkspaces: %v", err)
	}
	if len(workspaces) != 2 {
		t.Fatalf("expected 2 active workspaces (skipping deactivated), got %#v", workspaces)
	}
	if !workspaces[0].Enabled || !workspaces[1].Enabled {
		t.Fatalf("expected all discovered active workspaces to default to Enabled=true: %#v", workspaces)
	}

	refreshed, err := RefreshCodexWorkspacesQuotas(context.Background(), saved, srv.Client())
	if err != nil {
		t.Fatalf("RefreshCodexWorkspacesQuotas: %v", err)
	}
	if len(seenUsageAccounts) != 2 {
		t.Fatalf("expected usage queried for 2 workspaces, got %v", seenUsageAccounts)
	}
	if refreshed.Workspaces[0].Quota == nil || refreshed.Workspaces[0].Quota.UsageGroups[0].Buckets[0].RemainingPct != 90 {
		t.Fatalf("expected ws-personal remaining 90%%, got %#v", refreshed.Workspaces[0].Quota)
	}
	if refreshed.Workspaces[1].Quota == nil || refreshed.Workspaces[1].Quota.UsageGroups[0].Buckets[0].RemainingPct != 65 {
		t.Fatalf("expected ws-team-a remaining 65%%, got %#v", refreshed.Workspaces[1].Quota)
	}

	// Second call within TTL must use cache and hit /wham/usage 0 additional times.
	seenUsageAccounts = nil
	if _, err := RefreshCodexWorkspacesQuotas(context.Background(), refreshed, srv.Client()); err != nil {
		t.Fatalf("cached RefreshCodexWorkspacesQuotas: %v", err)
	}
	if len(seenUsageAccounts) != 0 {
		t.Fatalf("expected cached quotas to skip /wham/usage, got %v", seenUsageAccounts)
	}
}

func TestParseCodexRateLimitHeadersAndRetryAfter(t *testing.T) {
	now := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	h := http.Header{}
	h.Set("x-codex-primary-used-percent", "32.4")
	h.Set("x-codex-primary-reset-after-seconds", "1800")
	h.Set("x-codex-secondary-used-percent", "12")
	h.Set("x-codex-secondary-reset-after-seconds", "86400")

	q := ParseCodexRateLimitHeaders(h, now)
	if q == nil || len(q.UsageGroups) != 1 || len(q.UsageGroups[0].Buckets) != 2 {
		t.Fatalf("expected 2 buckets from passive headers, got %#v", q)
	}
	b5 := q.UsageGroups[0].Buckets[0]
	bw := q.UsageGroups[0].Buckets[1]
	if b5.RemainingPct != 68 || b5.ResetTime != "2026-12-12T00:30:00Z" {
		t.Fatalf("unexpected 5h bucket: %#v", b5)
	}
	if bw.RemainingPct != 88 || bw.ResetTime != "2026-12-13T00:00:00Z" {
		t.Fatalf("unexpected weekly bucket: %#v", bw)
	}

	d := parseCodexRetryAfter(h)
	if d != 1800*time.Second {
		t.Fatalf("expected 1800s from x-codex-primary-reset-after-seconds, got %v", d)
	}
	h.Set("Retry-After", "45")
	if got := parseCodexRetryAfter(h); got != 45*time.Second {
		t.Fatalf("expected Retry-After precedence 45s, got %v", got)
	}

	// Burst/seat 429 with plenty of remaining 5h quota (>10%) must not lock out for 5 hours.
	hBurst := http.Header{}
	hBurst.Set("x-codex-primary-used-percent", "8")
	hBurst.Set("x-codex-primary-reset-after-seconds", "15400")
	if got := parseCodexRetryAfter(hBurst); got != 5*time.Minute {
		t.Fatalf("expected 5m burst cap when primary used <90%%, got %v", got)
	}
}

func TestCodexLiveDiscoverModels(t *testing.T) {
	origModelsURL := codexModelsURLFn
	t.Cleanup(func() { codexModelsURLFn = origModelsURL })

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("ChatGPT-Account-ID") != "ws-live-1" {
			t.Errorf("expected ChatGPT-Account-ID ws-live-1, got %q", r.Header.Get("ChatGPT-Account-ID"))
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"models": []map[string]any{
				{"slug": "gpt-5.4", "visibility": "list"},
				{"slug": "gpt-5.3-codex", "visibility": "list"},
				{"slug": "internal-hidden-model", "visibility": "hide"},
			},
		})
	}))
	defer srv.Close()
	codexModelsURLFn = func() string { return srv.URL + "/models" }

	adapter := &CodexAdapter{Client: srv.Client()}
	conn := &db.ProviderConnection{
		ID:          "conn-live",
		ProviderID:  "codex",
		Adapter:     "codex_oauth",
		WorkspaceID: "ws-live-1",
		Auth: &db.ConnectionAuth{
			AccessToken:     "live-tok",
			ExpiryTimestamp: time.Now().Add(time.Hour).Unix(),
		},
	}

	models, err := adapter.DiscoverModels(context.Background(), conn)
	if err != nil {
		t.Fatalf("DiscoverModels: %v", err)
	}
	if len(models) != 2 || models[0].ID != "gpt-5.4" || models[1].ID != "gpt-5.3-codex" {
		t.Fatalf("expected 2 visible live models, got %#v", models)
	}
}

func TestEstimateModelCostUSD(t *testing.T) {
	cost, p := EstimateModelCostUSD("codex", "gpt-6.2-sol", 100_000, 20_000)
	if !p.IsSubscription || p.InputPerMillion != 2.00 || p.OutputPerMillion != 10.00 {
		t.Fatalf("unexpected gpt-6.2-sol pricing: %#v", p)
	}
	// 0.1M * 2.00 + 0.02M * 10.00 = 0.20 + 0.20 = 0.40
	if cost != 0.40 {
		t.Fatalf("expected $0.40, got $%v", cost)
	}

	astraCost, ap := EstimateModelCostUSD("codex", "gpt-6.3-astra", 100_000, 10_000)
	if ap.InputPerMillion != 8.00 || ap.OutputPerMillion != 40.00 || astraCost != 1.20 {
		t.Fatalf("unexpected gpt-6.3-astra pricing/cost: %#v cost=%v", ap, astraCost)
	}

	localCost, _ := EstimateModelCostUSD("ollama", "qwen2.5-coder", 500_000, 100_000)
	if localCost != 0 {
		t.Fatalf("expected $0 for local ollama, got $%v", localCost)
	}
}
