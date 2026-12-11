package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ala2524/anti/internal/db"
)

// AuthKind declares how a provider authenticates upstream requests.
type AuthKind string

const (
	AuthOAuthPKCE AuthKind = "oauth_pkce"
	AuthAPIKey    AuthKind = "api_key"
	AuthNone      AuthKind = "none"
)

// Preset describes a built-in provider template (Codex OAuth or any OpenAI-compatible provider).
type Preset struct {
	ID                 string   `json:"id"`
	Adapter            string   `json:"adapter"`
	DisplayName        string   `json:"display_name"`
	DefaultBaseURL     string   `json:"default_base_url"`
	AuthKind           AuthKind `json:"auth_kind"`
	SupportsWorkspaces bool     `json:"supports_workspaces"`
	SupportsLiveQuota  bool     `json:"supports_live_quota"`
	DefaultModels      []string `json:"default_models,omitempty"`
	Description        string   `json:"description,omitempty"`
	RiskNote           string   `json:"risk_note,omitempty"`
}

// ModelInfo describes a model exposed through /v1/models.
type ModelInfo struct {
	ID         string `json:"id"`
	Object     string `json:"object"`
	Created    int64  `json:"created"`
	OwnedBy    string `json:"owned_by"`
	ProviderID string `json:"provider_id,omitempty"`
}

// StreamOrJSON carries either an active SSE stream (Body must be closed by caller) or a full JSON payload.
type StreamOrJSON struct {
	StatusCode    int
	ContentType   string
	IsStream      bool
	Body          io.ReadCloser // non-nil when IsStream == true
	JSONBody      []byte        // non-nil when IsStream == false
	Usage         *TokenUsage
	ObservedQuota *db.Quota
}

// TokenUsage captures prompt and completion token counts returned by upstream responses.
type TokenUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

// UpstreamError represents a structured HTTP or SSE error from an upstream AI provider.
type UpstreamError struct {
	ProviderID      string
	StatusCode      int
	Code            string
	Message         string
	RetryAfter      time.Duration
	Overloaded      bool
	Capacity        bool
	AccountFallback bool
	AuthRevoked     bool
}

func (e *UpstreamError) Error() string {
	if e.Code != "" {
		return fmt.Sprintf("%s (%d %s): %s", e.ProviderID, e.StatusCode, e.Code, e.Message)
	}
	return fmt.Sprintf("%s (%d): %s", e.ProviderID, e.StatusCode, e.Message)
}

// ShouldCooldown reports whether this error should place the connection into temporary cooldown.
func (e *UpstreamError) ShouldCooldown() bool {
	if e == nil {
		return false
	}
	return e.StatusCode == http.StatusTooManyRequests || e.Overloaded || e.Capacity || e.AccountFallback
}

// CooldownDuration returns how long the connection should pause based on Retry-After or sensible defaults.
func (e *UpstreamError) CooldownDuration() time.Duration {
	if e != nil && e.RetryAfter > 0 {
		return e.RetryAfter
	}
	if e != nil && (e.Overloaded || e.Capacity) {
		return 60 * time.Second
	}
	return 2 * time.Minute
}

// Provider is the modular adapter contract implemented by Codex OAuth and universal OpenAI-compatible providers.
type Provider interface {
	AdapterID() string
	EnsureFreshAuth(ctx context.Context, conn *db.ProviderConnection) (*db.ConnectionAuth, error)
	FetchQuota(ctx context.Context, conn *db.ProviderConnection) (*db.Quota, error)
	DiscoverModels(ctx context.Context, conn *db.ProviderConnection) ([]ModelInfo, error)
	ExecuteChat(ctx context.Context, conn *db.ProviderConnection, rawBody []byte, model string, stream bool) (*StreamOrJSON, error)
	ExecuteResponses(ctx context.Context, conn *db.ProviderConnection, rawBody []byte, model string, stream bool) (*StreamOrJSON, error)
}

func parseRetryAfterHeader(h http.Header) time.Duration {
	raw := strings.TrimSpace(h.Get("Retry-After"))
	if raw == "" {
		return 0
	}
	if secs, err := strconv.Atoi(raw); err == nil && secs > 0 {
		return time.Duration(secs) * time.Second
	}
	if t, err := http.ParseTime(raw); err == nil {
		if d := time.Until(t); d > 0 {
			return d
		}
	}
	return 0
}

func extractUpstreamErrorMessage(body []byte, status int) (code, msg string) {
	var parsed struct {
		Error *struct {
			Code    any    `json:"code"`
			Type    string `json:"type"`
			Message string `json:"message"`
		} `json:"error"`
		Detail  string `json:"detail"`
		Message string `json:"message"`
	}
	if json.Unmarshal(body, &parsed) == nil {
		if parsed.Error != nil {
			if parsed.Error.Code != nil {
				code = fmt.Sprint(parsed.Error.Code)
			} else if parsed.Error.Type != "" {
				code = parsed.Error.Type
			}
			msg = strings.TrimSpace(parsed.Error.Message)
		}
		if msg == "" {
			msg = strings.TrimSpace(parsed.Detail)
		}
		if msg == "" {
			msg = strings.TrimSpace(parsed.Message)
		}
	}
	if msg == "" {
		msg = strings.TrimSpace(string(body))
	}
	if msg == "" {
		msg = http.StatusText(status)
	}
	if len(msg) > 280 {
		msg = msg[:280] + "..."
	}
	return code, msg
}
