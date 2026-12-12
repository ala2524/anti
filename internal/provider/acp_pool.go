package provider

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ala2524/anti/internal/process"
)

const (
	defaultACPIdleTTL    = 10 * time.Minute
	defaultACPMaxPool    = 8
	acpInitTimeout       = 15 * time.Second
	acpMaxLineBytes      = 16 * 1024 * 1024
	acpStderrRingBytes   = 16 * 1024
	acpGracefulWaitLimit = 1500 * time.Millisecond
)

// ACPInvalidModelError indicates the ACP server rejected or did not honor the requested model.
type ACPInvalidModelError struct {
	Requested string
	Actual    string
	Message   string
}

func (e *ACPInvalidModelError) Error() string {
	if e.Actual != "" && e.Actual != e.Requested {
		return fmt.Sprintf("ACP model doğrulama hatası: istenen %q yerine %q aktif", e.Requested, e.Actual)
	}
	if e.Message != "" {
		return fmt.Sprintf("ACP geçersiz model %q: %s", e.Requested, e.Message)
	}
	return fmt.Sprintf("ACP geçersiz model: %q", e.Requested)
}

// ACPSessionSnapshot describes a live agy acp session for monitoring in CLI and GUI.
type ACPSessionSnapshot struct {
	ID          string `json:"id"`
	Model       string `json:"model"`
	ActiveModel string `json:"active_model,omitempty"`
	CreatedAt   string `json:"created_at"`
	LastUsedAt  string `json:"last_used_at"`
	TurnCount   int    `json:"turn_count"`
	InFlight    bool   `json:"in_flight"`
}

type acpProc interface {
	Stdin() io.WriteCloser
	Stdout() io.ReadCloser
	Close() error
}

// acpStderrProc is an optional extension allowing error diagnostics to inspect stderr tail.
type acpStderrProc interface {
	StderrTail() string
}

type boundedRingBuffer struct {
	mu   sync.Mutex
	max  int
	data []byte
}

func newBoundedRingBuffer(max int) *boundedRingBuffer {
	if max <= 0 {
		max = acpStderrRingBytes
	}
	return &boundedRingBuffer{max: max}
}

func (b *boundedRingBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(p) >= b.max {
		b.data = append(b.data[:0], p[len(p)-b.max:]...)
		return len(p), nil
	}
	if len(b.data)+len(p) > b.max {
		overflow := len(b.data) + len(p) - b.max
		copy(b.data, b.data[overflow:])
		b.data = b.data[:len(b.data)-overflow]
	}
	b.data = append(b.data, p...)
	return len(p), nil
}

func (b *boundedRingBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return strings.TrimSpace(string(b.data))
}

type execACPProc struct {
	cmd       *exec.Cmd
	stdin     io.WriteCloser
	stdout    io.ReadCloser
	stderr    *boundedRingBuffer
	dir       string
	waitDone  chan struct{}
	closeOnce sync.Once
}

func (p *execACPProc) Stdin() io.WriteCloser { return p.stdin }
func (p *execACPProc) Stdout() io.ReadCloser { return p.stdout }
func (p *execACPProc) StderrTail() string {
	if p.stderr == nil {
		return ""
	}
	return p.stderr.String()
}

func (p *execACPProc) Close() error {
	p.closeOnce.Do(func() {
		if p.stdin != nil {
			_ = p.stdin.Close()
		}
		if p.cmd != nil && p.cmd.Process != nil {
			if p.waitDone != nil {
				select {
				case <-p.waitDone:
				case <-time.After(acpGracefulWaitLimit):
					terminateACPProcess(p.cmd)
					select {
					case <-p.waitDone:
					case <-time.After(500 * time.Millisecond):
					}
				}
			} else {
				terminateACPProcess(p.cmd)
			}
		}
		if p.dir != "" {
			_ = os.RemoveAll(p.dir)
		}
	})
	return nil
}

// acpSpawnFunc allows tests to inject an in-memory mock ACP process without spawning agy.exe.
var acpSpawnFunc = defaultSpawnACP

func defaultSpawnACP(_ context.Context) (acpProc, string, error) {
	bin := process.FindAgyExecutable()
	if bin == "" {
		return nil, "", fmt.Errorf("agy CLI bulunamadı (Antigravity CLI kurulu ve PATH içinde olmalı)")
	}
	scratchDir, err := os.MkdirTemp("", "anti-acp-*")
	if err != nil {
		return nil, "", fmt.Errorf("create ACP scratch dir: %w", err)
	}
	cmd := exec.Command(bin, "acp", "--stdio", "--disable-telemetry", "--include-default-customizations=false")
	cmd.Dir = scratchDir
	configureACPProcessAttr(cmd)

	stdin, err := cmd.StdinPipe()
	if err != nil {
		_ = os.RemoveAll(scratchDir)
		return nil, "", err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = os.RemoveAll(scratchDir)
		return nil, "", err
	}
	stderrBuf := newBoundedRingBuffer(acpStderrRingBytes)
	cmd.Stderr = stderrBuf
	if err := cmd.Start(); err != nil {
		_ = os.RemoveAll(scratchDir)
		return nil, "", fmt.Errorf("start agy acp: %w", err)
	}
	attachACPProcessTree(cmd)

	waitDone := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(waitDone)
	}()

	return &execACPProc{
		cmd:      cmd,
		stdin:    stdin,
		stdout:   stdout,
		stderr:   stderrBuf,
		dir:      scratchDir,
		waitDone: waitDone,
	}, scratchDir, nil
}

type acpSession struct {
	id         string
	key        string
	model      string
	sessionID  string
	scratchDir string
	createdAt  time.Time

	lastUsedAtUnix atomic.Int64
	turnCount      atomic.Int64
	inFlightFlag   atomic.Bool
	closedFlag     atomic.Bool
	nextID         atomic.Int64

	metaMu          sync.Mutex
	activeModel     string
	availableModels []string
	lastMsgCount    int
	lastMsgDigest   string

	ioMu   sync.Mutex
	proc   acpProc
	reader *bufio.Reader
}

type jsonRPCReq struct {
	JSONRPC string `json:"jsonrpc"`
	ID      int64  `json:"id"`
	Method  string `json:"method"`
	Params  any    `json:"params,omitempty"`
}

type jsonRPCMsg struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

func (m jsonRPCMsg) hasID() bool {
	s := strings.TrimSpace(string(m.ID))
	return s != "" && s != "null"
}

func (m jsonRPCMsg) intID() (int64, bool) {
	if !m.hasID() {
		return 0, false
	}
	var id int64
	if err := json.Unmarshal(m.ID, &id); err != nil {
		return 0, false
	}
	return id, true
}

type jsonRPCError struct {
	Method  string
	Code    int
	Message string
}

func (e *jsonRPCError) Error() string {
	return fmt.Sprintf("ACP %s error (%d): %s", e.Method, e.Code, e.Message)
}

func (s *acpSession) touchUsed(now time.Time) {
	s.lastUsedAtUnix.Store(now.UnixNano())
}

func (s *acpSession) lastUsedAt() time.Time {
	ns := s.lastUsedAtUnix.Load()
	if ns <= 0 {
		return s.createdAt
	}
	return time.Unix(0, ns)
}

func (s *acpSession) stderrSuffix() string {
	if sp, ok := s.proc.(acpStderrProc); ok {
		if tail := sp.StderrTail(); tail != "" {
			if len(tail) > 512 {
				tail = tail[len(tail)-512:]
			}
			return " (stderr: " + tail + ")"
		}
	}
	return ""
}

func (s *acpSession) readLineLocked() (string, error) {
	if s.reader == nil {
		return "", io.EOF
	}
	var buf []byte
	for {
		frag, err := s.reader.ReadSlice('\n')
		if len(buf)+len(frag) > acpMaxLineBytes {
			return "", fmt.Errorf("ACP response line exceeded %d bytes", acpMaxLineBytes)
		}
		buf = append(buf, frag...)
		if err == nil {
			return strings.TrimSpace(string(buf)), nil
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		if errors.Is(err, io.EOF) {
			trimmed := strings.TrimSpace(string(buf))
			if trimmed != "" {
				return trimmed, nil
			}
			return "", io.EOF
		}
		return "", fmt.Errorf("ACP read error: %w%s", err, s.stderrSuffix())
	}
}

func (s *acpSession) sendRawLocked(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	b = append(b, '\n')
	_, err = s.proc.Stdin().Write(b)
	return err
}

func (s *acpSession) sendLocked(method string, params any) (int64, error) {
	id := s.nextID.Add(1)
	if err := s.sendRawLocked(jsonRPCReq{
		JSONRPC: "2.0",
		ID:      id,
		Method:  method,
		Params:  params,
	}); err != nil {
		return 0, err
	}
	return id, nil
}

func (s *acpSession) handleServerRequestLocked(msg jsonRPCMsg) bool {
	if !msg.hasID() || strings.TrimSpace(msg.Method) == "" {
		return false
	}
	if msg.Method == "session/request_permission" {
		_ = s.sendRawLocked(map[string]any{
			"jsonrpc": "2.0",
			"id":      msg.ID,
			"result": map[string]any{
				"outcome": map[string]any{"outcome": "cancelled"},
			},
		})
		return true
	}
	_ = s.sendRawLocked(map[string]any{
		"jsonrpc": "2.0",
		"id":      msg.ID,
		"error": map[string]any{
			"code":    -32601,
			"message": "method not supported in gateway inference mode",
		},
	})
	return true
}

func (s *acpSession) callLocked(method string, params any) (json.RawMessage, error) {
	id, err := s.sendLocked(method, params)
	if err != nil {
		return nil, err
	}
	for {
		line, err := s.readLineLocked()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil, fmt.Errorf("ACP %s unexpected EOF%s", method, s.stderrSuffix())
			}
			return nil, err
		}
		if line == "" {
			continue
		}
		var msg jsonRPCMsg
		if err := json.Unmarshal([]byte(line), &msg); err != nil {
			continue
		}
		if s.handleServerRequestLocked(msg) {
			continue
		}
		if respID, ok := msg.intID(); ok && respID == id {
			if msg.Error != nil {
				return nil, &jsonRPCError{Method: method, Code: msg.Error.Code, Message: msg.Error.Message}
			}
			return msg.Result, nil
		}
	}
}

type acpConfigOption struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	CurrentValue string `json:"currentValue"`
	Options      []struct {
		Value string `json:"value"`
		Name  string `json:"name"`
	} `json:"options"`
}

type acpSessionNewResult struct {
	SessionID string `json:"sessionId"`
	Models    *struct {
		CurrentModelID  string `json:"currentModelId"`
		AvailableModels []struct {
			ModelID string `json:"modelId"`
			Name    string `json:"name"`
		} `json:"availableModels"`
	} `json:"models"`
	ConfigOptions []acpConfigOption `json:"configOptions"`
}

func extractModelConfigOption(opts []acpConfigOption) (hasModelOpt bool, currentVal string, choices []string) {
	for _, opt := range opts {
		if strings.EqualFold(strings.TrimSpace(opt.ID), "model") {
			hasModelOpt = true
			currentVal = strings.TrimSpace(opt.CurrentValue)
			for _, ch := range opt.Options {
				if v := strings.TrimSpace(ch.Value); v != "" {
					choices = append(choices, v)
				}
			}
			return
		}
	}
	return false, "", nil
}

func resolveRequestedACPModel(requested string, available []string) string {
	req := strings.TrimSpace(requested)
	if req == "" || len(available) == 0 {
		return req
	}
	for _, avail := range available {
		if strings.EqualFold(avail, req) {
			return avail
		}
	}
	// Support un-tiered aliases (e.g. "gemini-4-neon" -> "gemini-4-neon-medium" / "-high")
	// only when the exact base name isn't present in availableModels.
	lowerReq := strings.ToLower(req)
	for _, suffix := range []string{"-medium", "-high", "-low", "-xhigh"} {
		candidate := lowerReq + suffix
		for _, avail := range available {
			if strings.EqualFold(avail, candidate) {
				return avail
			}
		}
	}
	return req
}

func (s *acpSession) initializeLocked(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			if s.proc != nil {
				_ = s.proc.Close()
			}
		case <-done:
		}
	}()

	if _, err := s.callLocked("initialize", map[string]any{
		"protocolVersion":    1,
		"clientCapabilities": map[string]any{},
		"clientInfo": map[string]any{
			"name":    "anti-gateway",
			"version": "1.0.0",
		},
	}); err != nil {
		return err
	}
	res, err := s.callLocked("session/new", map[string]any{
		"cwd":        s.scratchDir,
		"mcpServers": []any{},
	})
	if err != nil {
		return err
	}
	var parsed acpSessionNewResult
	if err := json.Unmarshal(res, &parsed); err != nil || strings.TrimSpace(parsed.SessionID) == "" {
		return fmt.Errorf("ACP session/new missing sessionId")
	}
	s.sessionID = parsed.SessionID

	var available []string
	seen := map[string]bool{}
	addAvail := func(id string) {
		id = strings.TrimSpace(id)
		if id != "" && !seen[id] {
			seen[id] = true
			available = append(available, id)
		}
	}
	hasModelConfig, currentModel, optChoices := extractModelConfigOption(parsed.ConfigOptions)
	for _, ch := range optChoices {
		addAvail(ch)
	}
	if parsed.Models != nil {
		if currentModel == "" {
			currentModel = strings.TrimSpace(parsed.Models.CurrentModelID)
		}
		for _, m := range parsed.Models.AvailableModels {
			addAvail(m.ModelID)
		}
	}

	s.metaMu.Lock()
	s.availableModels = available
	s.activeModel = currentModel
	s.metaMu.Unlock()

	if s.model == "" {
		return nil
	}

	targetModel := resolveRequestedACPModel(s.model, available)
	if len(available) > 0 {
		found := false
		for _, m := range available {
			if strings.EqualFold(m, targetModel) {
				found = true
				break
			}
		}
		if !found {
			return &ACPInvalidModelError{
				Requested: s.model,
				Message:   fmt.Sprintf("desteklenen modeller: %s", strings.Join(available, ", ")),
			}
		}
	}

	setViaConfigOption := func() (string, error) {
		optRes, optErr := s.callLocked("session/set_config_option", map[string]any{
			"sessionId": s.sessionID,
			"configId":  "model",
			"value":     targetModel,
		})
		if optErr != nil {
			return "", optErr
		}
		var updated struct {
			ConfigOptions []acpConfigOption `json:"configOptions"`
		}
		if json.Unmarshal(optRes, &updated) == nil {
			if _, val, _ := extractModelConfigOption(updated.ConfigOptions); val != "" {
				return val, nil
			}
		}
		return targetModel, nil
	}

	var activeAfterSet string
	if hasModelConfig {
		val, setErr := setViaConfigOption()
		if setErr != nil {
			return &ACPInvalidModelError{Requested: s.model, Message: setErr.Error()}
		}
		activeAfterSet = val
	} else {
		// Try stable ACP session/set_config_option first; fall back to legacy session/set_model
		// ONLY when the server reports method not found (-32601).
		val, setErr := setViaConfigOption()
		if setErr == nil {
			activeAfterSet = val
		} else {
			var rpcErr *jsonRPCError
			if errors.As(setErr, &rpcErr) && rpcErr.Code == -32601 {
				if _, legErr := s.callLocked("session/set_model", map[string]any{
					"sessionId": s.sessionID,
					"modelId":   targetModel,
				}); legErr != nil {
					return &ACPInvalidModelError{Requested: s.model, Message: legErr.Error()}
				}
				activeAfterSet = targetModel
			} else {
				return &ACPInvalidModelError{Requested: s.model, Message: setErr.Error()}
			}
		}
	}

	if activeAfterSet != "" && !strings.EqualFold(activeAfterSet, targetModel) {
		return &ACPInvalidModelError{
			Requested: targetModel,
			Actual:    activeAfterSet,
		}
	}
	if activeAfterSet == "" {
		activeAfterSet = targetModel
	}

	s.metaMu.Lock()
	s.activeModel = activeAfterSet
	s.metaMu.Unlock()
	return nil
}

func (s *acpSession) currentActiveModel() string {
	s.metaMu.Lock()
	m := s.activeModel
	s.metaMu.Unlock()
	if m != "" {
		return m
	}
	return s.model
}

// promptStream sends promptText to the ACP session and invokes onChunk(kind, text)
// for each agent_thought_chunk ("thinking") or agent_message_chunk ("text").
func (s *acpSession) promptStream(ctx context.Context, promptText string, onChunk func(kind, text string)) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	s.ioMu.Lock()
	defer s.ioMu.Unlock()
	if s.closedFlag.Load() {
		return "", fmt.Errorf("ACP session closed")
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	s.inFlightFlag.Store(true)
	s.touchUsed(time.Now())
	defer func() {
		s.inFlightFlag.Store(false)
		s.touchUsed(time.Now())
	}()

	doneCh := make(chan struct{})
	defer close(doneCh)
	go func() {
		select {
		case <-ctx.Done():
			// Best-effort JSON-RPC cancel notification before tearing down proc to unblock readLineLocked.
			if s.proc != nil {
				if b, mErr := json.Marshal(map[string]any{
					"jsonrpc": "2.0",
					"method":  "session/cancel",
					"params":  map[string]any{"sessionId": s.sessionID},
				}); mErr == nil {
					_, _ = s.proc.Stdin().Write(append(b, '\n'))
				}
				s.closedFlag.Store(true)
				_ = s.proc.Close()
			}
		case <-doneCh:
		}
	}()

	id, err := s.sendLocked("session/prompt", map[string]any{
		"sessionId": s.sessionID,
		"prompt": []map[string]any{
			{"type": "text", "text": promptText},
		},
	})
	if err != nil {
		return "", err
	}

	stopReason := "stop"
	for {
		line, rErr := s.readLineLocked()
		if rErr != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				s.closedFlag.Store(true)
				return "", ctxErr
			}
			if errors.Is(rErr, io.EOF) {
				return "", fmt.Errorf("%w%s", io.EOF, s.stderrSuffix())
			}
			return "", rErr
		}
		if line == "" {
			continue
		}
		var msg jsonRPCMsg
		if err := json.Unmarshal([]byte(line), &msg); err != nil {
			continue
		}
		if s.handleServerRequestLocked(msg) {
			continue
		}
		if msg.Method == "session/update" && len(msg.Params) > 0 {
			var upd struct {
				Update struct {
					SessionUpdate string `json:"sessionUpdate"`
					Content       struct {
						Type string `json:"type"`
						Text string `json:"text"`
					} `json:"content"`
				} `json:"update"`
			}
			if json.Unmarshal(msg.Params, &upd) == nil {
				switch upd.Update.SessionUpdate {
				case "agent_thought_chunk":
					if upd.Update.Content.Text != "" && onChunk != nil {
						onChunk("thinking", upd.Update.Content.Text)
					}
				case "agent_message_chunk":
					if upd.Update.Content.Text != "" && onChunk != nil {
						onChunk("text", upd.Update.Content.Text)
					}
				}
			}
			continue
		}
		if respID, ok := msg.intID(); ok && respID == id {
			if msg.Error != nil {
				return "", fmt.Errorf("ACP prompt error (%d): %s", msg.Error.Code, msg.Error.Message)
			}
			var res struct {
				StopReason string `json:"stopReason"`
			}
			if json.Unmarshal(msg.Result, &res) == nil && res.StopReason != "" {
				if res.StopReason == "max_tokens" {
					stopReason = "length"
				} else {
					stopReason = "stop"
				}
			}
			s.turnCount.Add(1)
			return stopReason, nil
		}
	}
}

func (s *acpSession) close() {
	if s.closedFlag.Swap(true) {
		return
	}
	if s.proc != nil {
		_ = s.proc.Close()
	}
}

// ACPPool manages isolated inference-only agy acp stdio worker processes with idle TTL eviction.
type ACPPool struct {
	mu       sync.Mutex
	sessions map[string]*acpSession
	spawning int
	idleTTL  time.Duration
	maxSize  int
	seq      atomic.Int64

	stopOnce sync.Once
	stopCh   chan struct{}

	modelCacheMu   sync.Mutex
	cachedModels   []string
	cachedModelsAt time.Time
}

var (
	defaultPoolOnce sync.Once
	defaultPoolInst *ACPPool
)

// DefaultACPPool returns the process-wide ACP session pool shared by the gateway and GUI monitor.
func DefaultACPPool() *ACPPool {
	defaultPoolOnce.Do(func() {
		defaultPoolInst = NewACPPool(defaultACPIdleTTL, defaultACPMaxPool)
	})
	return defaultPoolInst
}

// NewACPPool creates an ACP session pool with idle eviction and capacity limits.
func NewACPPool(idleTTL time.Duration, maxSize int) *ACPPool {
	if idleTTL <= 0 {
		idleTTL = defaultACPIdleTTL
	}
	if maxSize <= 0 {
		maxSize = defaultACPMaxPool
	}
	p := &ACPPool{
		sessions: map[string]*acpSession{},
		idleTTL:  idleTTL,
		maxSize:  maxSize,
		stopCh:   make(chan struct{}),
	}
	go p.reapLoop()
	return p
}

func (p *ACPPool) reapLoop() {
	interval := time.Minute
	if p.idleTTL < interval {
		interval = p.idleTTL / 2
		if interval < 250*time.Millisecond {
			interval = 250 * time.Millisecond
		}
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-p.stopCh:
			return
		case now := <-ticker.C:
			p.mu.Lock()
			expired := p.evictExpiredLocked(now)
			p.mu.Unlock()
			for _, s := range expired {
				s.close()
			}
		}
	}
}

// Acquire returns an existing matching ACP session or spawns a new isolated agy acp process.
func (p *ACPPool) Acquire(ctx context.Context, key, model string) (*acpSession, bool, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}

	var toClose []*acpSession
	p.mu.Lock()
	toClose = append(toClose, p.evictExpiredLocked(time.Now())...)
	if existing, ok := p.sessions[key]; ok {
		if existing.closedFlag.Load() {
			delete(p.sessions, key)
			toClose = append(toClose, existing)
		} else if existing.inFlightFlag.CompareAndSwap(false, true) {
			// Reserve this idle session until the caller runs promptStream (or releases if unused).
			existing.inFlightFlag.Store(false)
			p.mu.Unlock()
			for _, s := range toClose {
				s.close()
			}
			return existing, true, nil
		}
		// Existing session for key is currently inFlight; fall through to spawn a parallel one.
	}

	for len(p.sessions)+p.spawning >= p.maxSize {
		evicted := p.evictOldestIdleLocked()
		if evicted == nil {
			p.mu.Unlock()
			for _, s := range toClose {
				s.close()
			}
			return nil, false, fmt.Errorf("ACP havuzu dolu (maksimum %d eşzamanlı oturum)", p.maxSize)
		}
		toClose = append(toClose, evicted)
	}
	p.spawning++
	p.mu.Unlock()

	for _, s := range toClose {
		s.close()
	}

	releaseSpawnSlot := func() {
		p.mu.Lock()
		if p.spawning > 0 {
			p.spawning--
		}
		p.mu.Unlock()
	}

	proc, scratchDir, err := acpSpawnFunc(context.Background())
	if err != nil {
		releaseSpawnSlot()
		return nil, false, err
	}
	reader := bufio.NewReaderSize(proc.Stdout(), 64*1024)

	now := time.Now()
	sess := &acpSession{
		id:         fmt.Sprintf("acp-%d-%d", now.Unix(), p.seq.Add(1)),
		key:        key,
		model:      model,
		scratchDir: scratchDir,
		createdAt:  now,
		proc:       proc,
		reader:     reader,
	}
	sess.touchUsed(now)

	initCtx, cancel := context.WithTimeout(ctx, acpInitTimeout)
	sess.ioMu.Lock()
	initErr := sess.initializeLocked(initCtx)
	sess.ioMu.Unlock()
	cancel()

	if initErr != nil {
		releaseSpawnSlot()
		sess.close()
		return nil, false, initErr
	}

	sess.metaMu.Lock()
	avail := append([]string(nil), sess.availableModels...)
	sess.metaMu.Unlock()
	if len(avail) > 0 {
		p.modelCacheMu.Lock()
		p.cachedModels = avail
		p.cachedModelsAt = time.Now()
		p.modelCacheMu.Unlock()
	}

	var replaced *acpSession
	p.mu.Lock()
	if p.spawning > 0 {
		p.spawning--
	}
	if old, exists := p.sessions[key]; exists && !old.inFlightFlag.Load() {
		replaced = old
	}
	if _, exists := p.sessions[key]; !exists || replaced != nil {
		p.sessions[key] = sess
	} else {
		// Parallel session while key is busy; store under unique runtime ID so TTL/CloseAll still tracks it.
		p.sessions[key+"#"+sess.id] = sess
	}
	p.mu.Unlock()
	if replaced != nil {
		replaced.close()
	}
	return sess, false, nil
}

// ProbeModels returns cached live availableModels from recent ACP sessions (or probes once with short timeout).
func (p *ACPPool) ProbeModels(ctx context.Context) []string {
	p.modelCacheMu.Lock()
	if len(p.cachedModels) > 0 && time.Since(p.cachedModelsAt) < 10*time.Minute {
		out := append([]string(nil), p.cachedModels...)
		p.modelCacheMu.Unlock()
		return out
	}
	p.modelCacheMu.Unlock()

	if process.FindAgyExecutable() == "" {
		return nil
	}
	probeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	sess, _, err := p.Acquire(probeCtx, "__probe_models__", "")
	if err != nil {
		return nil
	}
	sess.metaMu.Lock()
	out := append([]string(nil), sess.availableModels...)
	sess.metaMu.Unlock()
	p.Drop("__probe_models__")
	return out
}

// Drop closes and removes a session by key (e.g. after a broken pipe or diverged history).
func (p *ACPPool) Drop(key string) {
	p.mu.Lock()
	sess, ok := p.sessions[key]
	if ok {
		delete(p.sessions, key)
	}
	p.mu.Unlock()
	if ok && sess != nil {
		sess.close()
	}
}

// CloseSession closes and removes a session by its public ID.
func (p *ACPPool) CloseSession(id string) bool {
	p.mu.Lock()
	var target *acpSession
	for k, s := range p.sessions {
		if s.id == id {
			target = s
			delete(p.sessions, k)
			break
		}
	}
	p.mu.Unlock()
	if target != nil {
		target.close()
		return true
	}
	return false
}

// CloseAll terminates every active ACP worker process (used on proxy shutdown or account rotation).
func (p *ACPPool) CloseAll() {
	p.mu.Lock()
	all := make([]*acpSession, 0, len(p.sessions))
	for k, s := range p.sessions {
		all = append(all, s)
		delete(p.sessions, k)
	}
	p.mu.Unlock()
	for _, s := range all {
		s.close()
	}
}

// Shutdown stops the background TTL reaper and terminates all ACP worker processes.
func (p *ACPPool) Shutdown() {
	p.stopOnce.Do(func() {
		close(p.stopCh)
	})
	p.CloseAll()
}

// ListSessions returns snapshots of all currently pooled ACP sessions without blocking on I/O turns.
func (p *ACPPool) ListSessions() []ACPSessionSnapshot {
	p.mu.Lock()
	expired := p.evictExpiredLocked(time.Now())
	out := make([]ACPSessionSnapshot, 0, len(p.sessions))
	for _, s := range p.sessions {
		out = append(out, ACPSessionSnapshot{
			ID:          s.id,
			Model:       s.model,
			ActiveModel: s.currentActiveModel(),
			CreatedAt:   s.createdAt.UTC().Format(time.RFC3339),
			LastUsedAt:  s.lastUsedAt().UTC().Format(time.RFC3339),
			TurnCount:   int(s.turnCount.Load()),
			InFlight:    s.inFlightFlag.Load(),
		})
	}
	p.mu.Unlock()
	for _, s := range expired {
		s.close()
	}
	return out
}

func (p *ACPPool) evictExpiredLocked(now time.Time) []*acpSession {
	var expired []*acpSession
	for k, s := range p.sessions {
		if !s.inFlightFlag.Load() && now.Sub(s.lastUsedAt()) > p.idleTTL {
			delete(p.sessions, k)
			expired = append(expired, s)
		}
	}
	return expired
}

func (p *ACPPool) evictOldestIdleLocked() *acpSession {
	var oldestKey string
	var oldestTime time.Time
	for k, s := range p.sessions {
		if s.inFlightFlag.Load() {
			continue
		}
		lu := s.lastUsedAt()
		if oldestKey == "" || lu.Before(oldestTime) {
			oldestKey = k
			oldestTime = lu
		}
	}
	if oldestKey == "" {
		return nil
	}
	s := p.sessions[oldestKey]
	delete(p.sessions, oldestKey)
	return s
}

func hashStrings(parts ...string) string {
	h := sha256.New()
	for _, s := range parts {
		_, _ = h.Write([]byte(s))
		_, _ = h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))[:24]
}
