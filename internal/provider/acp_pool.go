package provider

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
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
)

// ACPSessionSnapshot describes a live agy acp session for monitoring in CLI and GUI.
type ACPSessionSnapshot struct {
	ID         string `json:"id"`
	Model      string `json:"model"`
	CreatedAt  string `json:"created_at"`
	LastUsedAt string `json:"last_used_at"`
	TurnCount  int    `json:"turn_count"`
	InFlight   bool   `json:"in_flight"`
}

type acpProc interface {
	Stdin() io.WriteCloser
	Stdout() io.ReadCloser
	Close() error
}

type execACPProc struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout io.ReadCloser
	dir    string
}

func (p *execACPProc) Stdin() io.WriteCloser { return p.stdin }
func (p *execACPProc) Stdout() io.ReadCloser { return p.stdout }
func (p *execACPProc) Close() error {
	_ = p.stdin.Close()
	if p.cmd != nil && p.cmd.Process != nil {
		_ = p.cmd.Process.Kill()
		_, _ = p.cmd.Process.Wait()
	}
	if p.dir != "" {
		_ = os.RemoveAll(p.dir)
	}
	return nil
}

// acpSpawnFunc allows tests to inject an in-memory mock ACP process without spawning agy.exe.
var acpSpawnFunc = defaultSpawnACP

func defaultSpawnACP(ctx context.Context) (acpProc, string, error) {
	bin := process.FindAgyExecutable()
	if bin == "" {
		return nil, "", fmt.Errorf("agy CLI bulunamadı (Antigravity CLI kurulu ve PATH içinde olmalı)")
	}
	scratchDir, err := os.MkdirTemp("", "anti-acp-*")
	if err != nil {
		return nil, "", fmt.Errorf("create ACP scratch dir: %w", err)
	}
	cmd := exec.CommandContext(ctx, bin, "acp", "--stdio", "--disable-telemetry", "--include-default-customizations=false")
	cmd.Dir = scratchDir
	hideACPProcessWindow(cmd)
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
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		_ = os.RemoveAll(scratchDir)
		return nil, "", fmt.Errorf("start agy acp: %w", err)
	}
	return &execACPProc{cmd: cmd, stdin: stdin, stdout: stdout, dir: scratchDir}, scratchDir, nil
}

type acpSession struct {
	id         string
	key        string
	model      string
	sessionID  string
	scratchDir string
	createdAt  time.Time
	lastUsedAt time.Time
	turnCount  int
	inFlight   bool

	lastMsgCount  int
	lastMsgDigest string

	mu           sync.Mutex
	proc         acpProc
	scanner      *bufio.Scanner
	nextID       atomic.Int64
	inFlightFlag atomic.Bool
	closed       bool
}

type jsonRPCReq struct {
	JSONRPC string `json:"jsonrpc"`
	ID      int64  `json:"id"`
	Method  string `json:"method"`
	Params  any    `json:"params,omitempty"`
}

type jsonRPCMsg struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      *int64          `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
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

func (s *acpSession) callLocked(method string, params any) (json.RawMessage, error) {
	id, err := s.sendLocked(method, params)
	if err != nil {
		return nil, err
	}
	for s.scanner.Scan() {
		line := strings.TrimSpace(s.scanner.Text())
		if line == "" {
			continue
		}
		var msg jsonRPCMsg
		if err := json.Unmarshal([]byte(line), &msg); err != nil {
			continue
		}
		if msg.ID != nil && *msg.ID == id {
			if msg.Error != nil {
				return nil, fmt.Errorf("ACP %s error (%d): %s", method, msg.Error.Code, msg.Error.Message)
			}
			return msg.Result, nil
		}
	}
	if err := s.scanner.Err(); err != nil {
		return nil, fmt.Errorf("ACP read error: %w", err)
	}
	return nil, io.EOF
}

func (s *acpSession) initializeLocked() error {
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
	var parsed struct {
		SessionID string `json:"sessionId"`
	}
	if err := json.Unmarshal(res, &parsed); err != nil || strings.TrimSpace(parsed.SessionID) == "" {
		return fmt.Errorf("ACP session/new missing sessionId")
	}
	s.sessionID = parsed.SessionID
	if s.model != "" {
		// Best-effort model selection; older ACP builds may omit session/set_model.
		_, _ = s.callLocked("session/set_model", map[string]any{
			"sessionId": s.sessionID,
			"modelId":   s.model,
		})
	}
	return nil
}

// promptStream sends promptText to the ACP session and invokes onChunk(kind, text)
// for each agent_thought_chunk ("thinking") or agent_message_chunk ("text").
func (s *acpSession) promptStream(ctx context.Context, promptText string, onChunk func(kind, text string)) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return "", fmt.Errorf("ACP session closed")
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	s.inFlight = true
	s.inFlightFlag.Store(true)
	s.lastUsedAt = time.Now()
	defer func() {
		s.inFlight = false
		s.inFlightFlag.Store(false)
		s.lastUsedAt = time.Now()
	}()

	doneCh := make(chan struct{})
	defer close(doneCh)
	go func() {
		select {
		case <-ctx.Done():
			// Unblock s.scanner.Scan() immediately if the client/proxy cancels the turn.
			if s.proc != nil {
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
	for s.scanner.Scan() {
		line := strings.TrimSpace(s.scanner.Text())
		if line == "" {
			continue
		}
		var msg jsonRPCMsg
		if err := json.Unmarshal([]byte(line), &msg); err != nil {
			continue
		}
		// Reply to any server-to-client JSON-RPC request so agy acp never deadlocks waiting on us.
		if msg.ID != nil && msg.Method != "" {
			if msg.Method == "session/request_permission" {
				_ = s.sendRawLocked(map[string]any{
					"jsonrpc": "2.0",
					"id":      *msg.ID,
					"result": map[string]any{
						"outcome": map[string]any{"outcome": "cancelled"},
					},
				})
			} else {
				_ = s.sendRawLocked(map[string]any{
					"jsonrpc": "2.0",
					"id":      *msg.ID,
					"error": map[string]any{
						"code":    -32601,
						"message": "method not supported in gateway inference mode",
					},
				})
			}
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
		if msg.ID != nil && *msg.ID == id {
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
			s.turnCount++
			return stopReason, nil
		}
	}
	if err := ctx.Err(); err != nil {
		s.closed = true
		return "", err
	}
	if err := s.scanner.Err(); err != nil {
		return "", fmt.Errorf("ACP stream read error: %w", err)
	}
	return "", io.EOF
}

func (s *acpSession) close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	s.closed = true
	if s.proc != nil {
		_ = s.proc.Close()
	}
}

// ACPPool manages isolated inference-only agy acp stdio worker processes with idle TTL eviction.
type ACPPool struct {
	mu       sync.Mutex
	sessions map[string]*acpSession
	idleTTL  time.Duration
	maxSize  int
	seq      atomic.Int64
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
	return &ACPPool{
		sessions: map[string]*acpSession{},
		idleTTL:  idleTTL,
		maxSize:  maxSize,
	}
}

// Acquire returns an existing matching ACP session or spawns a new isolated agy acp process.
func (p *ACPPool) Acquire(key, model string) (*acpSession, bool, error) {
	p.mu.Lock()
	p.evictExpiredLocked(time.Now())
	if existing, ok := p.sessions[key]; ok {
		if !existing.inFlightFlag.Load() {
			existing.mu.Lock()
			closed := existing.closed
			existing.mu.Unlock()
			if !closed {
				p.mu.Unlock()
				return existing, true, nil
			}
			delete(p.sessions, key)
		}
	}
	if len(p.sessions) >= p.maxSize {
		p.evictOldestIdleLocked()
	}
	p.mu.Unlock()

	proc, scratchDir, err := acpSpawnFunc(context.Background())
	if err != nil {
		return nil, false, err
	}
	sc := bufio.NewScanner(proc.Stdout())
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)

	now := time.Now()
	sess := &acpSession{
		id:         fmt.Sprintf("acp-%d-%d", now.Unix(), p.seq.Add(1)),
		key:        key,
		model:      model,
		scratchDir: scratchDir,
		createdAt:  now,
		lastUsedAt: now,
		proc:       proc,
		scanner:    sc,
	}
	sess.mu.Lock()
	initErr := sess.initializeLocked()
	sess.mu.Unlock()
	if initErr != nil {
		sess.close()
		return nil, false, initErr
	}

	p.mu.Lock()
	if old, exists := p.sessions[key]; exists {
		old.close()
	}
	p.sessions[key] = sess
	p.mu.Unlock()
	return sess, false, nil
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

// ListSessions returns snapshots of all currently pooled ACP sessions.
func (p *ACPPool) ListSessions() []ACPSessionSnapshot {
	p.mu.Lock()
	p.evictExpiredLocked(time.Now())
	out := make([]ACPSessionSnapshot, 0, len(p.sessions))
	for _, s := range p.sessions {
		s.mu.Lock()
		out = append(out, ACPSessionSnapshot{
			ID:         s.id,
			Model:      s.model,
			CreatedAt:  s.createdAt.UTC().Format(time.RFC3339),
			LastUsedAt: s.lastUsedAt.UTC().Format(time.RFC3339),
			TurnCount:  s.turnCount,
			InFlight:   s.inFlight,
		})
		s.mu.Unlock()
	}
	p.mu.Unlock()
	return out
}

func (p *ACPPool) evictExpiredLocked(now time.Time) {
	for k, s := range p.sessions {
		s.mu.Lock()
		expired := !s.inFlight && now.Sub(s.lastUsedAt) > p.idleTTL
		s.mu.Unlock()
		if expired {
			delete(p.sessions, k)
			go s.close()
		}
	}
}

func (p *ACPPool) evictOldestIdleLocked() {
	var oldestKey string
	var oldestTime time.Time
	for k, s := range p.sessions {
		s.mu.Lock()
		idle := !s.inFlight
		lu := s.lastUsedAt
		s.mu.Unlock()
		if idle && (oldestKey == "" || lu.Before(oldestTime)) {
			oldestKey = k
			oldestTime = lu
		}
	}
	if oldestKey != "" {
		s := p.sessions[oldestKey]
		delete(p.sessions, oldestKey)
		go s.close()
	}
}

func hashStrings(parts ...string) string {
	h := sha256.New()
	for _, s := range parts {
		_, _ = h.Write([]byte(s))
		_, _ = h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))[:24]
}
