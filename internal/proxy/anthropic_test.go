package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ala2524/anti/internal/apikey"
	"github.com/ala2524/anti/internal/db"
	"github.com/ala2524/anti/internal/provider"
)

type fakeAnthropicUpstreamAdapter struct {
	lastChatBody []byte
	lastModel    string
	streamMode   bool
}

func (f *fakeAnthropicUpstreamAdapter) AdapterID() string { return "fake_anthropic_upstream" }
func (f *fakeAnthropicUpstreamAdapter) EnsureFreshAuth(context.Context, *db.ProviderConnection) (*db.ConnectionAuth, error) {
	return &db.ConnectionAuth{}, nil
}
func (f *fakeAnthropicUpstreamAdapter) FetchQuota(context.Context, *db.ProviderConnection) (*db.Quota, error) {
	return nil, nil
}
func (f *fakeAnthropicUpstreamAdapter) DiscoverModels(context.Context, *db.ProviderConnection) ([]provider.ModelInfo, error) {
	return nil, nil
}
func (f *fakeAnthropicUpstreamAdapter) ExecuteResponses(context.Context, *db.ProviderConnection, []byte, string, bool) (*provider.StreamOrJSON, error) {
	return nil, nil
}
func (f *fakeAnthropicUpstreamAdapter) ExecuteChat(_ context.Context, _ *db.ProviderConnection, body []byte, model string, stream bool) (*provider.StreamOrJSON, error) {
	f.lastChatBody = append([]byte(nil), body...)
	f.lastModel = model
	if stream || f.streamMode {
		sse := strings.Join([]string{
			`data: {"id":"chatcmpl-1","model":"` + model + `","choices":[{"delta":{"reasoning_content":"step 1"}}]}`,
			`data: {"id":"chatcmpl-1","model":"` + model + `","choices":[{"delta":{"content":"Hello "}}]}`,
			`data: {"id":"chatcmpl-1","model":"` + model + `","choices":[{"delta":{"content":"world"}}]}`,
			`data: {"id":"chatcmpl-1","model":"` + model + `","choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_1","function":{"name":"read_file","arguments":"{\"path\":\"a.go\"}"}}]},"finish_reason":"tool_calls"}]}`,
			`data: {"id":"chatcmpl-1","model":"` + model + `","choices":[],"usage":{"prompt_tokens":15,"completion_tokens":25}}`,
			`data: [DONE]`,
			"",
		}, "\n\n")
		return &provider.StreamOrJSON{
			StatusCode: http.StatusOK,
			IsStream:   true,
			Body:       io.NopCloser(strings.NewReader(sse)),
		}, nil
	}
	resp := map[string]any{
		"id":    "chatcmpl-sync",
		"model": model,
		"choices": []map[string]any{
			{
				"finish_reason": "tool_calls",
				"message": map[string]any{
					"role":              "assistant",
					"reasoning_content": "thinking...",
					"content":           "Done.",
					"tool_calls": []map[string]any{
						{
							"id":   "call_sync",
							"type": "function",
							"function": map[string]any{
								"name":      "ls",
								"arguments": `{"dir":"."}`,
							},
						},
					},
				},
			},
		},
		"usage": map[string]any{
			"prompt_tokens":     11,
			"completion_tokens": 22,
		},
	}
	b, _ := json.Marshal(resp)
	return &provider.StreamOrJSON{
		StatusCode: http.StatusOK,
		JSONBody:   b,
		Usage:      &provider.TokenUsage{PromptTokens: 11, CompletionTokens: 22},
	}, nil
}

func TestAnthropicMessagesAndCountTokens(t *testing.T) {
	setupProxyTestDB(t)

	_, err := db.UpsertProviderConnection(&db.ProviderConnection{
		ID:         "conn-anth-1",
		ProviderID: "deepseek",
		Adapter:    "fake_anthropic_upstream",
		Label:      "DeepSeek Test",
		Enabled:    true,
		Models:     []string{"deepseek-chat"},
	})
	if err != nil {
		t.Fatal(err)
	}

	mgr := NewManager()
	fake := &fakeAnthropicUpstreamAdapter{}
	mgr.adapterResolver = func(string) (provider.Provider, error) { return fake, nil }
	rawKey, pfx, hash, err := apikey.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.CreateAPIKey(&db.APIKeyRecord{
		Name:        "claude-code-test",
		KeyPrefix:   pfx,
		KeyHash:     hash,
		Enabled:     true,
		RoutingMode: "sticky_drain",
	}); err != nil {
		t.Fatal(err)
	}
	handler := mgr.Handler()

	// 1. Missing API key returns Anthropic error shape.
	reqUnauth := httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(`{"model":"deepseek/deepseek-chat","messages":[{"role":"user","content":"hi"}]}`))
	recUnauth := httptest.NewRecorder()
	handler.ServeHTTP(recUnauth, reqUnauth)
	if recUnauth.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d: %s", recUnauth.Code, recUnauth.Body.String())
	}
	if !strings.Contains(recUnauth.Body.String(), `"type":"error"`) || !strings.Contains(recUnauth.Body.String(), `"authentication_error"`) {
		t.Fatalf("expected Anthropic error JSON, got: %s", recUnauth.Body.String())
	}

	// 2. /v1/messages/count_tokens
	reqCount := httptest.NewRequest(http.MethodPost, "/v1/messages/count_tokens", strings.NewReader(`{"model":"deepseek/deepseek-chat","system":"be brief","messages":[{"role":"user","content":"hello world"}]}`))
	reqCount.Header.Set("x-api-key", rawKey)
	recCount := httptest.NewRecorder()
	handler.ServeHTTP(recCount, reqCount)
	if recCount.Code != http.StatusOK {
		t.Fatalf("count_tokens failed: %d %s", recCount.Code, recCount.Body.String())
	}
	var countResp struct {
		InputTokens int `json:"input_tokens"`
	}
	if err := json.Unmarshal(recCount.Body.Bytes(), &countResp); err != nil || countResp.InputTokens < 1 {
		t.Fatalf("unexpected count_tokens body: %s", recCount.Body.String())
	}

	// 3. Non-streaming /v1/messages with tools, system, thinking, tool_result
	anthBody := `{
		"model": "deepseek/deepseek-chat",
		"max_tokens": 256,
		"system": [{"type":"text","text":"You are helpful."}],
		"messages": [
			{"role":"user","content":[{"type":"text","text":"List files"}]},
			{"role":"assistant","content":[{"type":"tool_use","id":"call_prev","name":"ls","input":{"dir":"."}}]},
			{"role":"user","content":[{"type":"tool_result","tool_use_id":"call_prev","content":"a.go"}]}
		],
		"tools": [{"name":"ls","description":"List dir","input_schema":{"type":"object","properties":{"dir":{"type":"string"}}}}],
		"tool_choice": {"type":"auto"}
	}`
	reqSync := httptest.NewRequest(http.MethodPost, "/v1/messages", bytes.NewBufferString(anthBody))
	reqSync.Header.Set("x-api-key", rawKey)
	reqSync.Header.Set("anthropic-version", "2023-06-01")
	recSync := httptest.NewRecorder()
	handler.ServeHTTP(recSync, reqSync)
	if recSync.Code != http.StatusOK {
		t.Fatalf("sync /v1/messages failed: %d %s", recSync.Code, recSync.Body.String())
	}
	var syncResp struct {
		Type       string `json:"type"`
		StopReason string `json:"stop_reason"`
		Content    []struct {
			Type     string `json:"type"`
			Text     string `json:"text"`
			Thinking string `json:"thinking"`
			Name     string `json:"name"`
		} `json:"content"`
		Usage struct {
			InputTokens  int `json:"input_tokens"`
			OutputTokens int `json:"output_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(recSync.Body.Bytes(), &syncResp); err != nil {
		t.Fatalf("unmarshal sync resp: %v", err)
	}
	if syncResp.Type != "message" || syncResp.StopReason != "tool_use" || len(syncResp.Content) != 3 {
		t.Fatalf("unexpected sync Anthropic response: %+v", syncResp)
	}
	if syncResp.Usage.InputTokens != 11 || syncResp.Usage.OutputTokens != 22 {
		t.Fatalf("unexpected usage: %+v", syncResp.Usage)
	}

	// 4. Streaming /v1/messages SSE
	reqStream := httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(`{"model":"deepseek/deepseek-chat","stream":true,"messages":[{"role":"user","content":"hi"}]}`))
	reqStream.Header.Set("x-api-key", rawKey)
	recStream := httptest.NewRecorder()
	handler.ServeHTTP(recStream, reqStream)
	if recStream.Code != http.StatusOK {
		t.Fatalf("stream /v1/messages failed: %d %s", recStream.Code, recStream.Body.String())
	}
	sseOut := recStream.Body.String()
	for _, must := range []string{
		"event: message_start",
		"event: content_block_start",
		`"type":"thinking_delta"`,
		`"type":"text_delta"`,
		`"type":"input_json_delta"`,
		"event: message_delta",
		`"stop_reason":"tool_use"`,
		"event: message_stop",
	} {
		if !strings.Contains(sseOut, must) {
			t.Fatalf("missing %q in Anthropic SSE output:\n%s", must, sseOut)
		}
	}
}

func TestAnthropicThinkingDisableParallelAndErrorMapping(t *testing.T) {
	// 1. Translation of thinking, disable_parallel_tool_use, and structured tool_result content
	anthJSON := `{
		"model": "antigravity/claude-sonnet-5-5-medium",
		"max_tokens": 1024,
		"thinking": {"type": "enabled", "budget_tokens": 4096},
		"tools": [{"name": "bash", "description": "run", "input_schema": {"type": "object"}}],
		"tool_choice": {"type": "auto", "disable_parallel_tool_use": true},
		"messages": [
			{"role": "assistant", "content": [{"type": "tool_use", "id": "tu_1", "name": "bash"}]},
			{"role": "user", "content": [{"type": "tool_result", "tool_use_id": "tu_1", "content": [{"type": "text", "text": "ok"}, {"type": "image", "source": {"type": "base64", "media_type": "image/png", "data": "AA=="}}]}]}
		]
	}`
	openBody, model, _, err := translateAnthropicToOpenAIChat([]byte(anthJSON))
	if err != nil {
		t.Fatalf("translateAnthropicToOpenAIChat failed: %v", err)
	}
	if model != "antigravity/claude-sonnet-5-5-medium" {
		t.Fatalf("unexpected model: %q", model)
	}
	var translated map[string]any
	if err := json.Unmarshal(openBody, &translated); err != nil {
		t.Fatalf("unmarshal translated body: %v", err)
	}
	if translated["reasoning_effort"] == "" || translated["reasoning_effort"] == nil {
		t.Fatalf("expected reasoning_effort from thinking block, got %v", translated)
	}
	if parallel, ok := translated["parallel_tool_calls"].(bool); !ok || parallel {
		t.Fatalf("expected parallel_tool_calls=false, got %v", translated["parallel_tool_calls"])
	}
	msgs, _ := translated["messages"].([]any)
	if len(msgs) < 2 {
		t.Fatalf("expected >= 2 translated messages, got %d", len(msgs))
	}
	toolMsg, _ := msgs[1].(map[string]any)
	contentStr, _ := toolMsg["content"].(string)
	if !strings.Contains(contentStr, "ok") || !strings.Contains(contentStr, "image") {
		t.Fatalf("expected tool_result text+image summary, got %q", contentStr)
	}

	// 2. UpstreamError 429 + Retry-After -> Anthropic rate_limit_error
	recErr := httptest.NewRecorder()
	writeAnthropicPolicyOrRouterError(recErr, &provider.UpstreamError{
		ProviderID: "codex",
		StatusCode: http.StatusTooManyRequests,
		Code:       "rate_limit_exceeded",
		Message:    "slow down",
		RetryAfter: 12000000000, // 12s
	})
	if recErr.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 status, got %d", recErr.Code)
	}
	if recErr.Header().Get("Retry-After") == "" {
		t.Fatal("expected Retry-After header on 429 Anthropic error")
	}
	if !strings.Contains(recErr.Body.String(), `"rate_limit_error"`) {
		t.Fatalf("expected rate_limit_error type, got %s", recErr.Body.String())
	}

	// 3. Mid-stream OpenAI error chunk -> SSE event: error
	recSSE := httptest.NewRecorder()
	errSSE := strings.Join([]string{
		`data: {"id":"c1","model":"m","choices":[{"delta":{"content":"partial"}}]}`,
		`data: {"error":{"message":"upstream dropped"}}`,
		``,
	}, "\n\n")
	translateOpenAISSEToAnthropicSSE(recSSE, strings.NewReader(errSSE), http.StatusOK, "claude-sonnet-5-5-medium")
	if !strings.Contains(recSSE.Body.String(), "event: error") || !strings.Contains(recSSE.Body.String(), "upstream dropped") {
		t.Fatalf("expected event: error in SSE stream, got:\n%s", recSSE.Body.String())
	}
}
