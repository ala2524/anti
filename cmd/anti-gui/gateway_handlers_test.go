package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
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
	startBody := []byte(`{"host":"127.0.0.1","port":0}`)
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
}
