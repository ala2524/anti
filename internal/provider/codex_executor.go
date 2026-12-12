package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/ala2524/anti/internal/db"
)

const codexCLIVersion = "0.177.1"

var (
	codexResponsesURLFn = func() string { return "https://chatgpt.com/backend-api/codex/responses" }
	codexModelsURLFn    = func() string {
		return "https://chatgpt.com/backend-api/codex/models?client_version=" + url.QueryEscape(codexCLIVersion)
	}
)

// CodexAdapter implements the modular Provider interface for OpenAI Codex OAuth connections.
type CodexAdapter struct {
	Client *http.Client
}

var defaultCodexHTTPClient = newCodexHTTPClient()

func newCodexHTTPClient() *http.Client {
	tr := &http.Transport{
		MaxIdleConns:        64,
		MaxIdleConnsPerHost: 32,
		IdleConnTimeout:     90 * time.Second,
	}
	if base, ok := http.DefaultTransport.(*http.Transport); ok && base != nil {
		tr = base.Clone()
		tr.MaxIdleConns = 64
		tr.MaxIdleConnsPerHost = 32
		tr.IdleConnTimeout = 90 * time.Second
	}
	return &http.Client{
		Timeout:   10 * time.Minute,
		Transport: tr,
	}
}

// NewCodexAdapter creates a CodexAdapter with long streaming timeouts and shared pooled transport.
func NewCodexAdapter() *CodexAdapter {
	return &CodexAdapter{
		Client: defaultCodexHTTPClient,
	}
}

func (a *CodexAdapter) AdapterID() string {
	return "codex_oauth"
}

func (a *CodexAdapter) httpClient() *http.Client {
	if a != nil && a.Client != nil {
		return a.Client
	}
	return defaultCodexHTTPClient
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

func (a *CodexAdapter) DiscoverModels(ctx context.Context, conn *db.ProviderConnection) ([]ModelInfo, error) {
	var live []string
	if conn != nil {
		if auth, err := a.EnsureFreshAuth(ctx, conn); err == nil && auth != nil && strings.TrimSpace(auth.AccessToken) != "" {
			reqCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
			defer cancel()
			if req, rErr := http.NewRequestWithContext(reqCtx, http.MethodGet, codexModelsURLFn(), nil); rErr == nil {
				req.Header.Set("Authorization", "Bearer "+auth.AccessToken)
				req.Header.Set("Accept", "application/json")
				req.Header.Set("OpenAI-Beta", "responses=experimental")
				req.Header.Set("originator", "codex_cli_rs")
				req.Header.Set("User-Agent", "codex_cli_rs/"+codexCLIVersion)
				req.Header.Set("version", codexCLIVersion)
				wsID := strings.TrimSpace(conn.WorkspaceID)
				if wsID == "" || strings.HasPrefix(wsID, "org-") {
					for _, ws := range conn.Workspaces {
						if !ws.Hidden && ws.Enabled && ws.ID != "" && !strings.HasPrefix(ws.ID, "org-") {
							wsID = ws.ID
							break
						}
					}
				}
				if wsID != "" && !strings.HasPrefix(wsID, "org-") {
					req.Header.Set("ChatGPT-Account-ID", wsID)
				}
				if resp, doErr := a.httpClient().Do(req); doErr == nil {
					body, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
					_ = resp.Body.Close()
					if resp.StatusCode >= 200 && resp.StatusCode < 300 {
						live = parseCodexModelsPayload(body)
					} else if resp.StatusCode == http.StatusUnauthorized {
						_ = db.SetConnectionStatus(conn.ID, "reauth_required", "Codex model discovery unauthorized (401)")
					} else if resp.StatusCode == http.StatusTooManyRequests {
						wait := parseCodexRetryAfter(resp.Header)
						if wait <= 0 {
							wait = 5 * time.Minute
						}
						_ = db.SetConnectionCooldown(conn.ID, time.Now().Add(wait).Unix(), "429 model discovery rate limit")
					}
				}
			}
		}
	}

	preset, _ := GetPreset("codex")
	var merged []string
	seen := map[string]bool{}
	appendUnique := func(items []string) {
		for _, item := range items {
			m := strings.TrimSpace(item)
			if m == "" || seen[strings.ToLower(m)] {
				continue
			}
			seen[strings.ToLower(m)] = true
			merged = append(merged, m)
		}
	}

	if len(live) > 0 {
		appendUnique(live)
	} else {
		// Always lead with the latest built-in defaults when live discovery is unavailable
		// so older DB-cached snapshots (e.g. gpt-5.6-*) never mask newer GPT-6 models.
		appendUnique(preset.DefaultModels)
		if conn != nil && len(conn.Models) > 0 {
			appendUnique(conn.Models)
		}
	}

	out := make([]ModelInfo, 0, len(merged))
	for _, m := range merged {
		out = append(out, ModelInfo{
			ID:         m,
			Object:     "model",
			OwnedBy:    "openai-codex",
			ProviderID: "codex",
		})
	}
	return out, nil
}

func parseCodexModelsPayload(body []byte) []string {
	var payload struct {
		Models []struct {
			Slug       string `json:"slug"`
			ID         string `json:"id"`
			Visibility string `json:"visibility"`
		} `json:"models"`
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil
	}
	var out []string
	for _, m := range payload.Models {
		if strings.EqualFold(strings.TrimSpace(m.Visibility), "hide") {
			continue
		}
		id := strings.TrimSpace(m.Slug)
		if id == "" {
			id = strings.TrimSpace(m.ID)
		}
		if id != "" {
			out = append(out, id)
		}
	}
	for _, d := range payload.Data {
		if id := strings.TrimSpace(d.ID); id != "" {
			out = append(out, id)
		}
	}
	return out
}

func (a *CodexAdapter) ExecuteChat(ctx context.Context, conn *db.ProviderConnection, rawBody []byte, model string, stream bool) (*StreamOrJSON, error) {
	codexBody, err := ChatToCodexResponsesRequest(rawBody, model)
	if err != nil {
		return nil, err
	}
	upstreamStream, observedQuota, err := a.callResponsesStream(ctx, conn, codexBody)
	if err != nil {
		if observedQuota != nil {
			if strings.TrimSpace(conn.WorkspaceID) != "" {
				_ = db.UpdateWorkspaceQuota(conn.ID, conn.WorkspaceID, observedQuota, conn.PlanType)
			} else {
				_ = db.UpdateConnectionQuota(conn.ID, observedQuota, conn.PlanType)
			}
		}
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
		if observedQuota != nil {
			if strings.TrimSpace(conn.WorkspaceID) != "" {
				_ = db.UpdateWorkspaceQuota(conn.ID, conn.WorkspaceID, observedQuota, conn.PlanType)
			} else {
				_ = db.UpdateConnectionQuota(conn.ID, observedQuota, conn.PlanType)
			}
		}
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
	return a.callResponsesStreamAttempt(ctx, conn, payload, false)
}

func (a *CodexAdapter) callResponsesStreamAttempt(ctx context.Context, conn *db.ProviderConnection, payload []byte, retried401 bool) (io.ReadCloser, *db.Quota, error) {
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
	if resp.StatusCode == http.StatusUnauthorized && !retried401 && strings.TrimSpace(auth.RefreshToken) != "" {
		_ = resp.Body.Close()
		conn.Auth.AccessToken = ""
		return a.callResponsesStreamAttempt(ctx, conn, payload, true)
	}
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
