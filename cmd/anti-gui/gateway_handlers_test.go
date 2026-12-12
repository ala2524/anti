package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ala2524/anti/internal/db"
	"github.com/ala2524/anti/internal/paths"
)

func newTestGatewayApp(t *testing.T) (*App, http.Handler) {
	t.Helper()
	dir := t.TempDir()
	app := NewApp(AppConfig{
		ForcePort:    true,
		ForceDataDir: dir,
		PortableRoot: dir,
	})
	t.Cleanup(app.stopAllJobs)
	mux := http.NewServeMux()
	app.registerRoutes(mux)
	return app, mux
}

func TestGatewayHandlersCRUDAndProxyLifecycle(t *testing.T) {
	_, handler := newTestGatewayApp(t)

	// 1. Presets
	req := httptest.NewRequest(http.MethodGet, "/api/gateway/presets", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"codex"`) {
		t.Fatalf("GET /api/gateway/presets failed: %d %s", rec.Code, rec.Body.String())
	}

	// 2. Create OpenAI-compatible connection
	connPayload := map[string]any{
		"provider_id": "ollama",
		"label":       "Local Ollama",
		"models":      []string{"qwen2.5-coder"},
	}
	b, _ := json.Marshal(connPayload)
	cReq := httptest.NewRequest(http.MethodPost, "/api/gateway/connections", bytes.NewReader(b))
	cRec := httptest.NewRecorder()
	handler.ServeHTTP(cRec, cReq)
	if cRec.Code != http.StatusCreated {
		t.Fatalf("POST /api/gateway/connections failed: %d %s", cRec.Code, cRec.Body.String())
	}
	var cResp struct {
		Connection gatewayConnectionDTO `json:"connection"`
	}
	if err := json.Unmarshal(cRec.Body.Bytes(), &cResp); err != nil {
		t.Fatal(err)
	}
	if cResp.Connection.ID == "" || cResp.Connection.ProviderID != "ollama" {
		t.Fatalf("unexpected created connection: %#v", cResp.Connection)
	}

	// 3. Create API key
	kPayload := map[string]any{
		"name":                 "cursor-local",
		"routing_mode":         "pinned",
		"pinned_connection_id": cResp.Connection.ID,
		"rpm_limit":            30,
	}
	kb, _ := json.Marshal(kPayload)
	kReq := httptest.NewRequest(http.MethodPost, "/api/gateway/keys", bytes.NewReader(kb))
	kRec := httptest.NewRecorder()
	handler.ServeHTTP(kRec, kReq)
	if kRec.Code != http.StatusCreated || !strings.Contains(kRec.Body.String(), "anti_sk_") {
		t.Fatalf("POST /api/gateway/keys failed: %d %s", kRec.Code, kRec.Body.String())
	}

	// 4. Start & Stop local proxy
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	freePort := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	startBody := []byte(fmt.Sprintf(`{"host":"127.0.0.1","port":%d}`, freePort))
	sReq := httptest.NewRequest(http.MethodPost, "/api/gateway/proxy/start", bytes.NewReader(startBody))
	sRec := httptest.NewRecorder()
	handler.ServeHTTP(sRec, sReq)
	if sRec.Code != http.StatusOK || !strings.Contains(sRec.Body.String(), `"running":true`) {
		t.Fatalf("POST /api/gateway/proxy/start failed: %d %s", sRec.Code, sRec.Body.String())
	}

	stopReq := httptest.NewRequest(http.MethodPost, "/api/gateway/proxy/stop", nil)
	stopRec := httptest.NewRecorder()
	handler.ServeHTTP(stopRec, stopReq)
	if stopRec.Code != http.StatusOK || !strings.Contains(stopRec.Body.String(), `"running":false`) {
		t.Fatalf("POST /api/gateway/proxy/stop failed: %d %s", stopRec.Code, stopRec.Body.String())
	}

	// 5. Usage endpoint
	uReq := httptest.NewRequest(http.MethodGet, "/api/gateway/usage", nil)
	uRec := httptest.NewRecorder()
	handler.ServeHTTP(uRec, uReq)
	if uRec.Code != http.StatusOK || !strings.Contains(uRec.Body.String(), `"summary"`) {
		t.Fatalf("GET /api/gateway/usage failed: %d %s", uRec.Code, uRec.Body.String())
	}

	// 6. Codex multi-workspace select_all & selective enabled_ids
	codexConn, err := db.UpsertProviderConnection(&db.ProviderConnection{
		ProviderID:  "codex",
		Adapter:     "codex_oauth",
		Label:       "outlook@example.com",
		Email:       "outlook@example.com",
		WorkspaceID: "ws-1",
		Workspaces: []db.WorkspaceInfo{
			{ID: "ws-1", Name: "Personal", Enabled: true, IsDefault: true},
			{ID: "ws-2", Name: "Team A", Enabled: false},
			{ID: "ws-3", Name: "Team B", Enabled: false},
		},
		Enabled:  true,
		AuthType: "oauth_pkce",
		Auth:     &db.ConnectionAuth{AccessToken: "tok", RefreshToken: "ref"},
	})
	if err != nil {
		t.Fatal(err)
	}
	selAllReq := httptest.NewRequest(http.MethodPost, "/api/gateway/connections/"+codexConn.ID+"/workspaces/select", strings.NewReader(`{"select_all":true}`))
	selAllRec := httptest.NewRecorder()
	handler.ServeHTTP(selAllRec, selAllReq)
	if selAllRec.Code != http.StatusOK {
		t.Fatalf("select_all failed: %d %s", selAllRec.Code, selAllRec.Body.String())
	}
	var selResp struct {
		Connection gatewayConnectionDTO `json:"connection"`
	}
	if err := json.Unmarshal(selAllRec.Body.Bytes(), &selResp); err != nil {
		t.Fatal(err)
	}
	for _, ws := range selResp.Connection.Workspaces {
		if !ws.Enabled {
			t.Fatalf("expected all workspaces enabled after select_all: %#v", selResp.Connection.Workspaces)
		}
	}

	selOneReq := httptest.NewRequest(http.MethodPost, "/api/gateway/connections/"+codexConn.ID+"/workspaces/select", strings.NewReader(`{"enabled_ids":["ws-2"],"default_workspace_id":"ws-2"}`))
	selOneRec := httptest.NewRecorder()
	handler.ServeHTTP(selOneRec, selOneReq)
	if selOneRec.Code != http.StatusOK {
		t.Fatalf("selective select failed: %d %s", selOneRec.Code, selOneRec.Body.String())
	}
	_ = json.Unmarshal(selOneRec.Body.Bytes(), &selResp)
	if selResp.Connection.WorkspaceID != "ws-2" || selResp.Connection.Workspaces[0].Enabled || !selResp.Connection.Workspaces[1].Enabled {
		t.Fatalf("unexpected selective workspace result: %#v", selResp.Connection)
	}

	// 7. Rename connection label
	labelReq := httptest.NewRequest(http.MethodPatch, "/api/gateway/connections/"+codexConn.ID, strings.NewReader(`{"label":"İş Hesabım"}`))
	labelRec := httptest.NewRecorder()
	handler.ServeHTTP(labelRec, labelReq)
	if labelRec.Code != http.StatusOK {
		t.Fatalf("connection label patch failed: %d %s", labelRec.Code, labelRec.Body.String())
	}
	var labelResp struct {
		Connection gatewayConnectionDTO `json:"connection"`
	}
	_ = json.Unmarshal(labelRec.Body.Bytes(), &labelResp)
	if labelResp.Connection.Label != "İş Hesabım" {
		t.Fatalf("expected updated label, got %q", labelResp.Connection.Label)
	}

	// 8. Rename, hide, unhide, and delete workspace
	wsRenameReq := httptest.NewRequest(http.MethodPatch, "/api/gateway/connections/"+codexConn.ID+"/workspaces/ws-2", strings.NewReader(`{"name":"Ekip Ana"}`))
	wsRenameRec := httptest.NewRecorder()
	handler.ServeHTTP(wsRenameRec, wsRenameReq)
	if wsRenameRec.Code != http.StatusOK {
		t.Fatalf("workspace rename failed: %d %s", wsRenameRec.Code, wsRenameRec.Body.String())
	}
	var wsRenameResp struct {
		Connection gatewayConnectionDTO `json:"connection"`
	}
	_ = json.Unmarshal(wsRenameRec.Body.Bytes(), &wsRenameResp)
	if wsRenameResp.Connection.Workspaces[1].Name != "Ekip Ana" || wsRenameResp.Connection.WorkspaceName != "Ekip Ana" {
		t.Fatalf("expected workspace rename + active WorkspaceName sync, got %#v", wsRenameResp.Connection)
	}

	wsHideReq := httptest.NewRequest(http.MethodPatch, "/api/gateway/connections/"+codexConn.ID+"/workspaces/ws-2", strings.NewReader(`{"hidden":true}`))
	wsHideRec := httptest.NewRecorder()
	handler.ServeHTTP(wsHideRec, wsHideReq)
	if wsHideRec.Code != http.StatusOK {
		t.Fatalf("workspace hide failed: %d %s", wsHideRec.Code, wsHideRec.Body.String())
	}
	var wsHideResp struct {
		Connection gatewayConnectionDTO `json:"connection"`
	}
	_ = json.Unmarshal(wsHideRec.Body.Bytes(), &wsHideResp)
	if !wsHideResp.Connection.Workspaces[1].Hidden || wsHideResp.Connection.Workspaces[1].Enabled {
		t.Fatalf("expected ws-2 hidden & disabled, got %#v", wsHideResp.Connection.Workspaces[1])
	}

	wsUnhideReq := httptest.NewRequest(http.MethodPatch, "/api/gateway/connections/"+codexConn.ID+"/workspaces/ws-2", strings.NewReader(`{"hidden":false}`))
	wsUnhideRec := httptest.NewRecorder()
	handler.ServeHTTP(wsUnhideRec, wsUnhideReq)
	if wsUnhideRec.Code != http.StatusOK {
		t.Fatalf("workspace unhide failed: %d %s", wsUnhideRec.Code, wsUnhideRec.Body.String())
	}
	var wsUnhideResp struct {
		Connection gatewayConnectionDTO `json:"connection"`
	}
	_ = json.Unmarshal(wsUnhideRec.Body.Bytes(), &wsUnhideResp)
	if wsUnhideResp.Connection.Workspaces[1].Hidden {
		t.Fatalf("expected ws-2 unhidden, got %#v", wsUnhideResp.Connection.Workspaces[1])
	}

	wsDelReq := httptest.NewRequest(http.MethodDelete, "/api/gateway/connections/"+codexConn.ID+"/workspaces/ws-3", nil)
	wsDelRec := httptest.NewRecorder()
	handler.ServeHTTP(wsDelRec, wsDelReq)
	if wsDelRec.Code != http.StatusOK {
		t.Fatalf("workspace delete failed: %d %s", wsDelRec.Code, wsDelRec.Body.String())
	}
	var wsDelResp struct {
		Connection gatewayConnectionDTO `json:"connection"`
	}
	_ = json.Unmarshal(wsDelRec.Body.Bytes(), &wsDelResp)
	if len(wsDelResp.Connection.Workspaces) != 2 {
		t.Fatalf("expected 2 workspaces remaining after delete, got %d", len(wsDelResp.Connection.Workspaces))
	}

	// 9. Combos CRUD
	comboReq := httptest.NewRequest(http.MethodPost, "/api/gateway/combos", strings.NewReader(`{"name":"coding-pro","steps":[{"provider_id":"codex","model":"gpt-5.6-sol"},{"provider_id":"ollama","model":"qwen2.5-coder"}]}`))
	comboRec := httptest.NewRecorder()
	handler.ServeHTTP(comboRec, comboReq)
	if comboRec.Code != http.StatusCreated || !strings.Contains(comboRec.Body.String(), `"coding-pro"`) {
		t.Fatalf("POST /api/gateway/combos failed: %d %s", comboRec.Code, comboRec.Body.String())
	}
	var comboResp struct {
		Combo db.ComboRecord `json:"combo"`
	}
	_ = json.Unmarshal(comboRec.Body.Bytes(), &comboResp)

	listComboReq := httptest.NewRequest(http.MethodGet, "/api/gateway/combos", nil)
	listComboRec := httptest.NewRecorder()
	handler.ServeHTTP(listComboRec, listComboReq)
	if listComboRec.Code != http.StatusOK || !strings.Contains(listComboRec.Body.String(), `"coding-pro"`) {
		t.Fatalf("GET /api/gateway/combos failed: %d %s", listComboRec.Code, listComboRec.Body.String())
	}

	delComboReq := httptest.NewRequest(http.MethodDelete, "/api/gateway/combos/"+comboResp.Combo.ID, nil)
	delComboRec := httptest.NewRecorder()
	handler.ServeHTTP(delComboRec, delComboReq)
	if delComboRec.Code != http.StatusOK {
		t.Fatalf("DELETE /api/gateway/combos failed: %d %s", delComboRec.Code, delComboRec.Body.String())
	}
}

func TestGatewayComboTestAndPortableMigrate(t *testing.T) {
	// 1. Live combo test endpoint against an ephemeral OpenAI-compatible mock upstream.
	mockUpstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/chat/completions" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"id":"cmpl-test","object":"chat.completion","choices":[{"index":0,"message":{"role":"assistant","content":"OK"},"finish_reason":"stop"}]}`)
			return
		}
		http.NotFound(w, r)
	}))
	defer mockUpstream.Close()

	app, handler := newTestGatewayApp(t)
	connPayload, _ := json.Marshal(map[string]any{
		"provider_id": "custom",
		"label":       "Mock Upstream",
		"base_url":    mockUpstream.URL + "/v1",
		"models":      []string{"mock-model"},
		"enabled":     true,
	})
	connRec := httptest.NewRecorder()
	handler.ServeHTTP(connRec, httptest.NewRequest(http.MethodPost, "/api/gateway/connections", bytes.NewReader(connPayload)))
	if connRec.Code != http.StatusCreated {
		t.Fatalf("seed connection failed: %d %s", connRec.Code, connRec.Body.String())
	}

	comboRec := httptest.NewRecorder()
	handler.ServeHTTP(comboRec, httptest.NewRequest(http.MethodPost, "/api/gateway/combos", strings.NewReader(`{"name":"test-chain","steps":[{"provider_id":"custom","model":"mock-model"}]}`)))
	if comboRec.Code != http.StatusCreated {
		t.Fatalf("create combo failed: %d %s", comboRec.Code, comboRec.Body.String())
	}

	testRec := httptest.NewRecorder()
	handler.ServeHTTP(testRec, httptest.NewRequest(http.MethodPost, "/api/gateway/combos/test-chain/test", nil))
	if testRec.Code != http.StatusOK || !strings.Contains(testRec.Body.String(), `"preview":"OK"`) {
		t.Fatalf("POST /api/gateway/combos/test-chain/test failed: %d %s", testRec.Code, testRec.Body.String())
	}

	// 2. Portable data/ migration endpoint (conflict guard + overwrite=true).
	srcDir := t.TempDir()
	paths.SetDataDirOverride(srcDir)
	if err := db.EnsureStore(); err != nil {
		t.Fatalf("seed source dir: %v", err)
	}
	if _, err := db.UpsertCombo(&db.ComboRecord{
		Name:    "migrated-combo",
		Enabled: true,
		Steps:   []db.ComboStep{{ProviderID: "custom", Model: "mock-model"}},
	}); err != nil {
		t.Fatalf("seed combo in source dir: %v", err)
	}
	db.CloseDBPool()

	// Point back to app data dir and trigger migrate without overwrite (dest already has DB -> 409).
	_ = app.syncGatewayDataPaths()
	migBody1, _ := json.Marshal(map[string]any{"source_dir": srcDir, "overwrite": false})
	migRec1 := httptest.NewRecorder()
	handler.ServeHTTP(migRec1, httptest.NewRequest(http.MethodPost, "/api/portable/migrate", bytes.NewReader(migBody1)))
	if migRec1.Code != http.StatusConflict {
		t.Fatalf("expected 409 conflict without overwrite, got %d (%s)", migRec1.Code, migRec1.Body.String())
	}

	// Retry with overwrite=true -> succeeds and copies cloud_accounts.db + .mk.
	migBody2, _ := json.Marshal(map[string]any{"source_dir": srcDir, "overwrite": true})
	migRec2 := httptest.NewRecorder()
	handler.ServeHTTP(migRec2, httptest.NewRequest(http.MethodPost, "/api/portable/migrate", bytes.NewReader(migBody2)))
	if migRec2.Code != http.StatusOK || !strings.Contains(migRec2.Body.String(), `"ok":true`) {
		t.Fatalf("expected 200 on portable migrate overwrite=true, got %d (%s)", migRec2.Code, migRec2.Body.String())
	}
	if _, err := os.Stat(filepath.Join(app.dataDir, "cloud_accounts.db")); err != nil {
		t.Fatalf("expected destination DB after migrate: %v", err)
	}
	migratedCombo, err := db.GetComboByIDOrName("migrated-combo")
	if err != nil || migratedCombo == nil {
		t.Fatalf("expected migrated combo in destination DB, got err=%v", err)
	}

	// 3. Proxy Quota Shield endpoint & status exposure
	shieldBody := strings.NewReader(`{"quota_shield_pct":10}`)
	shieldRec := httptest.NewRecorder()
	handler.ServeHTTP(shieldRec, httptest.NewRequest(http.MethodPost, "/api/gateway/proxy/quota-shield", shieldBody))
	if shieldRec.Code != http.StatusOK || !strings.Contains(shieldRec.Body.String(), `"quota_shield_pct":10`) {
		t.Fatalf("POST /api/gateway/proxy/quota-shield failed: %d %s", shieldRec.Code, shieldRec.Body.String())
	}
	stRec := httptest.NewRecorder()
	handler.ServeHTTP(stRec, httptest.NewRequest(http.MethodGet, "/api/gateway/proxy/status", nil))
	if stRec.Code != http.StatusOK || !strings.Contains(stRec.Body.String(), `"quota_shield_pct":10`) {
		t.Fatalf("expected quota_shield_pct:10 in proxy status, got %d %s", stRec.Code, stRec.Body.String())
	}

	// 4. Antigravity opt-in auto-switch toggle & status exposure
	t.Setenv("ANTI_ANTIGRAVITY_AUTO_SWITCH", "")
	asRec := httptest.NewRecorder()
	handler.ServeHTTP(asRec, httptest.NewRequest(http.MethodPost, "/api/gateway/proxy/antigravity-autoswitch", strings.NewReader(`{"enabled":true}`)))
	if asRec.Code != http.StatusOK || !strings.Contains(asRec.Body.String(), `"antigravity_auto_switch":true`) {
		t.Fatalf("POST /api/gateway/proxy/antigravity-autoswitch failed: %d %s", asRec.Code, asRec.Body.String())
	}
	stRec2 := httptest.NewRecorder()
	handler.ServeHTTP(stRec2, httptest.NewRequest(http.MethodGet, "/api/gateway/proxy/status", nil))
	if stRec2.Code != http.StatusOK || !strings.Contains(stRec2.Body.String(), `"antigravity_auto_switch":true`) {
		t.Fatalf("expected antigravity_auto_switch:true in proxy status, got %d %s", stRec2.Code, stRec2.Body.String())
	}

	// 5. Antigravity connection DTO enriches active CLI Google account email
	tok := &db.Token{Email: "agy-active@example.com", AccessToken: "tok-a", RefreshToken: "tok-r"}
	if err := db.UpsertAccount("agy-active@example.com", "Agy User", "", tok, nil); err != nil {
		t.Fatalf("UpsertAccount: %v", err)
	}
	agyAcc, err := db.FindAccount("agy-active@example.com")
	if err != nil {
		t.Fatalf("FindAccount: %v", err)
	}
	if err := db.SetActiveForTarget("agy", agyAcc.ID); err != nil {
		t.Fatalf("SetActiveForTarget: %v", err)
	}
	if _, err := db.UpsertProviderConnection(&db.ProviderConnection{
		ProviderID: "antigravity",
		Adapter:    "antigravity_acp",
		Label:      "Google Antigravity (agy acp)",
		Enabled:    true,
		Status:     "healthy",
	}); err != nil {
		t.Fatalf("UpsertProviderConnection antigravity: %v", err)
	}
	listRec := httptest.NewRecorder()
	handler.ServeHTTP(listRec, httptest.NewRequest(http.MethodGet, "/api/gateway/connections", nil))
	if listRec.Code != http.StatusOK || !strings.Contains(listRec.Body.String(), `"agy-active@example.com"`) {
		t.Fatalf("expected active agy email enriched on GET /api/gateway/connections, got %d %s", listRec.Code, listRec.Body.String())
	}
}
