package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/ala2524/anti/internal/apikey"
	"github.com/ala2524/anti/internal/db"
	"github.com/ala2524/anti/internal/provider"
)

const (
	DefaultHost             = "127.0.0.1"
	DefaultPort             = 20128
	maxProxyReqBytes        = 16 << 20
	defaultCodexMaxInFlight = 2
)

// ProxyStatus describes the live state of the local OpenAI-compatible proxy server.
type ProxyStatus struct {
	Running   bool   `json:"running"`
	Host      string `json:"host"`
	Port      int    `json:"port"`
	BaseURL   string `json:"base_url"`
	StartedAt string `json:"started_at,omitempty"`
}

// Manager coordinates lifecycle and HTTP serving for the controlled local OpenAI-compatible gateway.
type Manager struct {
	mu              sync.Mutex
	keyMgr          *apikey.Manager
	srv             *http.Server
	ln              net.Listener
	baseCancel      context.CancelFunc
	running         bool
	host            string
	port            int
	startedAt       time.Time
	adapterResolver func(string) (provider.Provider, error)
	semMu           sync.Mutex
	connSem         map[string]chan struct{}
	codexMaxInFly   int
	cbOnce          sync.Once
	cb              *circuitBreakerRegistry
}

// NewManager constructs a proxy Manager with default host/port settings.
func NewManager() *Manager {
	return &Manager{
		keyMgr:          apikey.NewManager(),
		host:            DefaultHost,
		port:            DefaultPort,
		adapterResolver: provider.GetAdapter,
		connSem:         map[string]chan struct{}{},
		codexMaxInFly:   defaultCodexMaxInFlight,
		cb:              newCircuitBreakerRegistry(),
	}
}

func (m *Manager) circuitBreaker() *circuitBreakerRegistry {
	if m == nil {
		return nil
	}
	m.cbOnce.Do(func() {
		if m.cb == nil {
			m.cb = newCircuitBreakerRegistry()
		}
	})
	return m.cb
}

func (m *Manager) acquireConnSlot(ctx context.Context, cand db.ProviderConnection) (func(), error) {
	if cand.ProviderID != "codex" || m.codexMaxInFly <= 0 {
		return func() {}, nil
	}
	m.semMu.Lock()
	if m.connSem == nil {
		m.connSem = map[string]chan struct{}{}
	}
	sem, ok := m.connSem[cand.ID]
	if !ok {
		sem = make(chan struct{}, m.codexMaxInFly)
		m.connSem[cand.ID] = sem
	}
	m.semMu.Unlock()

	select {
	case sem <- struct{}{}:
		var once sync.Once
		return func() {
			once.Do(func() { <-sem })
		}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

type releaseReadCloser struct {
	io.ReadCloser
	release func()
}

func (r *releaseReadCloser) Close() error {
	err := r.ReadCloser.Close()
	if r.release != nil {
		r.release()
	}
	return err
}

// Status returns the current listening state and base URL.
func (m *Manager) Status() ProxyStatus {
	m.mu.Lock()
	defer m.mu.Unlock()
	host := m.host
	if host == "" {
		host = DefaultHost
	}
	port := m.port
	if port <= 0 {
		port = DefaultPort
	}
	st := ProxyStatus{
		Running: m.running,
		Host:    host,
		Port:    port,
		BaseURL: fmt.Sprintf("http://%s:%d/v1", host, port),
	}
	if m.running && !m.startedAt.IsZero() {
		st.StartedAt = m.startedAt.UTC().Format(time.RFC3339)
	}
	return st
}

// IsLoopbackHost verifies whether host resolves to a local loopback address.
func IsLoopbackHost(host string) bool {
	h := strings.TrimSpace(strings.ToLower(host))
	if h == "" || h == "localhost" || h == "127.0.0.1" || h == "::1" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

// Start begins serving the local OpenAI-compatible API proxy on host:port.
func (m *Manager) Start(host string, port int, allowNonLoopback bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.running {
		return nil
	}
	if strings.TrimSpace(host) == "" {
		host = DefaultHost
	}
	if port <= 0 {
		port = DefaultPort
	}
	if !allowNonLoopback && !IsLoopbackHost(host) {
		return fmt.Errorf("non-loopback proxy host %q refused by default (use explicit override if intended)", host)
	}

	addr := net.JoinHostPort(host, fmt.Sprintf("%d", port))
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", addr, err)
	}
	if tcpAddr, ok := ln.Addr().(*net.TCPAddr); ok {
		port = tcpAddr.Port
	}

	baseCtx, baseCancel := context.WithCancel(context.Background())
	srv := &http.Server{
		Handler:           m.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return baseCtx },
	}
	m.ln = ln
	m.srv = srv
	m.baseCancel = baseCancel
	m.host = host
	m.port = port
	m.running = true
	m.startedAt = time.Now()

	go func() {
		err := srv.Serve(ln)
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			m.mu.Lock()
			m.running = false
			m.mu.Unlock()
		}
	}()
	return nil
}

// Stop gracefully shuts down the running local proxy server.
func (m *Manager) Stop(ctx context.Context) error {
	m.mu.Lock()
	srv := m.srv
	running := m.running
	cancel := m.baseCancel
	m.running = false
	m.srv = nil
	m.ln = nil
	m.baseCancel = nil
	m.mu.Unlock()

	if cancel != nil {
		cancel()
	}

	if !running || srv == nil {
		return nil
	}
	provider.DefaultACPPool().CloseAll()
	if ctx == nil {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
	}
	return srv.Shutdown(ctx)
}

// Handler returns the HTTP router for the local proxy (usable both standalone and in httptest).
func (m *Manager) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", m.handleHealth)
	mux.HandleFunc("/v1/models", m.handleModels)
	mux.HandleFunc("/v1/chat/completions", m.handleChatCompletions)
	mux.HandleFunc("/v1/responses", m.handleResponses)
	mux.HandleFunc("/v1/messages", m.handleAnthropicMessages)
	mux.HandleFunc("/v1/messages/count_tokens", m.handleAnthropicCountTokens)
	return withLocalCORS(mux)
}

func withLocalCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := strings.TrimSpace(r.Header.Get("Origin"))
		if origin != "" {
			if u, err := url.Parse(origin); err == nil && strings.EqualFold(u.Scheme, "http") {
				h := strings.ToLower(strings.Trim(u.Hostname(), "[]"))
				if h == "127.0.0.1" || h == "localhost" || h == "::1" {
					w.Header().Set("Access-Control-Allow-Origin", origin)
					w.Header().Set("Vary", "Origin")
					w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-API-Key, Anthropic-Version, Anthropic-Beta, X-Anti-Fast-Lane")
					w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
				}
			}
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (m *Manager) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeOpenAIError(w, http.StatusMethodNotAllowed, "method_not_allowed", "GET bekleniyor")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":             true,
		"status":         m.Status(),
		"acp_sessions":   len(provider.DefaultACPPool().ListSessions()),
		"fast_lane_hits": FastLaneHits(),
	})
}

func (m *Manager) authenticateRequest(r *http.Request) (*db.APIKeyRecord, error) {
	token := strings.TrimSpace(r.Header.Get("Authorization"))
	if token == "" {
		token = strings.TrimSpace(r.Header.Get("X-API-Key"))
	}
	return m.keyMgr.Authenticate(token)
}

func (m *Manager) handleModels(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeOpenAIError(w, http.StatusMethodNotAllowed, "method_not_allowed", "GET bekleniyor")
		return
	}
	key, err := m.authenticateRequest(r)
	if err != nil {
		writePolicyOrRouterError(w, err)
		return
	}
	conns, err := db.ListProviderConnections("")
	if err != nil {
		writeOpenAIError(w, http.StatusInternalServerError, "db_error", err.Error())
		return
	}

	seen := map[string]bool{}
	var models []provider.ModelInfo
	if combos, cErr := db.ListCombos(); cErr == nil {
		for _, combo := range combos {
			if !combo.Enabled || len(combo.Steps) == 0 {
				continue
			}
			comboAllowed := false
			for _, st := range combo.Steps {
				if (len(key.AllowedProviders) == 0 || containsStrFold(key.AllowedProviders, st.ProviderID)) &&
					apikey.ModelMatchesAllowlist(key.AllowedModels, st.ProviderID, st.Model) {
					comboAllowed = true
					break
				}
			}
			if !comboAllowed {
				continue
			}
			cid := "combo/" + combo.Name
			if !seen[cid] {
				seen[cid] = true
				models = append(models, provider.ModelInfo{
					ID:         cid,
					Object:     "model",
					Created:    combo.CreatedAt,
					OwnedBy:    "anti-combo",
					ProviderID: "combo",
				})
			}
		}
	}
	for _, c := range conns {
		if !c.Enabled {
			continue
		}
		if key.RoutingMode == "pinned" && key.PinnedConnectionID != "" && c.ID != key.PinnedConnectionID {
			continue
		}
		if len(key.AllowedConnections) > 0 && !containsStrFold(key.AllowedConnections, c.ID) {
			continue
		}
		if len(key.AllowedProviders) > 0 && !containsStrFold(key.AllowedProviders, c.ProviderID) {
			continue
		}
		list := c.Models
		if len(list) == 0 {
			if p, ok := provider.GetPreset(c.ProviderID); ok {
				list = p.DefaultModels
			}
		}
		for _, mid := range list {
			if !apikey.ModelMatchesAllowlist(key.AllowedModels, c.ProviderID, mid) {
				continue
			}
			prefixed := c.ProviderID + "/" + mid
			if !seen[prefixed] {
				seen[prefixed] = true
				models = append(models, provider.ModelInfo{
					ID:         prefixed,
					Object:     "model",
					Created:    c.CreatedAt,
					OwnedBy:    c.ProviderID,
					ProviderID: c.ProviderID,
				})
			}
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"object": "list",
		"data":   models,
	})
}

func (m *Manager) handleChatCompletions(w http.ResponseWriter, r *http.Request) {
	m.handleInference(w, r, "chat_completions", "/v1/chat/completions")
}

func (m *Manager) handleResponses(w http.ResponseWriter, r *http.Request) {
	m.handleInference(w, r, "responses", "/v1/responses")
}

func (m *Manager) handleInference(w http.ResponseWriter, r *http.Request, kind, endpoint string) {
	isAnthropic := kind == "anthropic_messages"
	writeErr := func(status int, code, msg string) {
		if isAnthropic {
			writeAnthropicError(w, status, code, msg)
		} else {
			writeOpenAIError(w, status, code, msg)
		}
	}
	writePolicyErr := func(err error) {
		if isAnthropic {
			writeAnthropicPolicyOrRouterError(w, err)
		} else {
			writePolicyOrRouterError(w, err)
		}
	}

	if r.Method != http.MethodPost {
		writeErr(http.StatusMethodNotAllowed, "method_not_allowed", "POST bekleniyor")
		return
	}
	started := time.Now()
	key, err := m.authenticateRequest(r)
	if err != nil {
		writePolicyErr(err)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxProxyReqBytes)
	rawBody, err := io.ReadAll(r.Body)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeErr(http.StatusRequestEntityTooLarge, "request_too_large", "istek gövdesi boyut sınırını aşıyor")
			return
		}
		writeErr(http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	var reqMeta struct {
		Model  string `json:"model"`
		Stream bool   `json:"stream"`
	}
	upstreamBody := rawBody
	if isAnthropic {
		translated, model, stream, tErr := translateAnthropicToOpenAIChat(rawBody)
		if tErr != nil {
			writeErr(http.StatusBadRequest, "invalid_request_error", tErr.Error())
			return
		}
		upstreamBody = translated
		reqMeta.Model = model
		reqMeta.Stream = stream
	} else {
		if err := json.Unmarshal(rawBody, &reqMeta); err != nil {
			writeErr(http.StatusBadRequest, "invalid_json", err.Error())
			return
		}
	}

	conns, err := db.ListProviderConnections("")
	if err != nil {
		writeErr(http.StatusInternalServerError, "db_error", err.Error())
		return
	}

	type executionAttempt struct {
		cand           db.ProviderConnection
		targetModel    string
		fastLaneReason string
	}

	var attempts []executionAttempt
	allowFailover := strings.ToLower(strings.TrimSpace(key.RoutingMode)) != "pinned" || strings.TrimSpace(key.PinnedWorkspaceID) == ""
	didAntigravitySwitch := false
	switchedAccountEmail := ""

	if combo := findMatchingCombo(reqMeta.Model); combo != nil {
		// Enforce key RPM / daily request limits once per incoming combo request.
		if err := m.keyMgr.AuthorizeRequest(key, "", ""); err != nil {
			_ = db.RecordProxyUsage(&db.ProxyUsageLog{
				APIKeyID:   key.ID,
				ProviderID: "combo",
				Model:      reqMeta.Model,
				Endpoint:   endpoint,
				StatusCode: policyStatusCode(err),
				LatencyMS:  time.Since(started).Milliseconds(),
				ErrorCode:  policyErrorCode(err),
			})
			writePolicyErr(err)
			return
		}
		allowFailover = true
		var skipReasons []string
		orderedSteps := combo.Steps
		if strings.EqualFold(strings.TrimSpace(combo.Strategy), "smart_orchestrate") {
			orderedSteps = OrderComboStepsForSmartOrchestration(combo.Steps, upstreamBody, conns, key)
		}
		for _, step := range orderedSteps {
			if len(key.AllowedProviders) > 0 && !containsStrFold(key.AllowedProviders, step.ProviderID) {
				skipReasons = append(skipReasons, step.ProviderID+"/"+step.Model+": sağlayıcı izni yok")
				continue
			}
			if len(key.AllowedModels) > 0 && !apikey.ModelMatchesAllowlist(key.AllowedModels, step.ProviderID, step.Model) {
				skipReasons = append(skipReasons, step.ProviderID+"/"+step.Model+": model izni yok")
				continue
			}
			stepKey := *key
			if strings.EqualFold(stepKey.RoutingMode, "pinned") && strings.TrimSpace(stepKey.PinnedConnectionID) != "" {
				// Preserve pinned connection/workspace restrictions for pinned keys.
			} else if strings.EqualFold(stepKey.RoutingMode, "pinned") || stepKey.RoutingMode == "" {
				stepKey.RoutingMode = "sticky_drain"
				stepKey.PinnedConnectionID = ""
				stepKey.PinnedWorkspaceID = ""
			}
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
				skipReasons = append(skipReasons, step.ProviderID+"/"+step.Model+": bağlantı yok")
				continue
			}
			stepCands, sErr := selectCandidatesNoRecord(&stepKey, step.ProviderID, step.Model, stepConns)
			if sErr != nil && strings.EqualFold(step.ProviderID, "antigravity") && AntigravityAutoSwitchEnabled() && !didAntigravitySwitch {
				if acc, swErr := TryAutoSwitchAntigravityAccount(stepConns[0].ID, step.Model, EffectiveMinQuotaPct(&stepKey, step.ProviderID)); swErr == nil && acc != nil {
					didAntigravitySwitch = true
					switchedAccountEmail = acc.Email
					if refreshedConns, rErr := db.ListProviderConnections(""); rErr == nil {
						conns = refreshedConns
						stepConns = stepConns[:0]
						for _, c := range conns {
							if !strings.EqualFold(c.ProviderID, step.ProviderID) {
								continue
							}
							if step.ConnectionID != "" && c.ID != step.ConnectionID {
								continue
							}
							stepConns = append(stepConns, c)
						}
					}
					stepCands, sErr = selectCandidatesNoRecord(&stepKey, step.ProviderID, step.Model, stepConns)
				}
			}
			if sErr != nil {
				skipReasons = append(skipReasons, step.ProviderID+"/"+step.Model+": "+sErr.Error())
				continue
			}
			for _, sc := range stepCands {
				attempts = append(attempts, executionAttempt{
					cand:        sc,
					targetModel: step.Model,
				})
			}
		}
		if len(attempts) == 0 {
			msg := "combo için uygun etkin sağlayıcı bulunamadı"
			if len(skipReasons) > 0 {
				msg = strings.Join(skipReasons, "; ")
			}
			rErr := &RouterError{StatusCode: http.StatusServiceUnavailable, Code: "no_eligible_connection", Message: msg}
			_ = db.RecordProxyUsage(&db.ProxyUsageLog{
				APIKeyID:   key.ID,
				ProviderID: "combo",
				Model:      reqMeta.Model,
				Endpoint:   endpoint,
				StatusCode: http.StatusServiceUnavailable,
				LatencyMS:  time.Since(started).Milliseconds(),
				ErrorCode:  rErr.Code,
			})
			writePolicyErr(rErr)
			m.keyMgr.ReleaseDailySlot(key.ID)
			return
		}
	} else {
		reqProvider, bareModel := ResolveTargetModel(key, reqMeta.Model, conns)
		if err := m.keyMgr.AuthorizeRequest(key, reqProvider, reqMeta.Model); err != nil {
			_ = db.RecordProxyUsage(&db.ProxyUsageLog{
				APIKeyID:   key.ID,
				ProviderID: reqProvider,
				Model:      reqMeta.Model,
				Endpoint:   endpoint,
				StatusCode: policyStatusCode(err),
				LatencyMS:  time.Since(started).Milliseconds(),
				ErrorCode:  policyErrorCode(err),
			})
			writePolicyErr(err)
			return
		}

		candidates, err := SelectCandidates(key, reqProvider, bareModel, conns)
		if err != nil && strings.EqualFold(reqProvider, "antigravity") && AntigravityAutoSwitchEnabled() && !didAntigravitySwitch {
			agConnID := ""
			for _, c := range conns {
				if strings.EqualFold(c.ProviderID, "antigravity") {
					agConnID = c.ID
					if c.Enabled {
						break
					}
				}
			}
			if agConnID != "" {
				if acc, swErr := TryAutoSwitchAntigravityAccount(agConnID, bareModel, EffectiveMinQuotaPct(key, reqProvider)); swErr == nil && acc != nil {
					didAntigravitySwitch = true
					switchedAccountEmail = acc.Email
					if refreshedConns, rErr := db.ListProviderConnections(""); rErr == nil {
						conns = refreshedConns
					}
					candidates, err = SelectCandidates(key, reqProvider, bareModel, conns)
				}
			}
		}
		if err != nil {
			_ = db.RecordProxyUsage(&db.ProxyUsageLog{
				APIKeyID:   key.ID,
				ProviderID: reqProvider,
				Model:      reqMeta.Model,
				Endpoint:   endpoint,
				StatusCode: policyStatusCode(err),
				LatencyMS:  time.Since(started).Milliseconds(),
				ErrorCode:  policyErrorCode(err),
			})
			writePolicyErr(err)
			m.keyMgr.ReleaseDailySlot(key.ID)
			return
		}
		fastLaneReason := ""
		if FastLaneEnabled(r.Header.Get("X-Anti-Fast-Lane")) {
			if matched, reason := DetectFastLaneTask(upstreamBody); matched {
				fastLaneReason = reason
			}
		}
		for _, cand := range candidates {
			effModel := EffectiveModelForConnection(key, reqProvider, bareModel, cand)
			appliedFastReason := ""
			if fastLaneReason != "" {
				if fastModel, redirected := SelectFastLaneModel(cand.ProviderID, effModel, cand.Models); redirected &&
					apikey.ModelMatchesAllowlist(key.AllowedModels, cand.ProviderID, fastModel) {
					effModel = fastModel
					appliedFastReason = fastLaneReason
				}
			}
			attempts = append(attempts, executionAttempt{
				cand:           cand,
				targetModel:    effModel,
				fastLaneReason: appliedFastReason,
			})
		}
	}

	const maxFailoverAttempts = 3
	var lastErr error
	revokedConns := map[string]bool{}
	failedAttempts := 0

	for idx := 0; idx < len(attempts); idx++ {
		attempt := attempts[idx]
		cand := attempt.cand
		if revokedConns[cand.ID] {
			continue
		}
		if !m.circuitBreaker().Allow(cand.ID, cand.WorkspaceID) {
			lastErr = &RouterError{
				StatusCode: http.StatusServiceUnavailable,
				Code:       "circuit_open",
				Message:    fmt.Sprintf("%s devre kesici açık (geçici 5xx koruması)", cand.Label),
			}
			continue
		}
		targetModel := attempt.targetModel
		adapter, aErr := m.resolveAdapter(cand.Adapter)
		if aErr != nil {
			lastErr = aErr
			continue
		}
		releaseSlot, slotErr := m.acquireConnSlot(r.Context(), cand)
		if slotErr != nil {
			lastErr = slotErr
			break
		}
		attemptStarted := time.Now()
		var out *provider.StreamOrJSON
		if kind == "responses" {
			out, err = adapter.ExecuteResponses(r.Context(), &cand, upstreamBody, targetModel, reqMeta.Stream)
		} else {
			out, err = adapter.ExecuteChat(r.Context(), &cand, upstreamBody, targetModel, reqMeta.Stream)
		}
		if err == nil && out != nil {
			m.circuitBreaker().RecordSuccess(cand.ID, cand.WorkspaceID)
			if out.IsStream && out.Body != nil {
				out.Body = &releaseReadCloser{ReadCloser: out.Body, release: releaseSlot}
			} else {
				releaseSlot()
			}
			_ = db.TouchConnectionUsed(cand.ID)
			_ = db.TouchAPIKeyUsed(key.ID)
			if strings.EqualFold(strings.TrimSpace(key.RoutingMode), "sticky_drain") || strings.HasPrefix(strings.ToLower(strings.TrimSpace(reqMeta.Model)), "combo/") {
				RecordStickyChoice(key.ID, cand.ProviderID, cand.ID, cand.WorkspaceID)
			}
			if out.ObservedQuota != nil {
				if cand.ProviderID == "codex" && strings.TrimSpace(cand.WorkspaceID) != "" {
					_ = db.UpdateWorkspaceQuota(cand.ID, cand.WorkspaceID, out.ObservedQuota, cand.PlanType)
				} else {
					_ = db.UpdateConnectionQuota(cand.ID, out.ObservedQuota, cand.PlanType)
				}
			}
			if attempt.fastLaneReason != "" {
				fastLaneHitCount.Add(1)
				w.Header().Set("X-Anti-Fast-Lane", attempt.fastLaneReason)
			}
			w.Header().Set("X-Anti-Provider", cand.ProviderID)
			w.Header().Set("X-Anti-Model", targetModel)
			if strings.TrimSpace(cand.WorkspaceID) != "" {
				w.Header().Set("X-Anti-Workspace", cand.WorkspaceID)
			}
			if switchedAccountEmail != "" {
				w.Header().Set("X-Anti-Account-Switched", switchedAccountEmail)
			}
			var streamUsage *provider.TokenUsage
			if isAnthropic {
				streamUsage = writeAnthropicStreamOrJSON(w, out, reqMeta.Model)
			} else {
				streamUsage = writeStreamOrJSON(w, out)
			}
			var pTok, cTok int
			if out.Usage != nil {
				pTok = out.Usage.PromptTokens
				cTok = out.Usage.CompletionTokens
			}
			if streamUsage != nil && (streamUsage.PromptTokens > 0 || streamUsage.CompletionTokens > 0) {
				pTok = streamUsage.PromptTokens
				cTok = streamUsage.CompletionTokens
			}
			_ = db.RecordProxyUsage(&db.ProxyUsageLog{
				APIKeyID:         key.ID,
				ConnectionID:     cand.ID,
				ProviderID:       cand.ProviderID,
				WorkspaceID:      cand.WorkspaceID,
				Model:            targetModel,
				Endpoint:         endpoint,
				StatusCode:       out.StatusCode,
				PromptTokens:     pTok,
				CompletionTokens: cTok,
				LatencyMS:        time.Since(started).Milliseconds(),
			})
			m.keyMgr.ReleaseDailySlot(key.ID)
			return
		}
		releaseSlot()

		lastErr = err
		failedAttempts++
		status := http.StatusBadGateway
		errCode := "upstream_error"
		retryableFailover := true
		if upErr, ok := err.(*provider.UpstreamError); ok {
			status = upErr.StatusCode
			errCode = upErr.Code
			if upErr.AuthRevoked {
				revokedConns[cand.ID] = true
				_ = db.SetConnectionStatus(cand.ID, "reauth_required", upErr.Message)
			} else if upErr.ShouldCooldown() {
				nowUnix := time.Now().Unix()
				until := time.Now().Add(upErr.CooldownDuration()).Unix()
				m.circuitBreaker().RecordCooldownSet(cand.ID, cand.WorkspaceID, nowUnix)
				if cand.ProviderID == "codex" && strings.TrimSpace(cand.WorkspaceID) != "" {
					_ = db.SetWorkspaceCooldown(cand.ID, cand.WorkspaceID, until, upErr.Message)
				} else {
					_ = db.SetConnectionCooldown(cand.ID, until, upErr.Message)
				}
			}
			if status == http.StatusBadRequest || status == http.StatusUnprocessableEntity {
				retryableFailover = false
			}
			if status >= 500 {
				m.circuitBreaker().RecordFailure(cand.ID, cand.WorkspaceID)
			}
		} else {
			m.circuitBreaker().RecordFailure(cand.ID, cand.WorkspaceID)
		}
		_ = attemptStarted
		_ = db.RecordProxyUsage(&db.ProxyUsageLog{
			APIKeyID:     key.ID,
			ConnectionID: cand.ID,
			ProviderID:   cand.ProviderID,
			WorkspaceID:  cand.WorkspaceID,
			Model:        targetModel,
			Endpoint:     endpoint,
			StatusCode:   status,
			LatencyMS:    time.Since(started).Milliseconds(),
			ErrorCode:    errCode,
		})

		if strings.EqualFold(cand.ProviderID, "antigravity") &&
			status == http.StatusTooManyRequests &&
			AntigravityAutoSwitchEnabled() &&
			!didAntigravitySwitch {
			if acc, swErr := TryAutoSwitchAntigravityAccount(cand.ID, targetModel, EffectiveMinQuotaPct(key, cand.ProviderID)); swErr == nil && acc != nil {
				didAntigravitySwitch = true
				switchedAccountEmail = acc.Email
				retried := cand
				retried.CooldownUntil = 0
				if acc.Quota != nil {
					retried.Quota = acc.Quota
				}
				retryAttempt := executionAttempt{
					cand:           retried,
					targetModel:    targetModel,
					fastLaneReason: attempt.fastLaneReason,
				}
				attempts = append(attempts, executionAttempt{})
				copy(attempts[idx+2:], attempts[idx+1:])
				attempts[idx+1] = retryAttempt
				continue
			}
		}

		if !allowFailover || !retryableFailover || failedAttempts >= maxFailoverAttempts || idx == len(attempts)-1 {
			break
		}
	}
	m.keyMgr.ReleaseDailySlot(key.ID)

	if isAnthropic {
		writeAnthropicPolicyOrRouterError(w, lastErr)
	} else {
		writeUpstreamOrGenericError(w, lastErr)
	}
}

func findMatchingCombo(rawModel string) *db.ComboRecord {
	m := strings.TrimSpace(rawModel)
	if m == "" {
		return nil
	}
	rec, err := db.GetComboByIDOrName(m)
	if err != nil || rec == nil || !rec.Enabled || len(rec.Steps) == 0 {
		return nil
	}
	return rec
}

func (m *Manager) resolveAdapter(id string) (provider.Provider, error) {
	if m != nil && m.adapterResolver != nil {
		return m.adapterResolver(id)
	}
	return provider.GetAdapter(id)
}

func writeStreamOrJSON(w http.ResponseWriter, out *provider.StreamOrJSON) *provider.TokenUsage {
	if out.IsStream && out.Body != nil {
		defer out.Body.Close()
		w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("X-Accel-Buffering", "no")
		w.WriteHeader(out.StatusCode)
		flusher, _ := w.(http.Flusher)
		buf := make([]byte, 4096)
		var lineBuf []byte
		const maxSSELineBuf = 1 << 20
		var observed *provider.TokenUsage
		for {
			n, err := out.Body.Read(buf)
			if n > 0 {
				chunk := buf[:n]
				if _, wErr := w.Write(chunk); wErr != nil {
					break
				}
				if flusher != nil {
					flusher.Flush()
				}
				lineBuf = append(lineBuf, chunk...)
				for {
					nl := bytes.IndexByte(lineBuf, '\n')
					if nl < 0 {
						break
					}
					line := strings.TrimSpace(string(lineBuf[:nl]))
					lineBuf = append(lineBuf[:0], lineBuf[nl+1:]...)
					if u := extractSSELineUsage(line); u != nil {
						observed = u
					}
				}
				if len(lineBuf) > maxSSELineBuf {
					lineBuf = lineBuf[:0]
				}
			}
			if err != nil {
				break
			}
		}
		if rem := strings.TrimSpace(string(lineBuf)); rem != "" {
			if u := extractSSELineUsage(rem); u != nil {
				observed = u
			}
		}
		return observed
	}
	ct := out.ContentType
	if ct == "" {
		ct = "application/json"
	}
	w.Header().Set("Content-Type", ct)
	w.WriteHeader(out.StatusCode)
	_, _ = w.Write(out.JSONBody)
	return out.Usage
}

func extractSSELineUsage(line string) *provider.TokenUsage {
	if !strings.HasPrefix(line, "data:") || !strings.Contains(line, `"usage"`) {
		return nil
	}
	raw := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
	if raw == "" || raw == "[DONE]" {
		return nil
	}
	var payload struct {
		Usage *struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
			InputTokens      int `json:"input_tokens"`
			OutputTokens     int `json:"output_tokens"`
			TotalTokens      int `json:"total_tokens"`
		} `json:"usage"`
		Response *struct {
			Usage *struct {
				PromptTokens     int `json:"prompt_tokens"`
				CompletionTokens int `json:"completion_tokens"`
				InputTokens      int `json:"input_tokens"`
				OutputTokens     int `json:"output_tokens"`
				TotalTokens      int `json:"total_tokens"`
			} `json:"usage"`
		} `json:"response"`
	}
	if json.Unmarshal([]byte(raw), &payload) != nil {
		return nil
	}
	u := payload.Usage
	if u == nil && payload.Response != nil {
		u = payload.Response.Usage
	}
	if u == nil {
		return nil
	}
	inTok := u.PromptTokens
	if inTok == 0 {
		inTok = u.InputTokens
	}
	outTok := u.CompletionTokens
	if outTok == 0 {
		outTok = u.OutputTokens
	}
	if inTok == 0 && outTok == 0 {
		return nil
	}
	tot := u.TotalTokens
	if tot == 0 {
		tot = inTok + outTok
	}
	return &provider.TokenUsage{
		PromptTokens:     inTok,
		CompletionTokens: outTok,
		TotalTokens:      tot,
	}
}

func writePolicyOrRouterError(w http.ResponseWriter, err error) {
	if pe, ok := err.(*apikey.PolicyError); ok {
		if pe.RetryAfter > 0 {
			w.Header().Set("Retry-After", fmt.Sprintf("%d", int(pe.RetryAfter.Seconds())+1))
		}
		writeOpenAIError(w, pe.StatusCode, pe.Code, pe.Message)
		return
	}
	if re, ok := err.(*RouterError); ok {
		writeOpenAIError(w, re.StatusCode, re.Code, re.Message)
		return
	}
	writeOpenAIError(w, http.StatusInternalServerError, "internal_error", err.Error())
}

func writeUpstreamOrGenericError(w http.ResponseWriter, err error) {
	if upErr, ok := err.(*provider.UpstreamError); ok {
		if upErr.RetryAfter > 0 {
			w.Header().Set("Retry-After", fmt.Sprintf("%d", int(upErr.RetryAfter.Seconds())+1))
		}
		writeOpenAIError(w, upErr.StatusCode, upErr.Code, upErr.Message)
		return
	}
	msg := "upstream error"
	if err != nil {
		msg = err.Error()
	}
	writeOpenAIError(w, http.StatusBadGateway, "upstream_error", msg)
}

func policyStatusCode(err error) int {
	if pe, ok := err.(*apikey.PolicyError); ok {
		return pe.StatusCode
	}
	if re, ok := err.(*RouterError); ok {
		return re.StatusCode
	}
	if ue, ok := err.(*provider.UpstreamError); ok && ue.StatusCode > 0 {
		return ue.StatusCode
	}
	return http.StatusInternalServerError
}

func policyErrorCode(err error) string {
	if pe, ok := err.(*apikey.PolicyError); ok {
		return pe.Code
	}
	if re, ok := err.(*RouterError); ok {
		return re.Code
	}
	return "internal_error"
}

func writeOpenAIError(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]any{
		"error": map[string]any{
			"message": msg,
			"type":    "gateway_error",
			"code":    code,
		},
	})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
