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
