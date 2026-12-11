package provider

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/ala2524/anti/internal/db"
)

const codexCLIVersion = "0.167.1"

var codexResponsesURLFn = func() string { return "https://chatgpt.com/backend-api/codex/responses" }

// CodexAdapter implements the modular Provider interface for OpenAI Codex OAuth connections.
type CodexAdapter struct {
	Client *http.Client
}

// NewCodexAdapter creates a CodexAdapter with long streaming timeouts.
func NewCodexAdapter() *CodexAdapter {
	return &CodexAdapter{
		Client: &http.Client{Timeout: 10 * time.Minute},
	}
}

func (a *CodexAdapter) AdapterID() string {
	return "codex_oauth"
}

func (a *CodexAdapter) httpClient() *http.Client {
	if a != nil && a.Client != nil {
		return a.Client
	}
	return &http.Client{Timeout: 10 * time.Minute}
}

func (a *CodexAdapter) EnsureFreshAuth(ctx context.Context, conn *db.ProviderConnection) (*db.ConnectionAuth, error) {
	return EnsureFreshCodexAuth(ctx, conn, a.httpClient())
}

func (a *CodexAdapter) FetchQuota(ctx context.Context, conn *db.ProviderConnection) (*db.Quota, error) {
	auth, err := a.EnsureFreshAuth(ctx, conn)
	if err != nil {
		return nil, err
	}
	conn.Auth = auth
	q, plan, err := FetchCodexUsage(ctx, conn, a.httpClient())
	if err != nil {
		return nil, err
	}
	if plan != "" {
		conn.PlanType = plan
	}
	return q, nil
}

func (a *CodexAdapter) DiscoverModels(_ context.Context, conn *db.ProviderConnection) ([]ModelInfo, error) {
	preset, _ := GetPreset("codex")
	models := preset.DefaultModels
	if conn != nil && len(conn.Models) > 0 {
		models = conn.Models
	}
	out := make([]ModelInfo, 0, len(models))
	for _, m := range models {
		out = append(out, ModelInfo{
			ID:         m,
			Object:     "model",
			OwnedBy:    "openai-codex",
			ProviderID: "codex",
		})
	}
	return out, nil
}

func (a *CodexAdapter) ExecuteChat(ctx context.Context, conn *db.ProviderConnection, rawBody []byte, model string, stream bool) (*StreamOrJSON, error) {
	codexBody, err := ChatToCodexResponsesRequest(rawBody, model)
	if err != nil {
		return nil, err
	}
	upstreamStream, observedQuota, err := a.callResponsesStream(ctx, conn, codexBody)
	if err != nil {
		return nil, err
	}
	if stream {
		return &StreamOrJSON{
			StatusCode:    http.StatusOK,
			ContentType:   "text/event-stream",
			IsStream:      true,
			Body:          StreamCodexSSEAsChatCompletions(upstreamStream, model),
			ObservedQuota: observedQuota,
		}, nil
	}
	defer upstreamStream.Close()
	jsonBody, usage, err := CollectCodexSSEResponse(upstreamStream, model, true)
	if err != nil {
		return nil, err
	}
	return &StreamOrJSON{
		StatusCode:    http.StatusOK,
		ContentType:   "application/json",
		IsStream:      false,
		JSONBody:      jsonBody,
		Usage:         usage,
		ObservedQuota: observedQuota,
	}, nil
}

func (a *CodexAdapter) ExecuteResponses(ctx context.Context, conn *db.ProviderConnection, rawBody []byte, model string, stream bool) (*StreamOrJSON, error) {
	codexBody, err := NormalizeCodexResponsesRequest(rawBody, model)
	if err != nil {
		return nil, err
	}
	upstreamStream, observedQuota, err := a.callResponsesStream(ctx, conn, codexBody)
	if err != nil {
		return nil, err
	}
	if stream {
		return &StreamOrJSON{
			StatusCode:    http.StatusOK,
			ContentType:   "text/event-stream",
			IsStream:      true,
			Body:          upstreamStream,
			ObservedQuota: observedQuota,
		}, nil
	}
	defer upstreamStream.Close()
	jsonBody, usage, err := CollectCodexSSEResponse(upstreamStream, model, false)
	if err != nil {
		return nil, err
	}
	return &StreamOrJSON{
		StatusCode:    http.StatusOK,
		ContentType:   "application/json",
		IsStream:      false,
		JSONBody:      jsonBody,
		Usage:         usage,
		ObservedQuota: observedQuota,
	}, nil
}

func (a *CodexAdapter) callResponsesStream(ctx context.Context, conn *db.ProviderConnection, payload []byte) (io.ReadCloser, *db.Quota, error) {
	auth, err := a.EnsureFreshAuth(ctx, conn)
	if err != nil {
		return nil, nil, err
	}
	if auth == nil || strings.TrimSpace(auth.AccessToken) == "" {
		return nil, nil, fmt.Errorf("codex connection %s has no access token", conn.ID)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, codexResponsesURLFn(), bytes.NewReader(payload))
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+auth.AccessToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("originator", "codex_cli_rs")
	req.Header.Set("User-Agent", "codex_cli_rs/"+codexCLIVersion)
	req.Header.Set("version", codexCLIVersion)
	if wsID := strings.TrimSpace(conn.WorkspaceID); wsID != "" {
		req.Header.Set("ChatGPT-Account-ID", wsID)
	}

	resp, err := a.httpClient().Do(req)
	if err != nil {
		return nil, nil, err
	}
	observedQuota := ParseCodexRateLimitHeaders(resp.Header, time.Now())
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		defer resp.Body.Close()
		errBody, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		code, msg := extractUpstreamErrorMessage(errBody, resp.StatusCode)
		return nil, observedQuota, &UpstreamError{
			ProviderID:  "codex",
			StatusCode:  resp.StatusCode,
			Code:        code,
			Message:     msg,
			RetryAfter:  parseCodexRetryAfter(resp.Header),
			AuthRevoked: resp.StatusCode == http.StatusUnauthorized,
			Overloaded:  resp.StatusCode == http.StatusServiceUnavailable,
		}
	}

	peeked, upErr := peekCodexSSEHandshake(resp.Body)
	if upErr != nil {
		return nil, observedQuota, upErr
	}
	return peeked, observedQuota, nil
}
