package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ala2524/anti/internal/apikey"
	"github.com/ala2524/anti/internal/db"
	"github.com/ala2524/anti/internal/paths"
	"github.com/ala2524/anti/internal/provider"
	"github.com/ala2524/anti/internal/proxy"
)

const (
	settingGatewayAutostart = "gateway_autostart"
	settingGatewayPort      = "gateway_port"
)

func (a *App) syncGatewayDataPaths() error {
	a.mu.RLock()
	dataDir := strings.TrimSpace(a.dataDir)
	portable := a.portableOn
	a.mu.RUnlock()

	paths.SetDataDirOverride(dataDir)
	paths.SetPortableOverride(portable)
	return db.EnsureStore()
}

func (a *App) preferredGatewayPort() int {
	port := proxy.DefaultPort
	if pRaw, ok := db.GetSetting(settingGatewayPort); ok {
		if p, err := strconv.Atoi(strings.TrimSpace(pRaw)); err == nil && p > 0 && p <= 65535 {
			return p
		}
	}
	return port
}

func (a *App) maybeAutostartGateway() {
	if a.proxyMgr == nil {
		return
	}
	if err := a.syncGatewayDataPaths(); err != nil {
		return
	}
	raw, ok := db.GetSetting(settingGatewayAutostart)
	if !ok || strings.TrimSpace(raw) != "true" {
		return
	}
	_ = a.proxyMgr.Start(proxy.DefaultHost, a.preferredGatewayPort(), false)
}

func (a *App) registerGatewayRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/gateway/presets", a.handleGatewayPresets)
	mux.HandleFunc("GET /api/gateway/connections", a.handleGatewayConnectionsList)
	mux.HandleFunc("POST /api/gateway/connections", a.handleGatewayConnectionsCreate)
	mux.HandleFunc("PATCH /api/gateway/connections/{id}", a.handleGatewayConnectionPatch)
	mux.HandleFunc("DELETE /api/gateway/connections/{id}", a.handleGatewayConnectionDelete)
	mux.HandleFunc("POST /api/gateway/connections/{id}/workspace", a.handleGatewayConnectionWorkspace)
	mux.HandleFunc("POST /api/gateway/connections/{id}/workspaces/discover", a.handleGatewayConnectionWorkspacesDiscover)
	mux.HandleFunc("POST /api/gateway/connections/{id}/workspaces/select", a.handleGatewayConnectionWorkspacesSelect)
	mux.HandleFunc("PATCH /api/gateway/connections/{id}/workspaces/{wsId}", a.handleGatewayConnectionWorkspacePatch)
	mux.HandleFunc("POST /api/gateway/connections/{id}/workspaces/{wsId}/test", a.handleGatewayConnectionWorkspaceTest)
	mux.HandleFunc("DELETE /api/gateway/connections/{id}/workspaces/{wsId}", a.handleGatewayConnectionWorkspaceDelete)
	mux.HandleFunc("POST /api/gateway/connections/{id}/refresh", a.handleGatewayConnectionRefresh)
	mux.HandleFunc("POST /api/gateway/connections/{id}/test", a.handleGatewayConnectionTest)
	mux.HandleFunc("POST /api/gateway/codex/oauth", a.handleGatewayCodexOAuth)
	mux.HandleFunc("POST /api/gateway/codex/import-cli", a.handleGatewayCodexImportCLI)

	mux.HandleFunc("GET /api/gateway/keys", a.handleGatewayKeysList)
	mux.HandleFunc("POST /api/gateway/keys", a.handleGatewayKeysCreate)
	mux.HandleFunc("PATCH /api/gateway/keys/{id}", a.handleGatewayKeyPatch)
	mux.HandleFunc("DELETE /api/gateway/keys/{id}", a.handleGatewayKeyDelete)

	mux.HandleFunc("GET /api/gateway/combos", a.handleGatewayCombosList)
	mux.HandleFunc("POST /api/gateway/combos", a.handleGatewayCombosCreate)
	mux.HandleFunc("PATCH /api/gateway/combos/{id}", a.handleGatewayComboPatch)
	mux.HandleFunc("POST /api/gateway/combos/{id}/test", a.handleGatewayComboTest)
	mux.HandleFunc("DELETE /api/gateway/combos/{id}", a.handleGatewayComboDelete)

	mux.HandleFunc("GET /api/gateway/proxy/status", a.handleGatewayProxyStatus)
	mux.HandleFunc("POST /api/gateway/proxy/start", a.handleGatewayProxyStart)
	mux.HandleFunc("POST /api/gateway/proxy/stop", a.handleGatewayProxyStop)
	mux.HandleFunc("POST /api/gateway/proxy/autostart", a.handleGatewayProxyAutostart)
	mux.HandleFunc("POST /api/gateway/proxy/quota-shield", a.handleGatewayProxyQuotaShield)
	mux.HandleFunc("POST /api/gateway/proxy/antigravity-autoswitch", a.handleGatewayProxyAntigravityAutoSwitch)

	mux.HandleFunc("GET /api/gateway/usage", a.handleGatewayUsage)
	mux.HandleFunc("GET /api/gateway/sessions", a.handleGatewaySessionsList)
	mux.HandleFunc("DELETE /api/gateway/sessions/{id}", a.handleGatewaySessionClose)
}

type gatewayConnectionDTO struct {
	ID            string             `json:"id"`
	ProviderID    string             `json:"provider_id"`
	Adapter       string             `json:"adapter"`
	Label         string             `json:"label"`
	Email         string             `json:"email,omitempty"`
	BaseURL       string             `json:"base_url,omitempty"`
	WorkspaceID   string             `json:"workspace_id,omitempty"`
	WorkspaceName string             `json:"workspace_name,omitempty"`
	Workspaces    []db.WorkspaceInfo `json:"workspaces,omitempty"`
	PlanType      string             `json:"plan_type,omitempty"`
	AuthType      string             `json:"auth_type"`
	HasAuth       bool               `json:"has_auth"`
	Quota         *db.Quota          `json:"quota,omitempty"`
	Models        []string           `json:"models,omitempty"`
	Status        string             `json:"status"`
	StatusReason  string             `json:"status_reason,omitempty"`
	Priority      int                `json:"priority"`
	Enabled       bool               `json:"enabled"`
	CooldownUntil int64              `json:"cooldown_until"`
	LastRefreshAt int64              `json:"last_refresh_at"`
	LastUsedAt    int64              `json:"last_used_at"`
	CreatedAt     int64              `json:"created_at"`
}

func toConnectionDTO(c db.ProviderConnection) gatewayConnectionDTO {
	hasCred := false
	if c.Auth != nil {
		hasCred = c.Auth.AccessToken != "" || c.Auth.RefreshToken != "" || c.Auth.StaticAuth != ""
	}
	dto := gatewayConnectionDTO{
		ID:            c.ID,
		ProviderID:    c.ProviderID,
		Adapter:       c.Adapter,
		Label:         c.Label,
		Email:         c.Email,
		BaseURL:       c.BaseURL,
		WorkspaceID:   c.WorkspaceID,
		WorkspaceName: c.WorkspaceName,
		Workspaces:    c.Workspaces,
		PlanType:      c.PlanType,
		AuthType:      c.AuthType,
		HasAuth:       hasCred,
		Quota:         c.Quota,
		Models:        c.Models,
		Status:        c.Status,
		StatusReason:  c.StatusReason,
		Priority:      c.Priority,
		Enabled:       c.Enabled,
		CooldownUntil: c.CooldownUntil,
		LastRefreshAt: c.LastRefreshAt,
		LastUsedAt:    c.LastUsedAt,
		CreatedAt:     c.CreatedAt,
	}
	enrichAntigravityConnectionDTO(&dto)
	return dto
}

func enrichAntigravityConnectionDTO(dto *gatewayConnectionDTO) {
	if dto == nil || !strings.EqualFold(dto.ProviderID, "antigravity") {
		return
	}
	activeID := db.GetActiveForTarget("agy")
	if activeID == "" {
		return
	}
	accs, err := db.ListAccounts()
	if err != nil {
		return
	}
	for _, acc := range accs {
		if acc.ID == activeID {
			if strings.TrimSpace(dto.Email) == "" {
				dto.Email = acc.Email
			}
			if strings.TrimSpace(dto.PlanType) == "" {
				dto.PlanType = acc.Tier
			}
			if dto.Quota == nil && acc.Quota != nil {
				dto.Quota = acc.Quota
			}
			break
		}
	}
}

func (a *App) handleGatewayPresets(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"presets": provider.ListPresets(),
	})
}

func (a *App) handleGatewayConnectionsList(w http.ResponseWriter, r *http.Request) {
	if err := a.syncGatewayDataPaths(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	conns, err := db.ListProviderConnections(r.URL.Query().Get("provider"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]gatewayConnectionDTO, 0, len(conns))
	pricingMap := map[string]provider.ModelPricing{}
	for _, c := range conns {
		out = append(out, toConnectionDTO(c))
		models := c.Models
		if len(models) == 0 {
			if p, ok := provider.GetPreset(c.ProviderID); ok {
				models = p.DefaultModels
			}
		}
		for _, m := range models {
			pricingMap[c.ProviderID+"/"+m] = provider.LookupModelPricing(c.ProviderID, m)
		}
	}
	for _, p := range provider.ListPresets() {
		for _, m := range p.DefaultModels {
			key := p.ID + "/" + m
			if _, exists := pricingMap[key]; !exists {
				pricingMap[key] = provider.LookupModelPricing(p.ID, m)
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"connections":       out,
		"sticky_workspaces": proxy.SnapshotStickyWorkspaces(),
		"model_pricing":     pricingMap,
	})
}

func (a *App) handleGatewayConnectionsCreate(w http.ResponseWriter, r *http.Request) {
	if err := a.syncGatewayDataPaths(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	var req struct {
		ID           string            `json:"id,omitempty"`
		ProviderID   string            `json:"provider_id"`
		Label        string            `json:"label"`
		BaseURL      string            `json:"base_url"`
		Token        string            `json:"api_key,omitempty"`
		Models       []string          `json:"models,omitempty"`
		Priority     int               `json:"priority,omitempty"`
		ExtraHeaders map[string]string `json:"extra_headers,omitempty"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	provID := strings.ToLower(strings.TrimSpace(req.ProviderID))
	if provID == "" {
		writeError(w, http.StatusBadRequest, "provider_id is required")
		return
	}
	if provID == "codex" {
		writeError(w, http.StatusBadRequest, "use /api/gateway/codex/oauth for Codex OAuth")
		return
	}
	preset, known := provider.GetPreset(provID)
	baseURL := strings.TrimRight(strings.TrimSpace(req.BaseURL), "/")
	if baseURL == "" && known {
		baseURL = preset.DefaultBaseURL
	}
	if baseURL == "" {
		writeError(w, http.StatusBadRequest, "base_url is required")
		return
	}
	adapterID := "openai_compat"
	if known && strings.TrimSpace(preset.Adapter) != "" {
		adapterID = preset.Adapter
	}
	baseURL, urlErr := provider.ValidateProviderBaseURL(baseURL, adapterID)
	if urlErr != nil {
		writeError(w, http.StatusBadRequest, urlErr.Error())
		return
	}
	models := req.Models
	if len(models) == 0 && known {
		models = preset.DefaultModels
	}
	authType := string(provider.AuthAPIKey)
	if known && preset.AuthKind == provider.AuthNone && strings.TrimSpace(req.Token) == "" {
		authType = string(provider.AuthNone)
	}
	label := strings.TrimSpace(req.Label)
	if label == "" {
		if known {
			label = preset.DisplayName
		} else {
			label = provID
		}
	}

	auth := &db.ConnectionAuth{ExtraHeaders: provider.SanitizeExtraHeaders(req.ExtraHeaders)}
	auth.StaticAuth = strings.TrimSpace(req.Token)

	saved, err := db.UpsertProviderConnection(&db.ProviderConnection{
		ID:         strings.TrimSpace(req.ID),
		ProviderID: provID,
		Adapter:    adapterID,
		Label:      label,
		BaseURL:    baseURL,
		AuthType:   authType,
		Models:     models,
		Priority:   req.Priority,
		Enabled:    true,
		Auth:       auth,
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"connection": toConnectionDTO(*saved)})
}

func (a *App) handleGatewayConnectionPatch(w http.ResponseWriter, r *http.Request) {
	if err := a.syncGatewayDataPaths(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	id := r.PathValue("id")
	conn, err := db.GetProviderConnection(id)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	var req struct {
		Enabled       *bool   `json:"enabled,omitempty"`
		Priority      *int    `json:"priority,omitempty"`
		Label         *string `json:"label,omitempty"`
		BaseURL       *string `json:"base_url,omitempty"`
		Token         *string `json:"api_key,omitempty"`
		ClearCooldown bool    `json:"clear_cooldown,omitempty"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	if req.Enabled != nil {
		_ = db.SetConnectionEnabled(conn.ID, *req.Enabled)
	}
	if req.Priority != nil {
		_ = db.SetConnectionPriority(conn.ID, *req.Priority)
	}
	if req.ClearCooldown {
		_ = db.SetConnectionCooldown(conn.ID, 0, "")
		proxy.ClearStickyChoices()
	}
	if req.Label != nil || req.BaseURL != nil || req.Token != nil {
		if req.Label != nil && strings.TrimSpace(*req.Label) != "" {
			conn.Label = strings.TrimSpace(*req.Label)
		}
		if req.BaseURL != nil && strings.TrimSpace(*req.BaseURL) != "" {
			validatedURL, urlErr := provider.ValidateProviderBaseURL(*req.BaseURL, conn.Adapter)
			if urlErr != nil {
				writeError(w, http.StatusBadRequest, urlErr.Error())
				return
			}
			conn.BaseURL = validatedURL
		}
		if req.Token != nil && strings.TrimSpace(*req.Token) != "" {
			if conn.Auth == nil {
				conn.Auth = &db.ConnectionAuth{}
			}
			conn.Auth.StaticAuth = strings.TrimSpace(*req.Token)
		}
		_, err = db.UpsertProviderConnection(conn)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	updated, err := db.GetProviderConnection(conn.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"connection": toConnectionDTO(*updated)})
}

func (a *App) handleGatewayConnectionDelete(w http.ResponseWriter, r *http.Request) {
	if err := a.syncGatewayDataPaths(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := db.DeleteProviderConnection(r.PathValue("id")); err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

func (a *App) handleGatewayConnectionWorkspace(w http.ResponseWriter, r *http.Request) {
	if err := a.syncGatewayDataPaths(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	conn, err := db.GetProviderConnection(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	var req struct {
		WorkspaceID   string `json:"workspace_id"`
		WorkspaceName string `json:"workspace_name,omitempty"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	wsID := strings.TrimSpace(req.WorkspaceID)
	wsName := strings.TrimSpace(req.WorkspaceName)
	if wsName == "" {
		for _, ws := range conn.Workspaces {
			if ws.ID == wsID && ws.Name != "" {
				wsName = ws.Name
				break
			}
		}
	}
	if err := db.UpdateConnectionWorkspace(conn.ID, wsID, wsName); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	proxy.ClearStickyChoices()
	updated, _ := db.GetProviderConnection(conn.ID)
	writeJSON(w, http.StatusOK, map[string]any{"connection": toConnectionDTO(*updated)})
}

func (a *App) handleGatewayConnectionWorkspacesDiscover(w http.ResponseWriter, r *http.Request) {
	if err := a.syncGatewayDataPaths(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	conn, err := db.GetProviderConnection(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	if conn.ProviderID != "codex" {
		writeJSON(w, http.StatusOK, map[string]any{"connection": toConnectionDTO(*conn)})
		return
	}
	if _, err := provider.DiscoverCodexWorkspaces(r.Context(), conn, nil); err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	refreshed, rErr := provider.RefreshCodexWorkspacesQuotas(r.Context(), conn, nil)
	if rErr == nil && refreshed != nil {
		writeJSON(w, http.StatusOK, map[string]any{"connection": toConnectionDTO(*refreshed)})
		return
	}
	updated, _ := db.GetProviderConnection(conn.ID)
	writeJSON(w, http.StatusOK, map[string]any{"connection": toConnectionDTO(*updated)})
}

func (a *App) handleGatewayConnectionWorkspacesSelect(w http.ResponseWriter, r *http.Request) {
	if err := a.syncGatewayDataPaths(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	var req struct {
		EnabledIDs         []string `json:"enabled_ids,omitempty"`
		SelectAll          bool     `json:"select_all,omitempty"`
		DefaultWorkspaceID string   `json:"default_workspace_id,omitempty"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	updated, err := db.SetWorkspacesEnabled(r.PathValue("id"), req.EnabledIDs, req.SelectAll, req.DefaultWorkspaceID)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"connection": toConnectionDTO(*updated)})
}

func (a *App) handleGatewayConnectionWorkspacePatch(w http.ResponseWriter, r *http.Request) {
	if err := a.syncGatewayDataPaths(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	var req struct {
		Name   *string `json:"name,omitempty"`
		Hidden *bool   `json:"hidden,omitempty"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	updated, err := db.UpdateWorkspaceMeta(r.PathValue("id"), r.PathValue("wsId"), req.Name, req.Hidden)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"connection": toConnectionDTO(*updated)})
}

func (a *App) handleGatewayConnectionWorkspaceDelete(w http.ResponseWriter, r *http.Request) {
	if err := a.syncGatewayDataPaths(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	updated, err := db.DeleteWorkspace(r.PathValue("id"), r.PathValue("wsId"))
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"connection": toConnectionDTO(*updated)})
}

func (a *App) handleGatewayConnectionWorkspaceTest(w http.ResponseWriter, r *http.Request) {
	if err := a.syncGatewayDataPaths(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	conn, err := db.GetProviderConnection(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	wsID := strings.TrimSpace(r.PathValue("wsId"))
	if wsID == "" {
		writeError(w, http.StatusBadRequest, "workspace id gerekli")
		return
	}
	adapter, err := provider.GetAdapter(conn.Adapter)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	testModel := ""
	for _, m := range conn.Models {
		if strings.TrimSpace(m) != "" {
			testModel = strings.TrimSpace(m)
			// Prefer fast/lightweight model for workspace health check when available.
			if strings.Contains(strings.ToLower(testModel), "luna") || strings.Contains(strings.ToLower(testModel), "mini") {
				break
			}
		}
	}
	if testModel == "" {
		if conn.ProviderID == "codex" {
			testModel = "gpt-6-luna"
		} else if p, ok := provider.GetPreset(conn.ProviderID); ok && len(p.DefaultModels) > 0 {
			testModel = p.DefaultModels[0]
		}
	}

	testConn := *conn
	testConn.WorkspaceID = wsID
	for _, ws := range conn.Workspaces {
		if ws.ID == wsID {
			if ws.Name != "" {
				testConn.WorkspaceName = ws.Name
			}
			if ws.PlanType != "" {
				testConn.PlanType = ws.PlanType
			}
			break
		}
	}

	reqBody, _ := json.Marshal(map[string]any{
		"model": testModel,
		"messages": []map[string]any{
			{"role": "user", "content": "Reply with OK."},
		},
		"max_tokens": 16,
	})

	started := time.Now()
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	out, execErr := adapter.ExecuteChat(ctx, &testConn, reqBody, testModel, false)
	latencyMS := time.Since(started).Milliseconds()

	if execErr != nil {
		statusCode := http.StatusBadGateway
		if upErr, ok := execErr.(*provider.UpstreamError); ok {
			statusCode = upErr.StatusCode
			if upErr.ShouldCooldown() {
				until := time.Now().Add(upErr.CooldownDuration()).Unix()
				_ = db.SetWorkspaceCooldown(conn.ID, wsID, until, upErr.Message)
			}
		}
		updated, _ := db.GetProviderConnection(conn.ID)
		var dto any
		if updated != nil {
			dto = toConnectionDTO(*updated)
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":           false,
			"workspace_id": wsID,
			"model":        testModel,
			"latency_ms":   latencyMS,
			"status_code":  statusCode,
			"error":        execErr.Error(),
			"connection":   dto,
		})
		return
	}

	if out != nil && out.Body != nil {
		_ = out.Body.Close()
	}
	_ = db.SetWorkspaceCooldown(conn.ID, wsID, 0, "")
	if out != nil && out.ObservedQuota != nil {
		_ = db.UpdateWorkspaceQuota(conn.ID, wsID, out.ObservedQuota, testConn.PlanType)
	}
	updated, _ := db.GetProviderConnection(conn.ID)
	var dto any
	if updated != nil {
		dto = toConnectionDTO(*updated)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"workspace_id": wsID,
		"model":        testModel,
		"latency_ms":   latencyMS,
		"connection":   dto,
	})
}

func (a *App) handleGatewayConnectionRefresh(w http.ResponseWriter, r *http.Request) {
	if err := a.syncGatewayDataPaths(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	conn, err := db.GetProviderConnection(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	if conn.ProviderID == "codex" {
		_, _ = provider.DiscoverCodexWorkspaces(r.Context(), conn, nil)
		if adapter, aErr := provider.GetAdapter(conn.Adapter); aErr == nil {
			if models, mErr := adapter.DiscoverModels(r.Context(), conn); mErr == nil && len(models) > 0 {
				ids := make([]string, 0, len(models))
				for _, m := range models {
					ids = append(ids, m.ID)
				}
				_ = db.UpdateConnectionModels(conn.ID, ids)
			}
		}
		updated, err := provider.RefreshCodexWorkspacesQuotas(r.Context(), conn, nil)
		if err != nil {
			writeError(w, http.StatusBadGateway, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"connection": toConnectionDTO(*updated)})
		return
	}
	adapter, err := provider.GetAdapter(conn.Adapter)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, err := adapter.EnsureFreshAuth(r.Context(), conn); err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	if q, qErr := adapter.FetchQuota(r.Context(), conn); qErr == nil && q != nil {
		_ = db.UpdateConnectionQuota(conn.ID, q, conn.PlanType)
	} else if qErr != nil {
		writeError(w, http.StatusBadGateway, qErr.Error())
		return
	}
	if models, mErr := adapter.DiscoverModels(r.Context(), conn); mErr == nil && len(models) > 0 {
		ids := make([]string, 0, len(models))
		for _, m := range models {
			ids = append(ids, m.ID)
		}
		_ = db.UpdateConnectionModels(conn.ID, ids)
	}
	updated, _ := db.GetProviderConnection(conn.ID)
	writeJSON(w, http.StatusOK, map[string]any{"connection": toConnectionDTO(*updated)})
}

func (a *App) handleGatewayConnectionTest(w http.ResponseWriter, r *http.Request) {
	if err := a.syncGatewayDataPaths(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	conn, err := db.GetProviderConnection(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	adapter, err := provider.GetAdapter(conn.Adapter)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	models, err := adapter.DiscoverModels(r.Context(), conn)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	ids := make([]string, 0, len(models))
	for _, m := range models {
		ids = append(ids, m.ID)
	}
	if len(ids) > 0 {
		_ = db.UpdateConnectionModels(conn.ID, ids)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"count":  len(ids),
		"models": ids,
	})
}

type jobOutputWriter struct {
	job *Job
}

func (w *jobOutputWriter) Write(p []byte) (int, error) {
	if w != nil && w.job != nil && len(p) > 0 {
		w.job.appendEvent(jobEvent{Kind: "output", Text: string(p)})
	}
	return len(p), nil
}

func (a *App) handleGatewayCodexOAuth(w http.ResponseWriter, r *http.Request) {
	if err := a.syncGatewayDataPaths(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	var req struct {
		Email       string `json:"email,omitempty"`
		WorkspaceID string `json:"workspace_id,omitempty"`
		Browser     string `json:"browser,omitempty"`
		ProfileDir  string `json:"profile_dir,omitempty"`
		Incognito   bool   `json:"incognito,omitempty"`
		NoOpen      bool   `json:"no_open,omitempty"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}

	jobID := fmt.Sprintf("job-%d", a.jobSeq.Add(1))
	ctx, cancel := context.WithCancel(context.Background())
	preview := "anti provider add-codex"
	if strings.TrimSpace(req.Email) != "" {
		preview += " " + strings.TrimSpace(req.Email)
	}
	job := newJob(jobID, preview, cancel)
	a.storeJob(job)

	go func() {
		writer := &jobOutputWriter{job: job}
		conn, err := provider.LoginCodexOAuth(ctx, provider.CodexLoginOptions{
			Email:         strings.TrimSpace(req.Email),
			WorkspaceID:   strings.TrimSpace(req.WorkspaceID),
			Browser:       strings.TrimSpace(req.Browser),
			ProfileDir:    strings.TrimSpace(req.ProfileDir),
			Incognito:     req.Incognito,
			NoBrowserOpen: req.NoOpen,
		}, writer)
		if err != nil {
			job.appendEvent(jobEvent{Kind: "output", Text: "Hata: " + err.Error() + "\n"})
			job.finish(1, err.Error())
			return
		}
		_, _ = fmt.Fprintf(writer, "Codex hesabı eklendi: %s (Workspace: %s)\n", conn.Email, conn.WorkspaceName)
		job.finish(0, "")
	}()

	writeJSON(w, http.StatusOK, map[string]string{
		"job_id":       jobID,
		"command_line": preview,
	})
}

func (a *App) handleGatewayCodexImportCLI(w http.ResponseWriter, r *http.Request) {
	if err := a.syncGatewayDataPaths(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	conn, err := provider.ImportCodexCLIAuth(r.Context())
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"connection": toConnectionDTO(*conn)})
}

func (a *App) handleGatewayKeysList(w http.ResponseWriter, r *http.Request) {
	if err := a.syncGatewayDataPaths(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	keys, err := db.ListAPIKeys()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if keys == nil {
		keys = []db.APIKeyRecord{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"keys": keys})
}

func (a *App) handleGatewayKeysCreate(w http.ResponseWriter, r *http.Request) {
	if err := a.syncGatewayDataPaths(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	var req struct {
		Name               string   `json:"name"`
		RoutingMode        string   `json:"routing_mode"`
		PinnedConnectionID string   `json:"pinned_connection_id,omitempty"`
		PinnedWorkspaceID  string   `json:"pinned_workspace_id,omitempty"`
		AllowedProviders   []string `json:"allowed_providers,omitempty"`
		AllowedConnections []string `json:"allowed_connections,omitempty"`
		AllowedModels      []string `json:"allowed_models,omitempty"`
		RPMLimit           int      `json:"rpm_limit"`
		DailyReqLimit      int      `json:"daily_req_limit"`
		MinQuotaPct        int      `json:"min_quota_pct"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		writeError(w, http.StatusBadRequest, "name is required")
		return
	}
	mode := strings.ToLower(strings.TrimSpace(req.RoutingMode))
	if mode == "" {
		mode = "sticky_drain"
	}
	plain, prefix, hash, err := apikey.GenerateKey()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	rec, err := db.CreateAPIKey(&db.APIKeyRecord{
		Name:               strings.TrimSpace(req.Name),
		KeyPrefix:          prefix,
		KeyHash:            hash,
		RoutingMode:        mode,
		PinnedConnectionID: strings.TrimSpace(req.PinnedConnectionID),
		PinnedWorkspaceID:  strings.TrimSpace(req.PinnedWorkspaceID),
		AllowedProviders:   req.AllowedProviders,
		AllowedConnections: req.AllowedConnections,
		AllowedModels:      req.AllowedModels,
		RPMLimit:           req.RPMLimit,
		DailyReqLimit:      req.DailyReqLimit,
		MinQuotaPct:        req.MinQuotaPct,
		Enabled:            true,
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"key":       rec,
		"plaintext": plain,
	})
}

func (a *App) handleGatewayKeyPatch(w http.ResponseWriter, r *http.Request) {
	if err := a.syncGatewayDataPaths(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	rec, err := db.FindAPIKeyByIDOrName(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	var req struct {
		Name               *string  `json:"name,omitempty"`
		RoutingMode        *string  `json:"routing_mode,omitempty"`
		PinnedConnectionID *string  `json:"pinned_connection_id,omitempty"`
		PinnedWorkspaceID  *string  `json:"pinned_workspace_id,omitempty"`
		AllowedProviders   []string `json:"allowed_providers,omitempty"`
		AllowedConnections []string `json:"allowed_connections,omitempty"`
		AllowedModels      []string `json:"allowed_models,omitempty"`
		RPMLimit           *int     `json:"rpm_limit,omitempty"`
		DailyReqLimit      *int     `json:"daily_req_limit,omitempty"`
		MinQuotaPct        *int     `json:"min_quota_pct,omitempty"`
		Enabled            *bool    `json:"enabled,omitempty"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	if req.Name != nil && strings.TrimSpace(*req.Name) != "" {
		rec.Name = strings.TrimSpace(*req.Name)
	}
	if req.RoutingMode != nil && strings.TrimSpace(*req.RoutingMode) != "" {
		rec.RoutingMode = strings.ToLower(strings.TrimSpace(*req.RoutingMode))
	}
	if req.PinnedConnectionID != nil {
		rec.PinnedConnectionID = strings.TrimSpace(*req.PinnedConnectionID)
	}
	if req.PinnedWorkspaceID != nil {
		rec.PinnedWorkspaceID = strings.TrimSpace(*req.PinnedWorkspaceID)
	}
	if req.AllowedProviders != nil {
		rec.AllowedProviders = req.AllowedProviders
	}
	if req.AllowedConnections != nil {
		rec.AllowedConnections = req.AllowedConnections
	}
	if req.AllowedModels != nil {
		rec.AllowedModels = req.AllowedModels
	}
	if req.RPMLimit != nil && *req.RPMLimit > 0 {
		rec.RPMLimit = *req.RPMLimit
	}
	if req.DailyReqLimit != nil && *req.DailyReqLimit >= 0 {
		rec.DailyReqLimit = *req.DailyReqLimit
	}
	if req.MinQuotaPct != nil && *req.MinQuotaPct >= 0 {
		rec.MinQuotaPct = *req.MinQuotaPct
	}
	if req.Enabled != nil {
		rec.Enabled = *req.Enabled
	}
	if err := db.UpdateAPIKey(rec); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"key": rec})
}

func (a *App) handleGatewayKeyDelete(w http.ResponseWriter, r *http.Request) {
	if err := a.syncGatewayDataPaths(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := db.DeleteAPIKey(r.PathValue("id")); err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

func (a *App) handleGatewayProxyStatus(w http.ResponseWriter, r *http.Request) {
	_ = a.syncGatewayDataPaths()
	autoRaw, _ := db.GetSetting(settingGatewayAutostart)
	st := proxy.ProxyStatus{Host: proxy.DefaultHost, Port: proxy.DefaultPort, BaseURL: fmt.Sprintf("http://%s:%d/v1", proxy.DefaultHost, proxy.DefaultPort)}
	if a.proxyMgr != nil {
		st = a.proxyMgr.Status()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":                  st,
		"autostart":               strings.TrimSpace(autoRaw) == "true",
		"quota_shield_pct":        proxy.PreExhaustionFloorPct(),
		"antigravity_auto_switch": proxy.AntigravityAutoSwitchEnabled(),
	})
}

func (a *App) handleGatewayProxyStart(w http.ResponseWriter, r *http.Request) {
	if err := a.syncGatewayDataPaths(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	var req struct {
		Host string `json:"host,omitempty"`
		Port int    `json:"port,omitempty"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req)
	port := req.Port
	if port <= 0 {
		port = proxy.DefaultPort
	}
	host := strings.TrimSpace(req.Host)
	if host == "" {
		host = proxy.DefaultHost
	}
	if a.proxyMgr == nil {
		a.proxyMgr = proxy.NewManager()
	}
	if err := a.proxyMgr.Start(host, port, false); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	a.notifyProxyStateChanged()
	_ = db.SetSetting(settingGatewayPort, strconv.Itoa(a.proxyMgr.Status().Port))
	autoRaw, _ := db.GetSetting(settingGatewayAutostart)
	writeJSON(w, http.StatusOK, map[string]any{
		"status":                  a.proxyMgr.Status(),
		"autostart":               strings.TrimSpace(autoRaw) == "true",
		"quota_shield_pct":        proxy.PreExhaustionFloorPct(),
		"antigravity_auto_switch": proxy.AntigravityAutoSwitchEnabled(),
	})
}

func (a *App) handleGatewayProxyStop(w http.ResponseWriter, r *http.Request) {
	if a.proxyMgr != nil {
		_ = a.proxyMgr.Stop(r.Context())
	}
	a.notifyProxyStateChanged()
	_ = a.syncGatewayDataPaths()
	autoRaw, _ := db.GetSetting(settingGatewayAutostart)
	st := proxy.ProxyStatus{Host: proxy.DefaultHost, Port: proxy.DefaultPort, BaseURL: fmt.Sprintf("http://%s:%d/v1", proxy.DefaultHost, proxy.DefaultPort)}
	if a.proxyMgr != nil {
		st = a.proxyMgr.Status()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":                  st,
		"autostart":               strings.TrimSpace(autoRaw) == "true",
		"quota_shield_pct":        proxy.PreExhaustionFloorPct(),
		"antigravity_auto_switch": proxy.AntigravityAutoSwitchEnabled(),
	})
}

func (a *App) handleGatewayProxyQuotaShield(w http.ResponseWriter, r *http.Request) {
	if err := a.syncGatewayDataPaths(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	var req struct {
		QuotaShieldPct int `json:"quota_shield_pct"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	if req.QuotaShieldPct < 0 || req.QuotaShieldPct > 50 {
		writeError(w, http.StatusBadRequest, "quota_shield_pct 0..50 arasında olmalıdır")
		return
	}
	if err := db.SetSetting("quota_shield_pct", strconv.Itoa(req.QuotaShieldPct)); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"quota_shield_pct": req.QuotaShieldPct,
	})
}

func (a *App) handleGatewayProxyAntigravityAutoSwitch(w http.ResponseWriter, r *http.Request) {
	if err := a.syncGatewayDataPaths(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	if err := proxy.SetAntigravityAutoSwitchEnabled(req.Enabled); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"antigravity_auto_switch": proxy.AntigravityAutoSwitchEnabled(),
	})
}

func (a *App) handleGatewayProxyAutostart(w http.ResponseWriter, r *http.Request) {
	if err := a.syncGatewayDataPaths(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	var req struct {
		Autostart bool `json:"autostart"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	val := "false"
	if req.Autostart {
		val = "true"
	}
	if err := db.SetSetting(settingGatewayAutostart, val); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"autostart": req.Autostart})
}

func (a *App) handleGatewayUsage(w http.ResponseWriter, r *http.Request) {
	if err := a.syncGatewayDataPaths(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	hours := 24
	if hStr := r.URL.Query().Get("hours"); hStr != "" {
		if h, err := strconv.Atoi(hStr); err == nil && h > 0 && h <= 24*30 {
			hours = h
		}
	}
	keyID := r.URL.Query().Get("key_id")
	since := time.Now().Add(-time.Duration(hours) * time.Hour).Unix()
	sum, err := db.QueryProxyUsageSummary(since, keyID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	logs, err := db.ListRecentProxyUsageLogsSince(50, keyID, since)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if logs == nil {
		logs = []db.ProxyUsageLog{}
	}
	var totalCost float64
	for i := range sum.ByModel {
		cost, pricing := provider.EstimateModelCostUSD(
			sum.ByModel[i].ProviderID,
			sum.ByModel[i].Model,
			sum.ByModel[i].PromptTokens,
			sum.ByModel[i].CompletionTokens,
		)
		sum.ByModel[i].EstimatedCostUSD = cost
		sum.ByModel[i].InputPricePerM = pricing.InputPerMillion
		sum.ByModel[i].OutputPricePerM = pricing.OutputPerMillion
		sum.ByModel[i].IsSubscription = pricing.IsSubscription
		totalCost += cost
	}
	sum.EstimatedCostUSD = totalCost
	for i := range logs {
		cost, _ := provider.EstimateModelCostUSD(
			logs[i].ProviderID,
			logs[i].Model,
			logs[i].PromptTokens,
			logs[i].CompletionTokens,
		)
		logs[i].EstimatedCostUSD = cost
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"summary": sum,
		"logs":    logs,
	})
}

func (a *App) handleGatewayCombosList(w http.ResponseWriter, r *http.Request) {
	if err := a.syncGatewayDataPaths(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	list, err := db.ListCombos()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if list == nil {
		list = []db.ComboRecord{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"combos": list})
}

func (a *App) handleGatewayCombosCreate(w http.ResponseWriter, r *http.Request) {
	if err := a.syncGatewayDataPaths(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	var req struct {
		ID          string         `json:"id,omitempty"`
		Name        string         `json:"name"`
		Description string         `json:"description,omitempty"`
		Strategy    string         `json:"strategy,omitempty"`
		Steps       []db.ComboStep `json:"steps"`
		Enabled     *bool          `json:"enabled,omitempty"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	saved, err := db.UpsertCombo(&db.ComboRecord{
		ID:          req.ID,
		Name:        req.Name,
		Description: req.Description,
		Strategy:    req.Strategy,
		Steps:       req.Steps,
		Enabled:     enabled,
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"combo": saved})
}

func (a *App) handleGatewayComboPatch(w http.ResponseWriter, r *http.Request) {
	if err := a.syncGatewayDataPaths(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	existing, err := db.GetComboByIDOrName(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	var req struct {
		Name        *string         `json:"name,omitempty"`
		Description *string         `json:"description,omitempty"`
		Strategy    *string         `json:"strategy,omitempty"`
		Steps       *[]db.ComboStep `json:"steps,omitempty"`
		Enabled     *bool           `json:"enabled,omitempty"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	if req.Name != nil {
		existing.Name = *req.Name
	}
	if req.Description != nil {
		existing.Description = *req.Description
	}
	if req.Strategy != nil {
		existing.Strategy = *req.Strategy
	}
	if req.Steps != nil {
		existing.Steps = *req.Steps
	}
	if req.Enabled != nil {
		existing.Enabled = *req.Enabled
	}
	saved, err := db.UpsertCombo(existing)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"combo": saved})
}

func (a *App) handleGatewayComboDelete(w http.ResponseWriter, r *http.Request) {
	if err := a.syncGatewayDataPaths(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := db.DeleteCombo(r.PathValue("id")); err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

func (a *App) handleGatewayComboTest(w http.ResponseWriter, r *http.Request) {
	if err := a.syncGatewayDataPaths(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	combo, err := db.GetComboByIDOrName(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	if len(combo.Steps) == 0 {
		writeError(w, http.StatusBadRequest, "combo adımı tanımlı değil")
		return
	}
	conns, err := db.ListProviderConnections("")
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	probeBody, _ := json.Marshal(map[string]any{
		"model":      "combo/" + combo.Name,
		"max_tokens": 16,
		"messages": []map[string]any{
			{"role": "user", "content": "Reply with OK"},
		},
	})
	testKey := &db.APIKeyRecord{
		ID:          "gui-combo-test",
		RoutingMode: "sticky_drain",
	}
	orderedSteps := combo.Steps
	if strings.EqualFold(strings.TrimSpace(combo.Strategy), "smart_orchestrate") {
		orderedSteps = proxy.OrderComboStepsForSmartOrchestration(combo.Steps, probeBody, conns, testKey)
	}

	started := time.Now()
	var lastErr error
	var failReasons []string
	ctx, cancel := context.WithTimeout(r.Context(), 35*time.Second)
	defer cancel()

	for _, step := range orderedSteps {
		var stepConns []db.ProviderConnection
		for _, c := range conns {
			if !strings.EqualFold(c.ProviderID, step.ProviderID) {
				continue
			}
			if step.ConnectionID != "" && c.ID != step.ConnectionID {
				continue
			}
			stepConns = append(stepConns, c)
		}
		if len(stepConns) == 0 {
			failReasons = append(failReasons, step.ProviderID+"/"+step.Model+": bağlantı yok")
			continue
		}
		cands, selErr := proxy.SelectCandidates(testKey, step.ProviderID, step.Model, stepConns)
		if selErr != nil {
			failReasons = append(failReasons, step.ProviderID+"/"+step.Model+": "+selErr.Error())
			continue
		}
		adapter, aErr := provider.GetAdapter(cands[0].Adapter)
		if aErr != nil {
			failReasons = append(failReasons, step.ProviderID+"/"+step.Model+": "+aErr.Error())
			continue
		}
		for _, cand := range cands {
			out, execErr := adapter.ExecuteChat(ctx, &cand, probeBody, step.Model, false)
			if execErr != nil {
				lastErr = execErr
				failReasons = append(failReasons, step.ProviderID+"/"+step.Model+": "+execErr.Error())
				continue
			}
			if out != nil && out.Body != nil {
				_ = out.Body.Close()
			}
			preview := ""
			if out != nil && len(out.JSONBody) > 0 {
				var parsed struct {
					Choices []struct {
						Message struct {
							Content string `json:"content"`
						} `json:"message"`
					} `json:"choices"`
				}
				if json.Unmarshal(out.JSONBody, &parsed) == nil && len(parsed.Choices) > 0 {
					preview = strings.TrimSpace(parsed.Choices[0].Message.Content)
				}
			}
			status := http.StatusOK
			if out != nil && out.StatusCode > 0 {
				status = out.StatusCode
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"ok":         true,
				"status":     status,
				"provider":   cand.ProviderID,
				"model":      step.Model,
				"workspace":  cand.WorkspaceName,
				"latency_ms": time.Since(started).Milliseconds(),
				"preview":    preview,
			})
			return
		}
	}

	errMsg := "combo testi başarısız"
	if len(failReasons) > 0 {
		errMsg = strings.Join(failReasons, "; ")
	} else if lastErr != nil {
		errMsg = lastErr.Error()
	}
	writeError(w, http.StatusBadGateway, errMsg)
}

func (a *App) handleGatewaySessionsList(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"sessions":       provider.DefaultACPPool().ListSessions(),
		"fast_lane_hits": proxy.FastLaneHits(),
	})
}

func (a *App) handleGatewaySessionClose(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeError(w, http.StatusBadRequest, "session id gerekli")
		return
	}
	closed := provider.DefaultACPPool().CloseSession(id)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"closed": closed,
		"id":     id,
	})
}
