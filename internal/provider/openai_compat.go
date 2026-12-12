package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"syscall"
	"time"

	"github.com/ala2524/anti/internal/db"
)

const maxCompatBodyBytes = 16 << 20

// OpenAICompatAdapter implements Provider for any OpenAI-compatible HTTP endpoint
// (OpenAI Platform, OpenRouter, DeepSeek, Groq, Mistral, xAI, Together, Ollama, LM Studio, custom).
type OpenAICompatAdapter struct {
	Client *http.Client
}

// NewOpenAICompatAdapter creates an OpenAICompatAdapter with SSRF-guarded transport and timeouts.
func NewOpenAICompatAdapter() *OpenAICompatAdapter {
	dialer := &net.Dialer{
		Timeout:   15 * time.Second,
		KeepAlive: 30 * time.Second,
		Control: func(network, address string, c syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				host = address
			}
			ip := net.ParseIP(strings.Trim(host, "[]"))
			if ip != nil && (ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified()) {
				return fmt.Errorf("bağlantı engellendi: link-local/metadata adresi (%s)", ip.String())
			}
			return nil
		},
	}
	return &OpenAICompatAdapter{
		Client: &http.Client{
			Timeout: 10 * time.Minute,
			Transport: &http.Transport{
				DialContext:         dialer.DialContext,
				MaxIdleConnsPerHost: 32,
				IdleConnTimeout:     90 * time.Second,
			},
		},
	}
}

// ValidateProviderBaseURL validates an OpenAI-compatible or ACP provider base URL against SSRF/scheme abuse.
func ValidateProviderBaseURL(rawURL, adapterID string) (string, error) {
	clean := strings.TrimRight(strings.TrimSpace(rawURL), "/")
	if clean == "" {
		return "", fmt.Errorf("base_url is required")
	}
	if adapterID == "antigravity_acp" && strings.EqualFold(clean, "stdio://agy-acp") {
		return clean, nil
	}
	u, err := url.Parse(clean)
	if err != nil || u.Host == "" {
		return "", fmt.Errorf("geçersiz base_url: %q", rawURL)
	}
	host := strings.ToLower(strings.Trim(u.Hostname(), "[]"))
	isLoopback := host == "127.0.0.1" || host == "localhost" || host == "::1"
	if ip := net.ParseIP(host); ip != nil {
		if ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() {
			return "", fmt.Errorf("link-local/metadata adresi yasak: %s", host)
		}
		if ip.IsLoopback() {
			isLoopback = true
		}
	}
	switch strings.ToLower(u.Scheme) {
	case "https":
		return clean, nil
	case "http":
		if isLoopback {
			return clean, nil
		}
		return "", fmt.Errorf("uzak sağlayıcılar için yalnızca https:// veya yerel sunucu için http://127.0.0.1|localhost desteklenir")
	default:
		return "", fmt.Errorf("desteklenmeyen URL şeması %q", u.Scheme)
	}
}

// SanitizeExtraHeaders strips protected headers (Host, Authorization) from custom provider headers.
func SanitizeExtraHeaders(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		kt := strings.TrimSpace(k)
		vt := strings.TrimSpace(v)
		if kt == "" || vt == "" {
			continue
		}
		if strings.EqualFold(kt, "Host") || strings.EqualFold(kt, "Authorization") {
			continue
		}
		out[kt] = vt
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func (a *OpenAICompatAdapter) AdapterID() string {
	return "openai_compat"
}

func (a *OpenAICompatAdapter) httpClient() *http.Client {
	if a != nil && a.Client != nil {
		return a.Client
	}
	return &http.Client{Timeout: 10 * time.Minute}
}

func (a *OpenAICompatAdapter) EnsureFreshAuth(_ context.Context, conn *db.ProviderConnection) (*db.ConnectionAuth, error) {
	if conn == nil {
		return nil, fmt.Errorf("nil provider connection")
	}
	if conn.Auth != nil {
		return conn.Auth, nil
	}
	return &db.ConnectionAuth{}, nil
}

func (a *OpenAICompatAdapter) FetchQuota(_ context.Context, _ *db.ProviderConnection) (*db.Quota, error) {
	return nil, nil
}

func resolveCompatBaseURL(conn *db.ProviderConnection) string {
	if conn == nil {
		return ""
	}
	base := strings.TrimRight(strings.TrimSpace(conn.BaseURL), "/")
	if base != "" {
		return base
	}
	if preset, ok := GetPreset(conn.ProviderID); ok {
		return strings.TrimRight(preset.DefaultBaseURL, "/")
	}
	return ""
}

func applyCompatHeaders(req *http.Request, conn *db.ProviderConnection) {
	req.Header.Set("Accept", "application/json")
	if conn != nil && conn.Auth != nil {
		if key := strings.TrimSpace(conn.Auth.StaticAuth); key != "" {
			req.Header.Set("Authorization", "Bearer "+key)
		} else if tok := strings.TrimSpace(conn.Auth.AccessToken); tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		for k, v := range conn.Auth.ExtraHeaders {
			kt := strings.TrimSpace(k)
			vt := strings.TrimSpace(v)
			if kt == "" || vt == "" {
				continue
			}
			if strings.EqualFold(kt, "Host") || strings.EqualFold(kt, "Authorization") {
				continue
			}
			req.Header.Set(kt, vt)
		}
	}
}

// DiscoverModels queries GET <base_url>/models and falls back to configured/preset defaults if unavailable.
func (a *OpenAICompatAdapter) DiscoverModels(ctx context.Context, conn *db.ProviderConnection) ([]ModelInfo, error) {
	baseURL := resolveCompatBaseURL(conn)
	if baseURL == "" {
		return nil, fmt.Errorf("base_url is required for provider %q", conn.ProviderID)
	}

	reqCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, baseURL+"/models", nil)
	if err != nil {
		return nil, err
	}
	applyCompatHeaders(req, conn)

	resp, err := a.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxCompatBodyBytes))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		code, msg := extractUpstreamErrorMessage(body, resp.StatusCode)
		return nil, &UpstreamError{
			ProviderID:  conn.ProviderID,
			StatusCode:  resp.StatusCode,
			Code:        code,
			Message:     msg,
			RetryAfter:  parseRetryAfterHeader(resp.Header),
			AuthRevoked: resp.StatusCode == http.StatusUnauthorized,
		}
	}

	var parsed struct {
		Data []struct {
			ID      string `json:"id"`
			Object  string `json:"object"`
			Created int64  `json:"created"`
			OwnedBy string `json:"owned_by"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("parse /models response: %w", err)
	}

	out := make([]ModelInfo, 0, len(parsed.Data))
	for _, m := range parsed.Data {
		id := strings.TrimSpace(m.ID)
		if id == "" {
			continue
		}
		owned := m.OwnedBy
		if owned == "" {
			owned = conn.ProviderID
		}
		out = append(out, ModelInfo{
			ID:         id,
			Object:     "model",
			Created:    m.Created,
			OwnedBy:    owned,
			ProviderID: conn.ProviderID,
		})
	}
	return out, nil
}

func (a *OpenAICompatAdapter) ExecuteChat(ctx context.Context, conn *db.ProviderConnection, rawBody []byte, model string, stream bool) (*StreamOrJSON, error) {
	return a.executeEndpoint(ctx, conn, "/chat/completions", rawBody, model, stream)
}

func (a *OpenAICompatAdapter) ExecuteResponses(ctx context.Context, conn *db.ProviderConnection, rawBody []byte, model string, stream bool) (*StreamOrJSON, error) {
	return a.executeEndpoint(ctx, conn, "/responses", rawBody, model, stream)
}

func (a *OpenAICompatAdapter) executeEndpoint(ctx context.Context, conn *db.ProviderConnection, path string, rawBody []byte, model string, stream bool) (*StreamOrJSON, error) {
	baseURL := resolveCompatBaseURL(conn)
	if baseURL == "" {
		return nil, fmt.Errorf("base_url is required for provider %q", conn.ProviderID)
	}

	payload := rewriteModelField(rawBody, model)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+path, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	applyCompatHeaders(req, conn)
	req.Header.Set("Content-Type", "application/json")
	if stream {
		req.Header.Set("Accept", "text/event-stream")
	}

	resp, err := a.httpClient().Do(req)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		defer resp.Body.Close()
		errBody, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		code, msg := extractUpstreamErrorMessage(errBody, resp.StatusCode)
		return nil, &UpstreamError{
			ProviderID:  conn.ProviderID,
			StatusCode:  resp.StatusCode,
			Code:        code,
			Message:     msg,
			RetryAfter:  parseRetryAfterHeader(resp.Header),
			AuthRevoked: resp.StatusCode == http.StatusUnauthorized,
			Overloaded:  resp.StatusCode == http.StatusServiceUnavailable,
		}
	}

	ct := resp.Header.Get("Content-Type")
	lowCT := strings.ToLower(ct)
	isSSE := strings.Contains(lowCT, "text/event-stream") || (stream && !strings.Contains(lowCT, "application/json"))
	if isSSE {
		if ct == "" {
			ct = "text/event-stream"
		}
		return &StreamOrJSON{
			StatusCode:  resp.StatusCode,
			ContentType: ct,
			IsStream:    true,
			Body:        resp.Body,
		}, nil
	}

	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxCompatBodyBytes))
	if err != nil {
		return nil, err
	}
	usage := parseUsageFromOpenAIJSON(body)
	if ct == "" {
		ct = "application/json"
	}
	return &StreamOrJSON{
		StatusCode:  resp.StatusCode,
		ContentType: ct,
		IsStream:    false,
		JSONBody:    body,
		Usage:       usage,
	}, nil
}

func rewriteModelField(raw []byte, model string) []byte {
	if strings.TrimSpace(model) == "" {
		return raw
	}
	var m map[string]any
	if json.Unmarshal(raw, &m) != nil || m == nil {
		return raw
	}
	m["model"] = model
	out, err := json.Marshal(m)
	if err != nil {
		return raw
	}
	return out
}

func parseUsageFromOpenAIJSON(body []byte) *TokenUsage {
	var parsed struct {
		Usage *struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
			TotalTokens      int `json:"total_tokens"`
			InputTokens      int `json:"input_tokens"`
			OutputTokens     int `json:"output_tokens"`
		} `json:"usage"`
	}
	if json.Unmarshal(body, &parsed) != nil || parsed.Usage == nil {
		return nil
	}
	prompt := parsed.Usage.PromptTokens
	if prompt == 0 {
		prompt = parsed.Usage.InputTokens
	}
	completion := parsed.Usage.CompletionTokens
	if completion == 0 {
		completion = parsed.Usage.OutputTokens
	}
	total := parsed.Usage.TotalTokens
	if total == 0 {
		total = prompt + completion
	}
	return &TokenUsage{
		PromptTokens:     prompt,
		CompletionTokens: completion,
		TotalTokens:      total,
	}
}
