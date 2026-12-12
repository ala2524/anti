package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	"github.com/ala2524/anti/internal/crypto"
)

// WorkspaceInfo describes an organization/workspace available on a provider account (e.g. Codex ChatGPT-Account-ID).
type WorkspaceInfo struct {
	ID             string `json:"id"`
	Name           string `json:"name,omitempty"`
	CustomName     bool   `json:"custom_name,omitempty"`
	Hidden         bool   `json:"hidden,omitempty"`
	Role           string `json:"role,omitempty"`
	PlanType       string `json:"plan_type,omitempty"`
	Structure      string `json:"structure,omitempty"`
	IsDefault      bool   `json:"is_default,omitempty"`
	Enabled        bool   `json:"enabled"`
	CooldownUntil  int64  `json:"cooldown_until,omitempty"`
	CooldownReason string `json:"cooldown_reason,omitempty"`
	Quota          *Quota `json:"quota,omitempty"`
}

// IsInCooldown reports whether this workspace is currently paused due to rate limiting.
func (w WorkspaceInfo) IsInCooldown() bool {
	return w.CooldownUntil > time.Now().Unix()
}

// ConnectionAuth holds sensitive credentials encrypted at rest in provider_connections.secret_json.
type ConnectionAuth struct {
	AccessToken     string            `json:"access_token,omitempty"`
	RefreshToken    string            `json:"refresh_token,omitempty"`
	IDToken         string            `json:"id_token,omitempty"`
	ExpiryTimestamp int64             `json:"expiry_timestamp,omitempty"`
	ExpiresIn       int64             `json:"expires_in,omitempty"`
	StaticAuth      string            `json:"api_key,omitempty"`
	ExtraHeaders    map[string]string `json:"extra_headers,omitempty"`
}

// ProviderConnection represents a connected AI provider account or OpenAI-compatible endpoint.
type ProviderConnection struct {
	ID            string            `json:"id"`
	ProviderID    string            `json:"provider_id"`
	Adapter       string            `json:"adapter"`
	Label         string            `json:"label"`
	Email         string            `json:"email,omitempty"`
	BaseURL       string            `json:"base_url,omitempty"`
	WorkspaceID   string            `json:"workspace_id,omitempty"`
	WorkspaceName string            `json:"workspace_name,omitempty"`
	Workspaces    []WorkspaceInfo   `json:"workspaces,omitempty"`
	PlanType      string            `json:"plan_type,omitempty"`
	AuthType      string          `json:"auth_type"`
	Auth          *ConnectionAuth `json:"-"`
	Quota         *Quota          `json:"quota,omitempty"`
	Models        []string          `json:"models,omitempty"`
	Status        string            `json:"status"`
	StatusReason  string            `json:"status_reason,omitempty"`
	Priority      int               `json:"priority"`
	Enabled       bool              `json:"enabled"`
	CooldownUntil int64             `json:"cooldown_until"`
	LastRefreshAt int64             `json:"last_refresh_at"`
	LastUsedAt    int64             `json:"last_used_at"`
	CreatedAt     int64             `json:"created_at"`
}

// IsInCooldown reports whether this connection is temporarily paused due to upstream rate limiting or overload.
func (c *ProviderConnection) IsInCooldown() bool {
	return c != nil && c.CooldownUntil > time.Now().Unix()
}

// APIKeyRecord represents a locally managed API key (`anti_sk_...`) with routing and quota controls.
type APIKeyRecord struct {
	ID                 string   `json:"id"`
	Name               string   `json:"name"`
	KeyPrefix          string   `json:"key_prefix"`
	KeyHash            string   `json:"-"`
	RoutingMode        string   `json:"routing_mode"`
	AllowedProviders   []string `json:"allowed_providers,omitempty"`
	AllowedConnections []string `json:"allowed_connections,omitempty"`
	PinnedConnectionID string   `json:"pinned_connection_id,omitempty"`
	PinnedWorkspaceID  string   `json:"pinned_workspace_id,omitempty"`
	AllowedModels      []string `json:"allowed_models,omitempty"`
	RPMLimit           int      `json:"rpm_limit"`
	DailyReqLimit      int      `json:"daily_req_limit"`
	MinQuotaPct        int      `json:"min_quota_pct"`
	Enabled            bool     `json:"enabled"`
	ExpiresAt          int64    `json:"expires_at"`
	CreatedAt          int64    `json:"created_at"`
	LastUsedAt         int64    `json:"last_used_at"`
}

// ProxyUsageLog records metadata for a single proxied request (never prompts or secrets).
type ProxyUsageLog struct {
	ID               int64  `json:"id"`
	Timestamp        int64  `json:"timestamp"`
	APIKeyID         string `json:"api_key_id"`
	ConnectionID     string `json:"connection_id"`
	ProviderID       string `json:"provider_id"`
	WorkspaceID      string `json:"workspace_id,omitempty"`
	Model            string `json:"model"`
	Endpoint         string `json:"endpoint"`
	StatusCode       int    `json:"status_code"`
	PromptTokens     int     `json:"prompt_tokens"`
	CompletionTokens int     `json:"completion_tokens"`
	LatencyMS        int64   `json:"latency_ms"`
	ErrorCode        string  `json:"error_code,omitempty"`
	EstimatedCostUSD float64 `json:"estimated_cost_usd,omitempty"`
}

// UsageBucketSummary holds aggregated stats for a key, provider, model, or connection.
type UsageBucketSummary struct {
	ID               string  `json:"id"`
	ProviderID       string  `json:"provider_id,omitempty"`
	Model            string  `json:"model,omitempty"`
	TotalRequests    int     `json:"total_requests"`
	SuccessRequests  int     `json:"success_requests"`
	ErrorRequests    int     `json:"error_requests"`
	RateLimitedCount int     `json:"rate_limited_count"`
	PromptTokens     int     `json:"prompt_tokens"`
	CompletionTokens int     `json:"completion_tokens"`
	AvgLatencyMS     int64   `json:"avg_latency_ms"`
	EstimatedCostUSD float64 `json:"estimated_cost_usd,omitempty"`
	InputPricePerM   float64 `json:"input_price_per_m,omitempty"`
	OutputPricePerM  float64 `json:"output_price_per_m,omitempty"`
	IsSubscription   bool    `json:"is_subscription,omitempty"`
}

// UsageTimeBucket holds aggregated request and token counts for a time window bucket.
type UsageTimeBucket struct {
	BucketUnix       int64 `json:"bucket_unix"`
	Requests         int   `json:"requests"`
	ErrorRequests    int   `json:"error_requests"`
	PromptTokens     int   `json:"prompt_tokens"`
	CompletionTokens int   `json:"completion_tokens"`
}

// UsageSummary summarizes gateway activity since a timestamp.
type UsageSummary struct {
	SinceUnix        int64                `json:"since_unix"`
	TotalRequests    int                  `json:"total_requests"`
	SuccessRequests  int                  `json:"success_requests"`
	ErrorRequests    int                  `json:"error_requests"`
	RateLimitedCount int                  `json:"rate_limited_count"`
	PromptTokens     int                  `json:"prompt_tokens"`
	CompletionTokens int                  `json:"completion_tokens"`
	AvgLatencyMS     int64                `json:"avg_latency_ms"`
	EstimatedCostUSD float64              `json:"estimated_cost_usd,omitempty"`
	ByProvider       []UsageBucketSummary `json:"by_provider,omitempty"`
	ByModel          []UsageBucketSummary `json:"by_model,omitempty"`
	ByKey            []UsageBucketSummary `json:"by_key,omitempty"`
	TimeSeries       []UsageTimeBucket    `json:"time_series,omitempty"`
}

func marshalStringSlice(items []string) string {
	if len(items) == 0 {
		return "[]"
	}
	b, err := json.Marshal(items)
	if err != nil {
		return "[]"
	}
	return string(b)
}

func unmarshalStringSlice(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "null" {
		return nil
	}
	var out []string
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil
	}
	return out
}

func marshalWorkspaces(items []WorkspaceInfo) string {
	if len(items) == 0 {
		return "[]"
	}
	b, err := json.Marshal(items)
	if err != nil {
		return "[]"
	}
	return string(b)
}

func unmarshalWorkspaces(raw string) []WorkspaceInfo {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "null" {
		return nil
	}
	var out []WorkspaceInfo
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil
	}
	return out
}

func encryptJSON(key []byte, v any) (string, error) {
	if v == nil {
		return "", nil
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return crypto.EncryptValue(key, string(raw))
}

func decryptAuthJSON(key []byte, cipherText string) (*ConnectionAuth, error) {
	if strings.TrimSpace(cipherText) == "" {
		return &ConnectionAuth{}, nil
	}
	plain, err := crypto.DecryptValue(key, cipherText)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(plain) == "" {
		return &ConnectionAuth{}, nil
	}
	var sec ConnectionAuth
	if err := json.Unmarshal([]byte(plain), &sec); err != nil {
		return nil, err
	}
	return &sec, nil
}

func decryptQuotaJSON(key []byte, cipherText string) *Quota {
	if strings.TrimSpace(cipherText) == "" {
		return nil
	}
	plain, err := crypto.DecryptValue(key, cipherText)
	if err != nil || strings.TrimSpace(plain) == "" {
		return nil
	}
	var q Quota
	if err := json.Unmarshal([]byte(plain), &q); err != nil {
		return nil
	}
	return &q
}

// UpsertProviderConnection creates or updates a provider connection, encrypting secret and quota fields.
// When ID is empty, Codex connections match by (provider_id, email, workspace_id) if email is set,
// otherwise by (provider_id, label).
func UpsertProviderConnection(c *ProviderConnection) (*ProviderConnection, error) {
	if c == nil {
		return nil, fmt.Errorf("nil provider connection")
	}
	c.ProviderID = strings.ToLower(strings.TrimSpace(c.ProviderID))
	c.Adapter = strings.TrimSpace(c.Adapter)
	c.Label = strings.TrimSpace(c.Label)
	c.Email = strings.TrimSpace(c.Email)
	c.WorkspaceID = strings.TrimSpace(c.WorkspaceID)
	c.WorkspaceName = strings.TrimSpace(c.WorkspaceName)
	c.BaseURL = strings.TrimRight(strings.TrimSpace(c.BaseURL), "/")
	if c.ProviderID == "" {
		return nil, fmt.Errorf("provider_id is required")
	}
	if c.Adapter == "" {
		return nil, fmt.Errorf("adapter is required")
	}
	if c.Label == "" {
		c.Label = firstNonEmpty(c.Email, c.ProviderID)
	}
	if c.AuthType == "" {
		c.AuthType = "api_key"
	}
	if c.Status == "" {
		c.Status = "active"
	}
	if c.Priority == 0 {
		c.Priority = 100
	}

	conn, _, err := openDB()
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	key, err := crypto.EnsureMasterKey()
	if err != nil {
		return nil, err
	}

	now := time.Now().Unix()
	if c.CreatedAt == 0 {
		c.CreatedAt = now
	}

	if c.ID == "" {
		var existingID string
		if c.ProviderID == "codex" && c.Email != "" {
			// Enforce 1 email = 1 OAuth session for Codex so rotating refresh tokens are never duplicated across rows.
			_ = conn.QueryRow(
				`SELECT id FROM provider_connections WHERE provider_id = 'codex' AND lower(email) = lower(?) LIMIT 1`,
				c.Email,
			).Scan(&existingID)
		} else if c.Email != "" && c.WorkspaceID != "" {
			_ = conn.QueryRow(
				`SELECT id FROM provider_connections WHERE provider_id = ? AND lower(email) = lower(?) AND workspace_id = ? LIMIT 1`,
				c.ProviderID, c.Email, c.WorkspaceID,
			).Scan(&existingID)
		} else if c.Email != "" {
			_ = conn.QueryRow(
				`SELECT id FROM provider_connections WHERE provider_id = ? AND lower(email) = lower(?) LIMIT 1`,
				c.ProviderID, c.Email,
			).Scan(&existingID)
		} else {
			_ = conn.QueryRow(
				`SELECT id FROM provider_connections WHERE provider_id = ? AND lower(label) = lower(?) LIMIT 1`,
				c.ProviderID, c.Label,
			).Scan(&existingID)
		}
		if existingID != "" {
			c.ID = existingID
			var prevWSRaw, prevActiveWS, prevActiveWSName string
			if conn.QueryRow(
				`SELECT COALESCE(workspaces_json,'[]'), COALESCE(workspace_id,''), COALESCE(workspace_name,'') FROM provider_connections WHERE id = ?`,
				existingID,
			).Scan(&prevWSRaw, &prevActiveWS, &prevActiveWSName) == nil {
				prevWS := unmarshalWorkspaces(prevWSRaw)
				if len(prevWS) > 0 {
					c.Workspaces = MergeWorkspaces(prevWS, c.Workspaces)
				}
				if c.WorkspaceID == "" && prevActiveWS != "" {
					c.WorkspaceID = prevActiveWS
					c.WorkspaceName = prevActiveWSName
				}
			}
		} else {
			c.ID = newID()
		}
	}

	secPayload := c.Auth
	if secPayload == nil {
		secPayload = &ConnectionAuth{}
	}
	encSecret, err := encryptJSON(key, secPayload)
	if err != nil {
		return nil, fmt.Errorf("encrypt connection secret: %w", err)
	}
	encQuota, err := encryptJSON(key, c.Quota)
	if err != nil {
		return nil, fmt.Errorf("encrypt connection quota: %w", err)
	}

	enabledInt := 0
	if c.Enabled {
		enabledInt = 1
	}

	_, err = conn.Exec(`
		INSERT INTO provider_connections (
			id, provider_id, adapter, label, email, base_url,
			workspace_id, workspace_name, workspaces_json, plan_type,
			auth_type, secret_json, quota_json, models_json,
			status, status_reason, priority, enabled, cooldown_until,
			last_refresh_at, last_used_at, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			provider_id = excluded.provider_id,
			adapter = excluded.adapter,
			label = excluded.label,
			email = excluded.email,
			base_url = excluded.base_url,
			workspace_id = excluded.workspace_id,
			workspace_name = excluded.workspace_name,
			workspaces_json = excluded.workspaces_json,
			plan_type = excluded.plan_type,
			auth_type = excluded.auth_type,
			secret_json = excluded.secret_json,
			quota_json = CASE WHEN excluded.quota_json = '' THEN provider_connections.quota_json ELSE excluded.quota_json END,
			models_json = CASE WHEN excluded.models_json = '[]' THEN provider_connections.models_json ELSE excluded.models_json END,
			status = excluded.status,
			status_reason = excluded.status_reason,
			priority = excluded.priority,
			enabled = excluded.enabled,
			cooldown_until = excluded.cooldown_until,
			last_refresh_at = CASE WHEN excluded.last_refresh_at > 0 THEN excluded.last_refresh_at ELSE provider_connections.last_refresh_at END
	`,
		c.ID, c.ProviderID, c.Adapter, c.Label, c.Email, c.BaseURL,
		c.WorkspaceID, c.WorkspaceName, marshalWorkspaces(c.Workspaces), c.PlanType,
		c.AuthType, encSecret, encQuota, marshalStringSlice(c.Models),
		c.Status, c.StatusReason, c.Priority, enabledInt, c.CooldownUntil,
		c.LastRefreshAt, c.LastUsedAt, c.CreatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("upsert provider_connection: %w", err)
	}

	copyVal := *c
	return &copyVal, nil
}

func scanProviderConnection(scanner interface{ Scan(dest ...any) error }, key []byte, keyErr error) (ProviderConnection, error) {
	var c ProviderConnection
	var wsRaw, modelsRaw, secRaw, quotaRaw string
	var enabledInt int
	if err := scanner.Scan(
		&c.ID, &c.ProviderID, &c.Adapter, &c.Label, &c.Email, &c.BaseURL,
		&c.WorkspaceID, &c.WorkspaceName, &wsRaw, &c.PlanType,
		&c.AuthType, &secRaw, &quotaRaw, &modelsRaw,
		&c.Status, &c.StatusReason, &c.Priority, &enabledInt, &c.CooldownUntil,
		&c.LastRefreshAt, &c.LastUsedAt, &c.CreatedAt,
	); err != nil {
		return c, err
	}
	c.Enabled = enabledInt != 0
	c.Workspaces = unmarshalWorkspaces(wsRaw)
	c.Models = unmarshalStringSlice(modelsRaw)
	if keyErr == nil {
		if sec, err := decryptAuthJSON(key, secRaw); err == nil {
			c.Auth = sec
		}
		c.Quota = decryptQuotaJSON(key, quotaRaw)
	}
	return c, nil
}

const providerSelectCols = `id, provider_id, adapter, label, COALESCE(email,''), COALESCE(base_url,''),
	COALESCE(workspace_id,''), COALESCE(workspace_name,''), COALESCE(workspaces_json,'[]'), COALESCE(plan_type,''),
	auth_type, secret_json, COALESCE(quota_json,''), COALESCE(models_json,'[]'),
	COALESCE(status,'active'), COALESCE(status_reason,''), COALESCE(priority,100), COALESCE(enabled,1), COALESCE(cooldown_until,0),
	COALESCE(last_refresh_at,0), COALESCE(last_used_at,0), created_at`

// ListProviderConnections returns stored provider connections ordered by priority, then creation time.
func ListProviderConnections(providerFilter string) ([]ProviderConnection, error) {
	conn, _, err := openDB()
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	var rows *sql.Rows
	filter := strings.ToLower(strings.TrimSpace(providerFilter))
	if filter != "" {
		rows, err = conn.Query(`SELECT `+providerSelectCols+` FROM provider_connections WHERE provider_id = ? ORDER BY priority ASC, created_at ASC`, filter)
	} else {
		rows, err = conn.Query(`SELECT ` + providerSelectCols + ` FROM provider_connections ORDER BY priority ASC, created_at ASC`)
	}
	if err != nil {
		return nil, fmt.Errorf("query provider_connections: %w", err)
	}
	defer rows.Close()

	key, keyErr := crypto.LoadMasterKey()
	var out []ProviderConnection
	for rows.Next() {
		c, scanErr := scanProviderConnection(rows, key, keyErr)
		if scanErr != nil {
			return nil, scanErr
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// GetProviderConnection matches by exact ID (direct indexed lookup), exact label/email (case-insensitive), or prefix/substring.
func GetProviderConnection(query string) (*ProviderConnection, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return nil, fmt.Errorf("empty connection identifier")
	}
	conn, _, err := openDB()
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	key, keyErr := crypto.LoadMasterKey()
	row := conn.QueryRow(`SELECT `+providerSelectCols+` FROM provider_connections WHERE id = ? LIMIT 1`, q)
	if c, scanErr := scanProviderConnection(row, key, keyErr); scanErr == nil {
		return &c, nil
	} else if scanErr != sql.ErrNoRows {
		return nil, scanErr
	}

	all, err := ListProviderConnections("")
	if err != nil {
		return nil, err
	}
	for i := range all {
		if strings.EqualFold(all[i].Label, q) || (all[i].Email != "" && strings.EqualFold(all[i].Email, q)) {
			return &all[i], nil
		}
	}
	low := strings.ToLower(q)
	for i := range all {
		if strings.HasPrefix(strings.ToLower(all[i].ID), low) ||
			strings.Contains(strings.ToLower(all[i].Label), low) ||
			(all[i].Email != "" && strings.Contains(strings.ToLower(all[i].Email), low)) {
			return &all[i], nil
		}
	}
	return nil, fmt.Errorf("provider connection %q not found", query)
}

// DeleteProviderConnection removes a provider connection by ID.
func DeleteProviderConnection(id string) error {
	conn, _, err := openDB()
	if err != nil {
		return err
	}
	defer conn.Close()
	res, err := conn.Exec(`DELETE FROM provider_connections WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("provider connection %q not found", id)
	}
	return nil
}

// UpdateConnectionAuth atomically updates the encrypted credentials and last_refresh_at timestamp.
func UpdateConnectionAuth(id string, auth *ConnectionAuth, lastRefreshAt int64) error {
	conn, _, err := openDB()
	if err != nil {
		return err
	}
	defer conn.Close()

	key, err := crypto.EnsureMasterKey()
	if err != nil {
		return err
	}
	encAuth, err := encryptJSON(key, auth)
	if err != nil {
		return err
	}
	_, err = conn.Exec(
		`UPDATE provider_connections SET secret_json = ?, last_refresh_at = ?, status = 'active', status_reason = '' WHERE id = ?`,
		encAuth, lastRefreshAt, id,
	)
	return err
}

// MergeWorkspaces merges newly discovered workspaces with previously saved ones,
// preserving existing Enabled/Cooldown/Quota state and defaulting newly discovered workspaces to Enabled=true.
func MergeWorkspaces(existing, incoming []WorkspaceInfo) []WorkspaceInfo {
	byID := map[string]WorkspaceInfo{}
	var order []string

	addOrMerge := func(ws WorkspaceInfo, fromExisting bool) {
		ws.ID = strings.TrimSpace(ws.ID)
		if ws.ID == "" {
			return
		}
		prev, exists := byID[ws.ID]
		if !exists {
			if !fromExisting {
				// Newly discovered workspaces are enabled by default unless explicitly set otherwise.
				ws.Enabled = true
			}
			byID[ws.ID] = ws
			order = append(order, ws.ID)
			return
		}
		if prev.Hidden {
			prev.Enabled = false
		}
		if ws.Name != "" && !(prev.CustomName && prev.Name != "") {
			prev.Name = ws.Name
		}
		if ws.CustomName {
			prev.CustomName = true
		}
		if ws.Hidden {
			prev.Hidden = true
			prev.Enabled = false
		}
		if ws.Role != "" {
			prev.Role = ws.Role
		}
		if ws.PlanType != "" {
			prev.PlanType = ws.PlanType
		}
		if ws.Structure != "" {
			prev.Structure = ws.Structure
		}
		if ws.IsDefault {
			prev.IsDefault = true
		}
		if ws.Quota != nil {
			prev.Quota = ws.Quota
		}
		if ws.CooldownUntil > prev.CooldownUntil {
			prev.CooldownUntil = ws.CooldownUntil
			prev.CooldownReason = ws.CooldownReason
		}
		byID[ws.ID] = prev
	}

	for _, w := range existing {
		addOrMerge(w, true)
	}
	for _, w := range incoming {
		addOrMerge(w, false)
	}
	out := make([]WorkspaceInfo, 0, len(order))
	for _, id := range order {
		out = append(out, byID[id])
	}
	return out
}

// UpdateConnectionWorkspace updates the active workspace ID and name on a connection,
// syncing the connection's displayed quota and plan type from that workspace if cached.
func UpdateConnectionWorkspace(id, workspaceID, workspaceName string) error {
	conn, _, err := openDB()
	if err != nil {
		return err
	}
	targetWS := strings.TrimSpace(workspaceID)
	targetName := strings.TrimSpace(workspaceName)

	var wsRaw string
	_ = conn.QueryRow(`SELECT COALESCE(workspaces_json,'') FROM provider_connections WHERE id = ?`, id).Scan(&wsRaw)
	var syncedQuota *Quota
	var syncedPlan string
	for _, ws := range unmarshalWorkspaces(wsRaw) {
		if ws.ID == targetWS {
			if targetName == "" && ws.Name != "" {
				targetName = ws.Name
			}
			syncedPlan = strings.TrimSpace(ws.PlanType)
			syncedQuota = ws.Quota
			break
		}
	}

	res, err := conn.Exec(
		`UPDATE provider_connections SET workspace_id = ?, workspace_name = ? WHERE id = ?`,
		targetWS, targetName, id,
	)
	_ = conn.Close()
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("provider connection %q not found", id)
	}
	if syncedQuota != nil {
		return UpdateConnectionQuota(id, syncedQuota, syncedPlan)
	}
	return nil
}

// UpdateConnectionWorkspaces replaces workspaces_json and optionally updates active workspace ID/name.
func UpdateConnectionWorkspaces(id string, workspaces []WorkspaceInfo, activeWSID, activeWSName string) error {
	conn, _, err := openDB()
	if err != nil {
		return err
	}
	defer conn.Close()
	if strings.TrimSpace(activeWSID) != "" {
		_, err = conn.Exec(
			`UPDATE provider_connections SET workspaces_json = ?, workspace_id = ?, workspace_name = ? WHERE id = ?`,
			marshalWorkspaces(workspaces), strings.TrimSpace(activeWSID), strings.TrimSpace(activeWSName), id,
		)
	} else {
		_, err = conn.Exec(
			`UPDATE provider_connections SET workspaces_json = ? WHERE id = ?`,
			marshalWorkspaces(workspaces), id,
		)
	}
	return err
}

// mutateConnectionWorkspacesTx performs an atomic BEGIN IMMEDIATE read-modify-write on workspaces_json
// so concurrent workspace quota updates and 429 cooldown writes never overwrite each other.
func mutateConnectionWorkspacesTx(
	connID string,
	fn func(c *ProviderConnection) (updated []WorkspaceInfo, activeID, activeName string, updateActive bool, err error),
) (*ProviderConnection, error) {
	target, err := GetProviderConnection(connID)
	if err != nil {
		return nil, err
	}
	conn, _, err := openDB()
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	ctx := context.Background()
	var freshID string
	err = func() error {
		sqlConn, err := conn.Conn(ctx)
		if err != nil {
			return err
		}
		defer sqlConn.Close()

		if _, err := sqlConn.ExecContext(ctx, `BEGIN IMMEDIATE`); err != nil {
			return fmt.Errorf("begin immediate workspaces tx: %w", err)
		}
		committed := false
		defer func() {
			if !committed {
				_, _ = sqlConn.ExecContext(ctx, `ROLLBACK`)
			}
		}()

		key, keyErr := crypto.LoadMasterKey()
		row := sqlConn.QueryRowContext(ctx, `SELECT `+providerSelectCols+` FROM provider_connections WHERE id = ? LIMIT 1`, target.ID)
		fresh, scanErr := scanProviderConnection(row, key, keyErr)
		if scanErr != nil {
			return scanErr
		}

		updated, activeID, activeName, updateActive, fnErr := fn(&fresh)
		if fnErr != nil {
			return fnErr
		}
		if updated == nil {
			updated = fresh.Workspaces
		}
		wsRaw := marshalWorkspaces(updated)
		if updateActive {
			_, err = sqlConn.ExecContext(
				ctx,
				`UPDATE provider_connections SET workspaces_json = ?, workspace_id = ?, workspace_name = ? WHERE id = ?`,
				wsRaw, activeID, activeName, fresh.ID,
			)
		} else {
			_, err = sqlConn.ExecContext(
				ctx,
				`UPDATE provider_connections SET workspaces_json = ? WHERE id = ?`,
				wsRaw, fresh.ID,
			)
		}
		if err != nil {
			return err
		}
		if _, err := sqlConn.ExecContext(ctx, `COMMIT`); err != nil {
			return err
		}
		committed = true
		freshID = fresh.ID
		return nil
	}()
	if err != nil {
		return nil, err
	}
	return GetProviderConnection(freshID)
}

// SetWorkspacesEnabled toggles which workspaces on a connection are enabled (or selects all),
// optionally updating the default active workspace_id.
func SetWorkspacesEnabled(connID string, enabledIDs []string, selectAll bool, defaultWSID string) (*ProviderConnection, error) {
	allow := map[string]bool{}
	for _, id := range enabledIDs {
		if t := strings.TrimSpace(id); t != "" {
			allow[t] = true
		}
	}
	return mutateConnectionWorkspacesTx(connID, func(c *ProviderConnection) ([]WorkspaceInfo, string, string, bool, error) {
		for i := range c.Workspaces {
			if c.Workspaces[i].Hidden {
				c.Workspaces[i].Enabled = false
				continue
			}
			if selectAll {
				c.Workspaces[i].Enabled = true
			} else {
				c.Workspaces[i].Enabled = allow[c.Workspaces[i].ID]
			}
		}
		activeID := c.WorkspaceID
		activeName := c.WorkspaceName
		if strings.TrimSpace(defaultWSID) != "" {
			activeID = strings.TrimSpace(defaultWSID)
			for _, ws := range c.Workspaces {
				if ws.ID == activeID {
					if ws.Name != "" {
						activeName = ws.Name
					}
					break
				}
			}
		}
		return c.Workspaces, activeID, activeName, activeID != "" || activeName != "", nil
	})
}

// UpdateWorkspaceMeta updates custom name and/or hidden state on a single workspace in a connection.
func UpdateWorkspaceMeta(connID, workspaceID string, name *string, hidden *bool) (*ProviderConnection, error) {
	wsID := strings.TrimSpace(workspaceID)
	if wsID == "" {
		return nil, fmt.Errorf("workspace_id is required")
	}
	return mutateConnectionWorkspacesTx(connID, func(c *ProviderConnection) ([]WorkspaceInfo, string, string, bool, error) {
		found := false
		activeID := ""
		activeName := ""
		updateActive := false
		for i := range c.Workspaces {
			if c.Workspaces[i].ID != wsID {
				continue
			}
			found = true
			if name != nil {
				trimmed := strings.TrimSpace(*name)
				if trimmed == "" {
					return nil, "", "", false, fmt.Errorf("workspace name cannot be empty")
				}
				c.Workspaces[i].Name = trimmed
				c.Workspaces[i].CustomName = true
				if c.Workspaces[i].ID == c.WorkspaceID {
					activeID = c.WorkspaceID
					activeName = trimmed
					updateActive = true
				}
			}
			if hidden != nil {
				c.Workspaces[i].Hidden = *hidden
				if *hidden {
					c.Workspaces[i].Enabled = false
				}
			}
			break
		}
		if !found {
			return nil, "", "", false, fmt.Errorf("workspace %q not found on connection %q", wsID, c.ID)
		}
		return c.Workspaces, activeID, activeName, updateActive, nil
	})
}

// DeleteWorkspace removes a workspace from a connection's stored workspaces list.
// If the deleted workspace was active, it falls back to the first remaining non-hidden enabled
// or non-hidden workspace, or clears workspace_id if none remain.
func DeleteWorkspace(connID, workspaceID string) (*ProviderConnection, error) {
	wsID := strings.TrimSpace(workspaceID)
	if wsID == "" {
		return nil, fmt.Errorf("workspace_id is required")
	}
	return mutateConnectionWorkspacesTx(connID, func(c *ProviderConnection) ([]WorkspaceInfo, string, string, bool, error) {
		remaining := make([]WorkspaceInfo, 0, len(c.Workspaces))
		removed := false
		for _, ws := range c.Workspaces {
			if ws.ID == wsID {
				removed = true
				continue
			}
			remaining = append(remaining, ws)
		}
		if !removed {
			return nil, "", "", false, fmt.Errorf("workspace %q not found on connection %q", wsID, c.ID)
		}

		activeID := c.WorkspaceID
		activeName := c.WorkspaceName
		if c.WorkspaceID == wsID {
			activeID = ""
			activeName = ""
			for _, ws := range remaining {
				if !ws.Hidden && ws.Enabled {
					activeID = ws.ID
					activeName = ws.Name
					break
				}
			}
			if activeID == "" {
				for _, ws := range remaining {
					if !ws.Hidden {
						activeID = ws.ID
						activeName = ws.Name
						break
					}
				}
			}
		}
		return remaining, activeID, activeName, true, nil
	})
}

// SetWorkspaceCooldown applies or clears a cooldown on a single workspace inside a connection.
func SetWorkspaceCooldown(connID, workspaceID string, until int64, reason string) error {
	wsID := strings.TrimSpace(workspaceID)
	if wsID == "" {
		return SetConnectionCooldown(connID, until, reason)
	}
	fallbackToConn := false
	_, err := mutateConnectionWorkspacesTx(connID, func(c *ProviderConnection) ([]WorkspaceInfo, string, string, bool, error) {
		if len(c.Workspaces) == 0 {
			fallbackToConn = true
			return c.Workspaces, "", "", false, nil
		}
		found := false
		for i := range c.Workspaces {
			if c.Workspaces[i].ID == wsID {
				c.Workspaces[i].CooldownUntil = until
				c.Workspaces[i].CooldownReason = strings.TrimSpace(reason)
				found = true
				break
			}
		}
		if !found {
			fallbackToConn = true
		}
		return c.Workspaces, "", "", false, nil
	})
	if err != nil {
		return err
	}
	if fallbackToConn {
		return SetConnectionCooldown(connID, until, reason)
	}
	return nil
}

const quotaResetJitterSec = 60

// MergeObservedQuota merges an incoming passive/live quota snapshot with an existing one.
// Within the same active reset window, usage counters are kept monotonic (never regressing
// on out-of-order concurrent responses), while rolled-over windows or missing buckets are updated.
func MergeObservedQuota(existing, incoming *Quota) *Quota {
	return mergeObservedQuotaAt(existing, incoming, time.Now())
}

func mergeObservedQuotaAt(existing, incoming *Quota, now time.Time) *Quota {
	if existing == nil {
		return cloneQuota(incoming)
	}
	if incoming == nil {
		return cloneQuota(existing)
	}
	merged := cloneQuota(incoming)
	if strings.TrimSpace(merged.UpdatedAt) == "" {
		merged.UpdatedAt = now.UTC().Format(time.RFC3339)
	}

	// Build lookup of existing buckets by group name + bucket ID/window.
	findExistingBucket := func(groupName string, b QuotaBucket) (QuotaBucket, bool) {
		for _, eg := range existing.UsageGroups {
			if groupName != "" && !strings.EqualFold(eg.Name, groupName) && len(existing.UsageGroups) > 1 {
				continue
			}
			for _, eb := range eg.Buckets {
				if (b.ID != "" && strings.EqualFold(eb.ID, b.ID)) ||
					(b.Window != "" && strings.EqualFold(eb.Window, b.Window)) {
					return eb, true
				}
			}
		}
		return QuotaBucket{}, false
	}

	seenKeys := make(map[string]bool)
	for gi := range merged.UsageGroups {
		g := &merged.UsageGroups[gi]
		for bi := range g.Buckets {
			b := &g.Buckets[bi]
			key := strings.ToLower(b.ID + "|" + b.Window)
			seenKeys[key] = true
			eb, ok := findExistingBucket(g.Name, *b)
			if !ok {
				continue
			}
			exRT, exErr := time.Parse(time.RFC3339, strings.TrimSpace(eb.ResetTime))
			inRT, inErr := time.Parse(time.RFC3339, strings.TrimSpace(b.ResetTime))
			sameActiveWindow := exErr == nil && inErr == nil &&
				exRT.After(now) &&
				!inRT.After(exRT.Add(quotaResetJitterSec*time.Second))
			if sameActiveWindow && (eb.UsedPct > b.UsedPct || eb.RemainingPct < b.RemainingPct) {
				b.UsedPct = eb.UsedPct
				b.RemainingPct = eb.RemainingPct
				b.RemainingFraction = eb.RemainingFraction
				if eb.ResetTime != "" {
					b.ResetTime = eb.ResetTime
				}
			}
		}
	}

	// Preserve existing buckets missing from partial incoming snapshots (e.g. only 5h reported).
	for _, eg := range existing.UsageGroups {
		var missing []QuotaBucket
		for _, eb := range eg.Buckets {
			key := strings.ToLower(eb.ID + "|" + eb.Window)
			if !seenKeys[key] {
				missing = append(missing, eb)
			}
		}
		if len(missing) == 0 {
			continue
		}
		appended := false
		for gi := range merged.UsageGroups {
			if strings.EqualFold(merged.UsageGroups[gi].Name, eg.Name) || len(merged.UsageGroups) == 1 {
				merged.UsageGroups[gi].Buckets = append(merged.UsageGroups[gi].Buckets, missing...)
				appended = true
				break
			}
		}
		if !appended {
			merged.UsageGroups = append(merged.UsageGroups, QuotaGroup{
				Name:        eg.Name,
				Description: eg.Description,
				Buckets:     missing,
			})
		}
	}

	if len(merged.Models) == 0 && len(existing.Models) > 0 {
		merged.Models = make(map[string]ModelQuota, len(existing.Models))
		for k, v := range existing.Models {
			merged.Models[k] = v
		}
	}
	return merged
}

func cloneQuota(q *Quota) *Quota {
	if q == nil {
		return nil
	}
	cp := *q
	if q.Models != nil {
		cp.Models = make(map[string]ModelQuota, len(q.Models))
		for k, v := range q.Models {
			cp.Models[k] = v
		}
	}
	if len(q.UsageGroups) > 0 {
		cp.UsageGroups = make([]QuotaGroup, len(q.UsageGroups))
		for i, g := range q.UsageGroups {
			cp.UsageGroups[i] = g
			if len(g.Buckets) > 0 {
				cp.UsageGroups[i].Buckets = append([]QuotaBucket(nil), g.Buckets...)
			}
		}
	}
	return &cp
}

// UpdateWorkspaceQuota persists an individual workspace's quota snapshot and syncs connection quota when applicable.
func UpdateWorkspaceQuota(connID, workspaceID string, quota *Quota, planType string) error {
	wsID := strings.TrimSpace(workspaceID)
	var activeWSID string
	var wsCount int
	var mergedWSQuota *Quota
	_, err := mutateConnectionWorkspacesTx(connID, func(c *ProviderConnection) ([]WorkspaceInfo, string, string, bool, error) {
		activeWSID = c.WorkspaceID
		wsCount = len(c.Workspaces)
		for i := range c.Workspaces {
			if c.Workspaces[i].ID == wsID {
				mergedWSQuota = MergeObservedQuota(c.Workspaces[i].Quota, quota)
				c.Workspaces[i].Quota = mergedWSQuota
				if strings.TrimSpace(planType) != "" {
					c.Workspaces[i].PlanType = strings.TrimSpace(planType)
				}
				break
			}
		}
		return c.Workspaces, "", "", false, nil
	})
	if err != nil {
		return err
	}
	if mergedWSQuota == nil {
		mergedWSQuota = quota
	}
	if wsID == "" || wsID == activeWSID || wsCount <= 1 {
		return UpdateConnectionQuota(connID, mergedWSQuota, planType)
	}
	return nil
}

// UpdateConnectionQuota saves encrypted quota snapshot and optional plan type.
func UpdateConnectionQuota(id string, quota *Quota, planType string) error {
	conn, _, err := openDB()
	if err != nil {
		return err
	}
	defer conn.Close()

	key, err := crypto.EnsureMasterKey()
	if err != nil {
		return err
	}
	var existingRaw string
	_ = conn.QueryRow(`SELECT COALESCE(quota_json,'') FROM provider_connections WHERE id = ?`, id).Scan(&existingRaw)
	if existingRaw != "" {
		if prev := decryptQuotaJSON(key, existingRaw); prev != nil {
			quota = MergeObservedQuota(prev, quota)
		}
	}
	encQuota, err := encryptJSON(key, quota)
	if err != nil {
		return err
	}
	if strings.TrimSpace(planType) != "" {
		_, err = conn.Exec(`UPDATE provider_connections SET quota_json = ?, plan_type = ? WHERE id = ?`, encQuota, strings.TrimSpace(planType), id)
	} else {
		_, err = conn.Exec(`UPDATE provider_connections SET quota_json = ? WHERE id = ?`, encQuota, id)
	}
	return err
}

// UpdateConnectionModels persists the discovered/configured model list for a connection.
func UpdateConnectionModels(id string, models []string) error {
	conn, _, err := openDB()
	if err != nil {
		return err
	}
	defer conn.Close()
	_, err = conn.Exec(`UPDATE provider_connections SET models_json = ? WHERE id = ?`, marshalStringSlice(models), id)
	return err
}

// SetConnectionCooldown sets a temporary cooldown until Unix timestamp `until` (or clears if <= 0,
// including any per-workspace cooldowns inside workspaces_json).
func SetConnectionCooldown(id string, until int64, reason string) error {
	conn, _, err := openDB()
	if err != nil {
		return err
	}
	defer conn.Close()
	status := "active"
	if until > time.Now().Unix() {
		status = "cooldown"
	}
	if until <= 0 {
		var wsRaw string
		_ = conn.QueryRow(`SELECT COALESCE(workspaces_json,'') FROM provider_connections WHERE id = ?`, id).Scan(&wsRaw)
		if wss := unmarshalWorkspaces(wsRaw); len(wss) > 0 {
			for i := range wss {
				wss[i].CooldownUntil = 0
				wss[i].CooldownReason = ""
			}
			_, err = conn.Exec(
				`UPDATE provider_connections SET cooldown_until = ?, status = ?, status_reason = ?, workspaces_json = ? WHERE id = ?`,
				until, status, strings.TrimSpace(reason), marshalWorkspaces(wss), id,
			)
			return err
		}
	}
	_, err = conn.Exec(
		`UPDATE provider_connections SET cooldown_until = ?, status = ?, status_reason = ? WHERE id = ?`,
		until, status, strings.TrimSpace(reason), id,
	)
	return err
}

// SetConnectionStatus sets status and status_reason (e.g. reauth_required) on a connection.
func SetConnectionStatus(id, status, reason string) error {
	conn, _, err := openDB()
	if err != nil {
		return err
	}
	defer conn.Close()
	_, err = conn.Exec(`UPDATE provider_connections SET status = ?, status_reason = ? WHERE id = ?`, strings.TrimSpace(status), strings.TrimSpace(reason), id)
	return err
}

// SetConnectionEnabled enables or disables a provider connection.
func SetConnectionEnabled(id string, enabled bool) error {
	conn, _, err := openDB()
	if err != nil {
		return err
	}
	defer conn.Close()
	val := 0
	if enabled {
		val = 1
	}
	_, err = conn.Exec(`UPDATE provider_connections SET enabled = ? WHERE id = ?`, val, id)
	return err
}

// SetConnectionPriority updates priority (lower values are tried first in fallback/quota modes).
func SetConnectionPriority(id string, priority int) error {
	conn, _, err := openDB()
	if err != nil {
		return err
	}
	defer conn.Close()
	_, err = conn.Exec(`UPDATE provider_connections SET priority = ? WHERE id = ?`, priority, id)
	return err
}

// TouchConnectionUsed records the last usage timestamp on a provider connection.
func TouchConnectionUsed(id string) error {
	conn, _, err := openDB()
	if err != nil {
		return err
	}
	defer conn.Close()
	_, err = conn.Exec(`UPDATE provider_connections SET last_used_at = ? WHERE id = ?`, time.Now().Unix(), id)
	return err
}

// CreateAPIKey inserts a new local API key record.
func CreateAPIKey(rec *APIKeyRecord) (*APIKeyRecord, error) {
	if rec == nil {
		return nil, fmt.Errorf("nil api key record")
	}
	rec.Name = strings.TrimSpace(rec.Name)
	if rec.Name == "" {
		return nil, fmt.Errorf("api key name is required")
	}
	if rec.KeyHash == "" || rec.KeyPrefix == "" {
		return nil, fmt.Errorf("key_hash and key_prefix are required")
	}
	if rec.ID == "" {
		rec.ID = newID()
	}
	if rec.RoutingMode == "" {
		rec.RoutingMode = "pinned"
	}
	if rec.RPMLimit <= 0 {
		rec.RPMLimit = 20
	}
	if rec.MinQuotaPct < 0 {
		rec.MinQuotaPct = 0
	}
	if rec.CreatedAt == 0 {
		rec.CreatedAt = time.Now().Unix()
	}

	conn, _, err := openDB()
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	enabledInt := 0
	if rec.Enabled {
		enabledInt = 1
	}

	_, err = conn.Exec(`
		INSERT INTO api_keys (
			id, name, key_prefix, key_hash, routing_mode,
			allowed_providers_json, allowed_connections_json,
			pinned_connection_id, pinned_workspace_id, allowed_models_json,
			rpm_limit, daily_req_limit, min_quota_pct,
			enabled, expires_at, created_at, last_used_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`,
		rec.ID, rec.Name, rec.KeyPrefix, rec.KeyHash, rec.RoutingMode,
		marshalStringSlice(rec.AllowedProviders), marshalStringSlice(rec.AllowedConnections),
		rec.PinnedConnectionID, rec.PinnedWorkspaceID, marshalStringSlice(rec.AllowedModels),
		rec.RPMLimit, rec.DailyReqLimit, rec.MinQuotaPct,
		enabledInt, rec.ExpiresAt, rec.CreatedAt, rec.LastUsedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("create api_key: %w", err)
	}
	copyVal := *rec
	return &copyVal, nil
}

const apiKeySelectCols = `id, name, key_prefix, key_hash, routing_mode,
	COALESCE(allowed_providers_json,'[]'), COALESCE(allowed_connections_json,'[]'),
	COALESCE(pinned_connection_id,''), COALESCE(pinned_workspace_id,''), COALESCE(allowed_models_json,'[]'),
	rpm_limit, daily_req_limit, min_quota_pct, enabled, expires_at, created_at, last_used_at`

func scanAPIKey(scanner interface{ Scan(dest ...any) error }) (APIKeyRecord, error) {
	var k APIKeyRecord
	var provRaw, connRaw, modRaw string
	var enabledInt int
	if err := scanner.Scan(
		&k.ID, &k.Name, &k.KeyPrefix, &k.KeyHash, &k.RoutingMode,
		&provRaw, &connRaw,
		&k.PinnedConnectionID, &k.PinnedWorkspaceID, &modRaw,
		&k.RPMLimit, &k.DailyReqLimit, &k.MinQuotaPct,
		&enabledInt, &k.ExpiresAt, &k.CreatedAt, &k.LastUsedAt,
	); err != nil {
		return k, err
	}
	k.Enabled = enabledInt != 0
	k.AllowedProviders = unmarshalStringSlice(provRaw)
	k.AllowedConnections = unmarshalStringSlice(connRaw)
	k.AllowedModels = unmarshalStringSlice(modRaw)
	return k, nil
}

// ListAPIKeys lists all local API keys (hashes remain hidden in JSON via struct tag).
func ListAPIKeys() ([]APIKeyRecord, error) {
	conn, _, err := openDB()
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	rows, err := conn.Query(`SELECT ` + apiKeySelectCols + ` FROM api_keys ORDER BY created_at DESC`)
	if err != nil {
		return nil, fmt.Errorf("query api_keys: %w", err)
	}
	defer rows.Close()
	var out []APIKeyRecord
	for rows.Next() {
		k, err := scanAPIKey(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// FindAPIKeyByHash looks up an API key by its SHA-256 hex digest.
func FindAPIKeyByHash(hash string) (*APIKeyRecord, error) {
	conn, _, err := openDB()
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	row := conn.QueryRow(`SELECT `+apiKeySelectCols+` FROM api_keys WHERE key_hash = ? LIMIT 1`, hash)
	k, err := scanAPIKey(row)
	if err != nil {
		return nil, err
	}
	return &k, nil
}

// FindAPIKeyByIDOrName locates an API key by exact ID, exact name, or ID prefix.
func FindAPIKeyByIDOrName(query string) (*APIKeyRecord, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return nil, fmt.Errorf("empty api key identifier")
	}
	all, err := ListAPIKeys()
	if err != nil {
		return nil, err
	}
	for i := range all {
		if all[i].ID == q || strings.EqualFold(all[i].Name, q) {
			return &all[i], nil
		}
	}
	low := strings.ToLower(q)
	for i := range all {
		if strings.HasPrefix(strings.ToLower(all[i].ID), low) {
			return &all[i], nil
		}
	}
	return nil, fmt.Errorf("api key %q not found", query)
}

// UpdateAPIKey updates mutable policy fields of an existing local API key.
func UpdateAPIKey(rec *APIKeyRecord) error {
	if rec == nil || rec.ID == "" {
		return fmt.Errorf("api key id is required")
	}
	conn, _, err := openDB()
	if err != nil {
		return err
	}
	defer conn.Close()
	enabledInt := 0
	if rec.Enabled {
		enabledInt = 1
	}
	res, err := conn.Exec(`
		UPDATE api_keys SET
			name = ?,
			routing_mode = ?,
			allowed_providers_json = ?,
			allowed_connections_json = ?,
			pinned_connection_id = ?,
			pinned_workspace_id = ?,
			allowed_models_json = ?,
			rpm_limit = ?,
			daily_req_limit = ?,
			min_quota_pct = ?,
			enabled = ?,
			expires_at = ?
		WHERE id = ?
	`,
		strings.TrimSpace(rec.Name), rec.RoutingMode,
		marshalStringSlice(rec.AllowedProviders), marshalStringSlice(rec.AllowedConnections),
		rec.PinnedConnectionID, rec.PinnedWorkspaceID, marshalStringSlice(rec.AllowedModels),
		rec.RPMLimit, rec.DailyReqLimit, rec.MinQuotaPct,
		enabledInt, rec.ExpiresAt, rec.ID,
	)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("api key %q not found", rec.ID)
	}
	return nil
}

// SetAPIKeyEnabled enables or pauses a local API key.
func SetAPIKeyEnabled(id string, enabled bool) error {
	conn, _, err := openDB()
	if err != nil {
		return err
	}
	defer conn.Close()
	val := 0
	if enabled {
		val = 1
	}
	res, err := conn.Exec(`UPDATE api_keys SET enabled = ? WHERE id = ?`, val, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("api key %q not found", id)
	}
	return nil
}

// DeleteAPIKey permanently revokes a local API key.
func DeleteAPIKey(id string) error {
	conn, _, err := openDB()
	if err != nil {
		return err
	}
	defer conn.Close()
	res, err := conn.Exec(`DELETE FROM api_keys WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("api key %q not found", id)
	}
	return nil
}

// TouchAPIKeyUsed updates last_used_at for an API key.
func TouchAPIKeyUsed(id string) error {
	conn, _, err := openDB()
	if err != nil {
		return err
	}
	defer conn.Close()
	_, err = conn.Exec(`UPDATE api_keys SET last_used_at = ? WHERE id = ?`, time.Now().Unix(), id)
	return err
}

var usageWriteCounter atomic.Int64

const usageRetentionSeconds int64 = 60 * 86400

// RecordProxyUsage writes one metadata-only usage log row.
func RecordProxyUsage(entry *ProxyUsageLog) error {
	if entry == nil {
		return nil
	}
	if entry.Timestamp == 0 {
		entry.Timestamp = time.Now().Unix()
	}
	conn, _, err := openDB()
	if err != nil {
		return err
	}
	defer conn.Close()
	_, err = conn.Exec(`
		INSERT INTO proxy_usage_logs (
			timestamp, api_key_id, connection_id, provider_id, workspace_id,
			model, endpoint, status_code, prompt_tokens, completion_tokens,
			latency_ms, error_code
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`,
		entry.Timestamp, entry.APIKeyID, entry.ConnectionID, entry.ProviderID, entry.WorkspaceID,
		entry.Model, entry.Endpoint, entry.StatusCode, entry.PromptTokens, entry.CompletionTokens,
		entry.LatencyMS, entry.ErrorCode,
	)
	if err == nil && usageWriteCounter.Add(1)%200 == 0 {
		cutoff := time.Now().Unix() - usageRetentionSeconds
		_, _ = conn.Exec(`DELETE FROM proxy_usage_logs WHERE timestamp < ?`, cutoff)
	}
	return err
}

// CountAPIKeyDailyRequests counts requests made by an API key since `sinceUnix`.
func CountAPIKeyDailyRequests(keyID string, sinceUnix int64) (int, error) {
	conn, _, err := openDB()
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	var cnt int
	err = conn.QueryRow(
		`SELECT COUNT(*) FROM proxy_usage_logs WHERE api_key_id = ? AND timestamp >= ?`,
		keyID, sinceUnix,
	).Scan(&cnt)
	return cnt, err
}

// QueryProxyUsageSummary returns aggregate proxy usage metrics since `sinceUnix` (optionally filtered by keyID).
func QueryProxyUsageSummary(sinceUnix int64, keyID string) (*UsageSummary, error) {
	conn, _, err := openDB()
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	where := `WHERE timestamp >= ?`
	args := []any{sinceUnix}
	if strings.TrimSpace(keyID) != "" {
		where += ` AND api_key_id = ?`
		args = append(args, strings.TrimSpace(keyID))
	}

	out := &UsageSummary{SinceUnix: sinceUnix}
	var avgLat sql.NullFloat64
	err = conn.QueryRow(`
		SELECT
			COUNT(*),
			COALESCE(SUM(CASE WHEN status_code >= 200 AND status_code < 300 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status_code >= 400 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status_code = 429 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(prompt_tokens), 0),
			COALESCE(SUM(completion_tokens), 0),
			AVG(latency_ms)
		FROM proxy_usage_logs `+where, args...,
	).Scan(
		&out.TotalRequests, &out.SuccessRequests, &out.ErrorRequests,
		&out.RateLimitedCount, &out.PromptTokens, &out.CompletionTokens, &avgLat,
	)
	if err != nil {
		return nil, err
	}
	if avgLat.Valid {
		out.AvgLatencyMS = int64(avgLat.Float64)
	}

	rows, err := conn.Query(`
		SELECT
			COALESCE(provider_id, 'unknown'),
			COUNT(*),
			COALESCE(SUM(CASE WHEN status_code >= 200 AND status_code < 300 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status_code >= 400 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status_code = 429 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(prompt_tokens), 0),
			COALESCE(SUM(completion_tokens), 0),
			COALESCE(CAST(AVG(latency_ms) AS INTEGER), 0)
		FROM proxy_usage_logs `+where+` GROUP BY provider_id ORDER BY COUNT(*) DESC`, args...,
	)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var b UsageBucketSummary
			if rows.Scan(&b.ID, &b.TotalRequests, &b.SuccessRequests, &b.ErrorRequests, &b.RateLimitedCount, &b.PromptTokens, &b.CompletionTokens, &b.AvgLatencyMS) == nil {
				out.ByProvider = append(out.ByProvider, b)
			}
		}
	}

	krows, err := conn.Query(`
		SELECT
			COALESCE(api_key_id, ''),
			COUNT(*),
			COALESCE(SUM(CASE WHEN status_code >= 200 AND status_code < 300 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status_code >= 400 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status_code = 429 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(prompt_tokens), 0),
			COALESCE(SUM(completion_tokens), 0),
			COALESCE(CAST(AVG(latency_ms) AS INTEGER), 0)
		FROM proxy_usage_logs `+where+` GROUP BY api_key_id ORDER BY COUNT(*) DESC`, args...,
	)
	if err == nil {
		defer krows.Close()
		for krows.Next() {
			var b UsageBucketSummary
			if krows.Scan(&b.ID, &b.TotalRequests, &b.SuccessRequests, &b.ErrorRequests, &b.RateLimitedCount, &b.PromptTokens, &b.CompletionTokens, &b.AvgLatencyMS) == nil {
				out.ByKey = append(out.ByKey, b)
			}
		}
	}

	mrows, err := conn.Query(`
		SELECT
			COALESCE(provider_id, 'unknown'),
			COALESCE(model, 'unknown'),
			COUNT(*),
			COALESCE(SUM(CASE WHEN status_code >= 200 AND status_code < 300 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status_code >= 400 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status_code = 429 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(prompt_tokens), 0),
			COALESCE(SUM(completion_tokens), 0),
			COALESCE(CAST(AVG(latency_ms) AS INTEGER), 0)
		FROM proxy_usage_logs `+where+` GROUP BY provider_id, model ORDER BY (COALESCE(SUM(prompt_tokens),0) + COALESCE(SUM(completion_tokens),0)) DESC, COUNT(*) DESC`, args...,
	)
	if err == nil {
		defer mrows.Close()
		for mrows.Next() {
			var b UsageBucketSummary
			if mrows.Scan(&b.ProviderID, &b.Model, &b.TotalRequests, &b.SuccessRequests, &b.ErrorRequests, &b.RateLimitedCount, &b.PromptTokens, &b.CompletionTokens, &b.AvgLatencyMS) == nil {
				b.ID = b.ProviderID + "/" + b.Model
				out.ByModel = append(out.ByModel, b)
			}
		}
	}

	bucketSecs := int64(3600)
	if time.Now().Unix()-sinceUnix > 48*3600 {
		bucketSecs = 86400
	}
	tsArgs := append([]any{bucketSecs, bucketSecs}, args...)
	tsRows, err := conn.Query(`
		SELECT
			(timestamp / ?) * ? AS bucket_unix,
			COUNT(*),
			COALESCE(SUM(CASE WHEN status_code >= 400 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(prompt_tokens), 0),
			COALESCE(SUM(completion_tokens), 0)
		FROM proxy_usage_logs `+where+` GROUP BY bucket_unix ORDER BY bucket_unix ASC`, tsArgs...,
	)
	if err == nil {
		defer tsRows.Close()
		for tsRows.Next() {
			var tb UsageTimeBucket
			if tsRows.Scan(&tb.BucketUnix, &tb.Requests, &tb.ErrorRequests, &tb.PromptTokens, &tb.CompletionTokens) == nil {
				out.TimeSeries = append(out.TimeSeries, tb)
			}
		}
	}

	return out, nil
}

// ListRecentProxyUsageLogs returns recent proxy metadata log entries.
func ListRecentProxyUsageLogs(limit int, keyID string) ([]ProxyUsageLog, error) {
	return ListRecentProxyUsageLogsSince(limit, keyID, 0)
}

// ListRecentProxyUsageLogsSince returns recent proxy metadata log entries at or after sinceUnix.
func ListRecentProxyUsageLogsSince(limit int, keyID string, sinceUnix int64) ([]ProxyUsageLog, error) {
	if limit <= 0 || limit > 500 {
		limit = 50
	}
	conn, _, err := openDB()
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	query := `SELECT id, timestamp, COALESCE(api_key_id,''), COALESCE(connection_id,''), COALESCE(provider_id,''),
		COALESCE(workspace_id,''), COALESCE(model,''), COALESCE(endpoint,''), status_code,
		prompt_tokens, completion_tokens, latency_ms, COALESCE(error_code,'')
		FROM proxy_usage_logs`
	var where []string
	var args []any
	if strings.TrimSpace(keyID) != "" {
		where = append(where, `api_key_id = ?`)
		args = append(args, strings.TrimSpace(keyID))
	}
	if sinceUnix > 0 {
		where = append(where, `timestamp >= ?`)
		args = append(args, sinceUnix)
	}
	if len(where) > 0 {
		query += ` WHERE ` + strings.Join(where, ` AND `)
	}
	query += ` ORDER BY timestamp DESC, id DESC LIMIT ?`
	args = append(args, limit)

	rows, err := conn.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []ProxyUsageLog
	for rows.Next() {
		var l ProxyUsageLog
		if err := rows.Scan(
			&l.ID, &l.Timestamp, &l.APIKeyID, &l.ConnectionID, &l.ProviderID,
			&l.WorkspaceID, &l.Model, &l.Endpoint, &l.StatusCode,
			&l.PromptTokens, &l.CompletionTokens, &l.LatencyMS, &l.ErrorCode,
		); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// ComboStep defines a single ordered target in a 9Router-style model combo chain.
// Role is optional ("plan", "code", "debug", "fast", or "" for auto) used by smart_orchestrate.
type ComboStep struct {
	ProviderID   string `json:"provider_id"`
	Model        string `json:"model"`
	ConnectionID string `json:"connection_id,omitempty"`
	Role         string `json:"role,omitempty"`
}

// ComboRecord defines a named virtual model (exposed as combo/<name>) that chains multiple
// provider/model steps with automatic failover across workspaces and providers.
type ComboRecord struct {
	ID          string      `json:"id"`
	Name        string      `json:"name"`
	Description string      `json:"description,omitempty"`
	Strategy    string      `json:"strategy"`
	Steps       []ComboStep `json:"steps"`
	Enabled     bool        `json:"enabled"`
	CreatedAt   int64       `json:"created_at"`
	UpdatedAt   int64       `json:"updated_at"`
}

func normalizeComboName(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = strings.TrimPrefix(s, "combo/")
	return strings.TrimSpace(s)
}

// UpsertCombo creates or updates a named model combo in proxy_combos.
func UpsertCombo(c *ComboRecord) (*ComboRecord, error) {
	if c == nil {
		return nil, fmt.Errorf("nil combo")
	}
	c.Name = normalizeComboName(c.Name)
	if c.Name == "" {
		return nil, fmt.Errorf("combo name is required")
	}
	cleanedSteps := make([]ComboStep, 0, len(c.Steps))
	for _, st := range c.Steps {
		prov := strings.ToLower(strings.TrimSpace(st.ProviderID))
		mod := strings.TrimSpace(st.Model)
		if prov == "" && strings.Contains(mod, "/") {
			parts := strings.SplitN(mod, "/", 2)
			prov = strings.ToLower(strings.TrimSpace(parts[0]))
			mod = strings.TrimSpace(parts[1])
		}
		if prov == "" || mod == "" {
			continue
		}
		cleanedSteps = append(cleanedSteps, ComboStep{
			ProviderID:   prov,
			Model:        mod,
			ConnectionID: strings.TrimSpace(st.ConnectionID),
			Role:         strings.ToLower(strings.TrimSpace(st.Role)),
		})
	}
	if len(cleanedSteps) == 0 {
		return nil, fmt.Errorf("combo requires at least one valid provider/model step")
	}
	c.Steps = cleanedSteps
	c.Strategy = strings.ToLower(strings.TrimSpace(c.Strategy))
	if c.Strategy == "" {
		c.Strategy = "priority_fallback"
	}

	conn, _, err := openDB()
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	now := time.Now().Unix()
	if strings.TrimSpace(c.ID) == "" {
		var existingID string
		var createdAt int64
		if err := conn.QueryRow(`SELECT id, created_at FROM proxy_combos WHERE lower(name) = lower(?)`, c.Name).Scan(&existingID, &createdAt); err == nil {
			c.ID = existingID
			if c.CreatedAt == 0 {
				c.CreatedAt = createdAt
			}
		} else {
			c.ID = newID()
		}
	}
	if c.CreatedAt == 0 {
		c.CreatedAt = now
	}
	c.UpdatedAt = now

	stepsRaw, err := json.Marshal(c.Steps)
	if err != nil {
		return nil, err
	}
	enabledInt := 0
	if c.Enabled {
		enabledInt = 1
	}

	_, err = conn.Exec(`
		INSERT INTO proxy_combos (id, name, description, strategy, steps_json, enabled, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			name = excluded.name,
			description = excluded.description,
			strategy = excluded.strategy,
			steps_json = excluded.steps_json,
			enabled = excluded.enabled,
			updated_at = excluded.updated_at
	`, c.ID, c.Name, strings.TrimSpace(c.Description), c.Strategy, string(stepsRaw), enabledInt, c.CreatedAt, c.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return GetComboByIDOrName(c.ID)
}

// ListCombos returns all configured model combos ordered by name.
func ListCombos() ([]ComboRecord, error) {
	conn, _, err := openDB()
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	rows, err := conn.Query(`SELECT id, name, COALESCE(description,''), strategy, COALESCE(steps_json,'[]'), enabled, created_at, updated_at FROM proxy_combos ORDER BY name ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []ComboRecord
	for rows.Next() {
		var rec ComboRecord
		var stepsRaw string
		var enabledInt int
		if err := rows.Scan(&rec.ID, &rec.Name, &rec.Description, &rec.Strategy, &stepsRaw, &enabledInt, &rec.CreatedAt, &rec.UpdatedAt); err != nil {
			return nil, err
		}
		rec.Enabled = enabledInt != 0
		_ = json.Unmarshal([]byte(stepsRaw), &rec.Steps)
		out = append(out, rec)
	}
	return out, rows.Err()
}

// GetComboByIDOrName looks up a combo by ID, exact name, or `combo/<name>` directly in SQLite.
func GetComboByIDOrName(query string) (*ComboRecord, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return nil, fmt.Errorf("combo query is empty")
	}
	norm := normalizeComboName(q)
	conn, _, err := openDB()
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	var rec ComboRecord
	var stepsRaw string
	var enabledInt int
	err = conn.QueryRow(
		`SELECT id, name, COALESCE(description,''), strategy, COALESCE(steps_json,'[]'), enabled, created_at, updated_at
		 FROM proxy_combos WHERE id = ? OR LOWER(name) = LOWER(?) LIMIT 1`,
		q, norm,
	).Scan(&rec.ID, &rec.Name, &rec.Description, &rec.Strategy, &stepsRaw, &enabledInt, &rec.CreatedAt, &rec.UpdatedAt)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("combo %q not found", query)
		}
		return nil, err
	}
	rec.Enabled = enabledInt != 0
	_ = json.Unmarshal([]byte(stepsRaw), &rec.Steps)
	return &rec, nil
}

// DeleteCombo removes a combo by ID or name.
func DeleteCombo(idOrName string) error {
	rec, err := GetComboByIDOrName(idOrName)
	if err != nil {
		return err
	}
	conn, _, err := openDB()
	if err != nil {
		return err
	}
	defer conn.Close()
	_, err = conn.Exec(`DELETE FROM proxy_combos WHERE id = ?`, rec.ID)
	return err
}
