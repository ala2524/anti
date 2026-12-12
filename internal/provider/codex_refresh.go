package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ala2524/anti/internal/db"
	"github.com/ala2524/anti/internal/paths"
)

const (
	codexRefreshLead   = 10 * time.Minute
	codexMaxRefreshAge = 8 * 24 * time.Hour
)

var (
	codexRefreshLocksMu sync.Mutex
	codexRefreshLocks   = map[string]*sync.Mutex{}
)

func lockForCodexConnection(connID string) *sync.Mutex {
	codexRefreshLocksMu.Lock()
	defer codexRefreshLocksMu.Unlock()
	m, ok := codexRefreshLocks[connID]
	if !ok {
		m = &sync.Mutex{}
		codexRefreshLocks[connID] = m
	}
	return m
}

// NeedsCodexRefresh reports whether the Codex access token is missing, near expiry,
// or past the 8-day proactive refresh threshold.
func NeedsCodexRefresh(conn *db.ProviderConnection, now time.Time) bool {
	if conn == nil || conn.Auth == nil {
		return false
	}
	if strings.TrimSpace(conn.Auth.AccessToken) == "" {
		return strings.TrimSpace(conn.Auth.RefreshToken) != ""
	}
	if conn.Auth.ExpiryTimestamp > 0 {
		exp := time.Unix(conn.Auth.ExpiryTimestamp, 0)
		if now.Add(codexRefreshLead).After(exp) {
			return strings.TrimSpace(conn.Auth.RefreshToken) != ""
		}
	}
	if conn.LastRefreshAt > 0 && strings.TrimSpace(conn.Auth.RefreshToken) != "" {
		last := time.Unix(conn.LastRefreshAt, 0)
		if now.Sub(last) >= codexMaxRefreshAge {
			return true
		}
	}
	return false
}

// EnsureFreshCodexAuth serializes token refresh per connection ID so rotating OpenAI
// refresh tokens are never reused concurrently across parallel requests.
func EnsureFreshCodexAuth(ctx context.Context, conn *db.ProviderConnection, client *http.Client) (*db.ConnectionAuth, error) {
	if conn == nil {
		return nil, fmt.Errorf("nil provider connection")
	}
	if conn.Auth == nil {
		return nil, fmt.Errorf("connection %s has no credentials", conn.ID)
	}
	if !NeedsCodexRefresh(conn, time.Now()) {
		return conn.Auth, nil
	}

	if strings.EqualFold(conn.Status, "reauth_required") {
		return nil, &UpstreamError{
			ProviderID:  "codex",
			StatusCode:  http.StatusUnauthorized,
			Code:        "reauth_required",
			Message:     "Codex bağlantısı için yeniden giriş gerekli",
			AuthRevoked: true,
		}
	}
	if conn.IsInCooldown() {
		return nil, &UpstreamError{
			ProviderID: "codex",
			StatusCode: http.StatusTooManyRequests,
			Code:       "cooldown",
			Message:    "Codex bağlantısı cooldown durumunda",
			RetryAfter: time.Duration(conn.CooldownUntil-time.Now().Unix()) * time.Second,
		}
	}

	mu := lockForCodexConnection(conn.ID)
	mu.Lock()
	defer mu.Unlock()

	if lockDir, dErr := paths.EnsureAgentDir(); dErr == nil {
		safeID := strings.NewReplacer("/", "_", "\\", "_", ":", "_").Replace(conn.ID)
		if rel, ok, lErr := paths.AcquireFileLock(filepath.Join(lockDir, "codex-refresh-"+safeID+".lock"), true); lErr == nil && ok {
			defer rel()
		}
	}

	// Re-read the latest DB state after acquiring the lock in case another process/goroutine already rotated the token.
	if latest, err := db.GetProviderConnection(conn.ID); err == nil && latest != nil && latest.Auth != nil {
		conn.Auth = latest.Auth
		conn.LastRefreshAt = latest.LastRefreshAt
		conn.Status = latest.Status
		conn.CooldownUntil = latest.CooldownUntil
		if strings.EqualFold(conn.Status, "reauth_required") {
			return nil, &UpstreamError{
				ProviderID:  "codex",
				StatusCode:  http.StatusUnauthorized,
				Code:        "reauth_required",
				Message:     "Codex bağlantısı için yeniden giriş gerekli",
				AuthRevoked: true,
			}
		}
		if !NeedsCodexRefresh(conn, time.Now()) {
			return conn.Auth, nil
		}
	}

	if strings.TrimSpace(conn.Auth.RefreshToken) == "" {
		return conn.Auth, nil
	}

	form := url.Values{}
	form.Set("grant_type", "refresh_token")
	form.Set("client_id", codexClientID)
	form.Set("refresh_token", conn.Auth.RefreshToken)
	form.Set("scope", codexScope)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, codexTokenURLFn(), strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	refreshClient := &http.Client{Timeout: 20 * time.Second}
	if client != nil && client.Transport != nil {
		refreshClient.Transport = client.Transport
	}
	resp, err := refreshClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		code, msg := extractUpstreamErrorMessage(body, resp.StatusCode)
		retryAfter := parseRetryAfterHeader(resp.Header)
		upErr := &UpstreamError{
			ProviderID:  "codex",
			StatusCode:  resp.StatusCode,
			Code:        code,
			Message:     msg,
			RetryAfter:  retryAfter,
			AuthRevoked: resp.StatusCode == http.StatusUnauthorized || strings.Contains(strings.ToLower(msg), "invalid_grant") || strings.Contains(strings.ToLower(msg), "reused"),
		}
		if upErr.AuthRevoked {
			_ = db.SetConnectionStatus(conn.ID, "reauth_required", msg)
		} else if resp.StatusCode == http.StatusTooManyRequests {
			wait := retryAfter
			if wait <= 0 {
				wait = 300 * time.Second
			}
			_ = db.SetConnectionCooldown(conn.ID, time.Now().Unix()+int64(wait.Seconds()), msg)
		}
		return nil, upErr
	}

	var refreshed codexTokenResponse
	if err := json.Unmarshal(body, &refreshed); err != nil {
		return nil, fmt.Errorf("parse codex refresh response: %w", err)
	}

	now := time.Now().Unix()
	next := *conn.Auth
	if strings.TrimSpace(refreshed.AccessToken) != "" {
		next.AccessToken = refreshed.AccessToken
	}
	if strings.TrimSpace(refreshed.RefreshToken) != "" {
		next.RefreshToken = refreshed.RefreshToken
	}
	if strings.TrimSpace(refreshed.IDToken) != "" {
		next.IDToken = refreshed.IDToken
	}
	if refreshed.ExpiresIn > 0 {
		next.ExpiresIn = refreshed.ExpiresIn
		next.ExpiryTimestamp = now + refreshed.ExpiresIn
	} else {
		next.ExpiryTimestamp = now + 3600
	}

	if err := db.UpdateConnectionAuth(conn.ID, &next, now); err != nil {
		return nil, fmt.Errorf("persist refreshed codex auth: %w", err)
	}
	conn.Auth = &next
	conn.LastRefreshAt = now
	return &next, nil
}
