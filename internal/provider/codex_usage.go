package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ala2524/anti/internal/db"
)

var codexUsageURLFn = func() string { return "https://chatgpt.com/backend-api/wham/usage" }

type whamWindow struct {
	UsedPercent       float64 `json:"used_percent"`
	PercentUsed       float64 `json:"percent_used"`
	ResetAt           any     `json:"reset_at"`
	ResetsAt          any     `json:"resets_at"`
	LimitReached      bool    `json:"limit_reached"`
	LimitWindowSec    int64   `json:"limit_window_seconds"`
}

type whamRateLimit struct {
	LimitReached    bool        `json:"limit_reached"`
	PrimaryWindow   *whamWindow `json:"primary_window"`
	SecondaryWindow *whamWindow `json:"secondary_window"`
	Primary         *whamWindow `json:"primary"`
	Secondary       *whamWindow `json:"secondary"`
}

type whamUsageResponse struct {
	PlanType   string         `json:"plan_type"`
	RateLimit  *whamRateLimit `json:"rate_limit"`
	RateLimits *whamRateLimit `json:"rate_limits"`
	Summary    *struct {
		Plan string `json:"plan"`
	} `json:"summary"`
}

// FetchCodexUsage queries chatgpt.com/backend-api/wham/usage and maps 5h/weekly windows into db.Quota.
func FetchCodexUsage(ctx context.Context, conn *db.ProviderConnection, client *http.Client) (*db.Quota, string, error) {
	if conn == nil || conn.Auth == nil || strings.TrimSpace(conn.Auth.AccessToken) == "" {
		return nil, "", fmt.Errorf("no Codex access token available")
	}
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, codexUsageURLFn(), nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("Authorization", "Bearer "+conn.Auth.AccessToken)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("originator", "codex_cli_rs")
	req.Header.Set("User-Agent", "codex_cli_rs/"+codexCLIVersion)
	if strings.TrimSpace(conn.WorkspaceID) != "" {
		req.Header.Set("ChatGPT-Account-ID", strings.TrimSpace(conn.WorkspaceID))
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		code, msg := extractUpstreamErrorMessage(body, resp.StatusCode)
		return nil, "", &UpstreamError{
			ProviderID:  "codex",
			StatusCode:  resp.StatusCode,
			Code:        code,
			Message:     msg,
			RetryAfter:  parseRetryAfterHeader(resp.Header),
			AuthRevoked: resp.StatusCode == http.StatusUnauthorized,
		}
	}

	var parsed whamUsageResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, "", fmt.Errorf("parse wham usage: %w", err)
	}

	rl := parsed.RateLimit
	if rl == nil {
		rl = parsed.RateLimits
	}

	var buckets []db.QuotaBucket
	if rl != nil {
		primary := rl.PrimaryWindow
		if primary == nil {
			primary = rl.Primary
		}
		if primary != nil {
			buckets = append(buckets, mapWhamWindow("codex_5h", "5-Hour Window", "5h", primary))
		}
		secondary := rl.SecondaryWindow
		if secondary == nil {
			secondary = rl.Secondary
		}
		if secondary != nil {
			buckets = append(buckets, mapWhamWindow("codex_weekly", "Weekly Window", "weekly", secondary))
		}
	}

	plan := strings.ToLower(strings.TrimSpace(parsed.PlanType))
	if plan == "" && parsed.Summary != nil {
		plan = strings.ToLower(strings.TrimSpace(parsed.Summary.Plan))
	}

	q := &db.Quota{
		Models: map[string]db.ModelQuota{},
		UsageGroups: []db.QuotaGroup{
			{
				Name:        "Codex",
				Description: "ChatGPT Codex rate-limit windows",
				Buckets:     buckets,
			},
		},
		UpdatedAt: time.Now().UTC().Format(time.RFC3339),
	}
	for _, b := range buckets {
		q.Models[b.ID] = db.ModelQuota{
			Percentage: b.RemainingPct,
			ResetTime:  b.ResetTime,
		}
	}
	return q, plan, nil
}

func mapWhamWindow(id, name, windowKind string, w *whamWindow) db.QuotaBucket {
	usedFloat := w.UsedPercent
	if usedFloat == 0 && w.PercentUsed > 0 {
		usedFloat = w.PercentUsed
	}
	if usedFloat < 0 {
		usedFloat = 0
	}
	if usedFloat > 100 {
		usedFloat = 100
	}
	usedPct := int(math.Round(usedFloat))
	remPct := 100 - usedPct
	if remPct < 0 {
		remPct = 0
	}
	return db.QuotaBucket{
		ID:                id,
		Name:              name,
		Window:            windowKind,
		RemainingFraction: float64(remPct) / 100.0,
		RemainingPct:      remPct,
		UsedPct:           usedPct,
		ResetTime:         parseWhamResetTime(w.ResetAt, w.ResetsAt),
	}
}

func parseWhamResetTime(a, b any) string {
	for _, raw := range []any{a, b} {
		if raw == nil {
			continue
		}
		switch v := raw.(type) {
		case float64:
			if v <= 0 {
				continue
			}
			sec := int64(v)
			if sec > 1e12 {
				sec /= 1000
			}
			return time.Unix(sec, 0).UTC().Format(time.RFC3339)
		case string:
			s := strings.TrimSpace(v)
			if s == "" {
				continue
			}
			return s
		}
	}
	return ""
}

// ParseCodexRateLimitHeaders extracts live 5h/weekly quota windows passively from Codex inference
// response headers (x-codex-primary-used-percent, x-codex-secondary-used-percent, etc.) so
// workspace quotas stay fresh without extra /wham/usage polling requests.
func ParseCodexRateLimitHeaders(h http.Header, now time.Time) *db.Quota {
	if h == nil {
		return nil
	}
	if now.IsZero() {
		now = time.Now()
	}

	var buckets []db.QuotaBucket
	if b, ok := parseCodexHeaderBucket(h, "x-codex-primary-used-percent", "x-codex-primary-reset-after-seconds", "codex_5h", "5-Hour Window", "5h", now); ok {
		buckets = append(buckets, b)
	}
	if b, ok := parseCodexHeaderBucket(h, "x-codex-secondary-used-percent", "x-codex-secondary-reset-after-seconds", "codex_weekly", "Weekly Window", "weekly", now); ok {
		buckets = append(buckets, b)
	}
	if len(buckets) == 0 {
		return nil
	}

	q := &db.Quota{
		Models: map[string]db.ModelQuota{},
		UsageGroups: []db.QuotaGroup{
			{
				Name:        "Codex",
				Description: "ChatGPT Codex rate-limit windows",
				Buckets:     buckets,
			},
		},
		UpdatedAt: now.UTC().Format(time.RFC3339),
	}
	for _, b := range buckets {
		q.Models[b.ID] = db.ModelQuota{
			Percentage: b.RemainingPct,
			ResetTime:  b.ResetTime,
		}
	}
	return q
}

func parseCodexHeaderBucket(h http.Header, pctHeader, resetHeader, id, name, windowKind string, now time.Time) (db.QuotaBucket, bool) {
	rawPct := strings.TrimSpace(h.Get(pctHeader))
	if rawPct == "" {
		return db.QuotaBucket{}, false
	}
	usedFloat, err := strconv.ParseFloat(rawPct, 64)
	if err != nil || math.IsNaN(usedFloat) || math.IsInf(usedFloat, 0) {
		return db.QuotaBucket{}, false
	}
	if usedFloat < 0 {
		usedFloat = 0
	}
	if usedFloat > 100 {
		usedFloat = 100
	}
	usedPct := int(math.Round(usedFloat))
	remPct := 100 - usedPct
	if remPct < 0 {
		remPct = 0
	}

	resetTime := ""
	if rawReset := strings.TrimSpace(h.Get(resetHeader)); rawReset != "" {
		if secs, sErr := strconv.ParseFloat(rawReset, 64); sErr == nil && secs > 0 {
			resetTime = now.Add(time.Duration(secs) * time.Second).UTC().Format(time.RFC3339)
		}
	}

	return db.QuotaBucket{
		ID:                id,
		Name:              name,
		Window:            windowKind,
		RemainingFraction: float64(remPct) / 100.0,
		RemainingPct:      remPct,
		UsedPct:           usedPct,
		ResetTime:         resetTime,
	}, true
}

// parseCodexRetryAfter extracts the most accurate cooldown duration from Codex 429 headers,
// falling back from Retry-After to x-codex-primary-reset-after-seconds only when primary quota is nearly exhausted.
func parseCodexRetryAfter(h http.Header) time.Duration {
	if d := parseRetryAfterHeader(h); d > 0 {
		return d
	}
	if h == nil {
		return 0
	}
	primaryUsed := -1.0
	if rawUsed := strings.TrimSpace(h.Get("x-codex-primary-used-percent")); rawUsed != "" {
		if u, err := strconv.ParseFloat(rawUsed, 64); err == nil {
			primaryUsed = u
		}
	}
	for _, key := range []string{"x-codex-primary-reset-after-seconds", "x-codex-secondary-reset-after-seconds"} {
		raw := strings.TrimSpace(h.Get(key))
		if raw == "" {
			continue
		}
		if secs, err := strconv.ParseFloat(raw, 64); err == nil && secs > 0 {
			d := time.Duration(secs) * time.Second
			if d > 6*time.Hour {
				d = 6 * time.Hour
			}
			// If primary 5h quota still has plenty of capacity (>10% remaining),
			// avoid multi-hour (>1h) lockouts caused by a transient burst/seat 429.
			if key == "x-codex-primary-reset-after-seconds" && primaryUsed >= 0 && primaryUsed < 90 && d > time.Hour {
				return 5 * time.Minute
			}
			return d
		}
	}
	return 0
}
