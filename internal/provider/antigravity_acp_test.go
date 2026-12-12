package provider

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ala2524/anti/internal/db"
)

type mockACPProc struct {
	stdinW  *io.PipeWriter
	stdoutR *io.PipeReader
	mu      sync.Mutex
	prompts []string
	failMsg string
	closed  bool
}

func newMockACPProc(failMsg string) *mockACPProc {
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	m := &mockACPProc{stdinW: inW, stdoutR: outR, failMsg: failMsg}

	go func() {
		defer outW.Close()
		sc := bufio.NewScanner(inR)
		for sc.Scan() {
			var req jsonRPCMsg
			if err := json.Unmarshal(sc.Bytes(), &req); err != nil || req.ID == nil {
				continue
			}
			id := *req.ID
			switch req.Method {
			case "initialize":
				_, _ = io.WriteString(outW, `{"jsonrpc":"2.0","id":`+itoa(id)+`,"result":{"protocolVersion":1}}`+"\n")
			case "session/new":
				_, _ = io.WriteString(outW, `{"jsonrpc":"2.0","id":`+itoa(id)+`,"result":{"sessionId":"sess-mock-1"}}`+"\n")
			case "session/set_model":
				_, _ = io.WriteString(outW, `{"jsonrpc":"2.0","id":`+itoa(id)+`,"result":{}}`+"\n")
			case "session/prompt":
				var p struct {
					Prompt []struct {
						Text string `json:"text"`
					} `json:"prompt"`
				}
				_ = json.Unmarshal(req.Params, &p)
				var txt string
				if len(p.Prompt) > 0 {
					txt = p.Prompt[0].Text
				}
				m.mu.Lock()
				m.prompts = append(m.prompts, txt)
				errMsg := m.failMsg
				m.mu.Unlock()
				if errMsg != "" {
					b, _ := json.Marshal(map[string]any{
						"jsonrpc": "2.0",
						"id":      id,
						"error":   map[string]any{"code": -32000, "message": errMsg},
					})
					_, _ = outW.Write(append(b, '\n'))
					continue
				}
				// Emit thought + text chunks then completion.
				_, _ = io.WriteString(outW, `{"jsonrpc":"2.0","method":"session/update","params":{"update":{"sessionUpdate":"agent_thought_chunk","content":{"type":"text","text":"plan"}}}}`+"\n")
				_, _ = io.WriteString(outW, `{"jsonrpc":"2.0","method":"session/update","params":{"update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"Echo: `+escapeJSON(txt)+`"}}}}`+"\n")
				_, _ = io.WriteString(outW, `{"jsonrpc":"2.0","id":`+itoa(id)+`,"result":{"stopReason":"end_turn"}}`+"\n")
			}
		}
	}()
	return m
}

func itoa(v int64) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func escapeJSON(s string) string {
	b, _ := json.Marshal(s)
	return strings.Trim(string(b), `"`)
}

func (m *mockACPProc) Stdin() io.WriteCloser { return m.stdinW }
func (m *mockACPProc) Stdout() io.ReadCloser { return m.stdoutR }
func (m *mockACPProc) Close() error {
	m.mu.Lock()
	m.closed = true
	m.mu.Unlock()
	_ = m.stdinW.Close()
	_ = m.stdoutR.Close()
	return nil
}

func TestAntigravityACPDeltaForwardingAndErrors(t *testing.T) {
	origSpawn := acpSpawnFunc
	t.Cleanup(func() { acpSpawnFunc = origSpawn })

	var spawned []*mockACPProc
	failMsg := ""
	acpSpawnFunc = func(context.Context) (acpProc, string, error) {
		mp := newMockACPProc(failMsg)
		spawned = append(spawned, mp)
		return mp, "", nil
	}

	pool := NewACPPool(time.Minute, 4)
	defer pool.CloseAll()
	adapter := &AntigravityACPAdapter{pool: pool}
	conn := &db.ProviderConnection{ID: "agy-1", ProviderID: "antigravity", Adapter: "antigravity_acp"}

	// Turn 1: full prompt sent, new ACP session created.
	body1 := []byte(`{"model":"gemini-4-neon","messages":[{"role":"system","content":"be brief"},{"role":"user","content":"turn one"}]}`)
	out1, err := adapter.ExecuteChat(context.Background(), conn, body1, "gemini-4-neon", false)
	if err != nil {
		t.Fatalf("turn 1 failed: %v", err)
	}
	if !strings.Contains(string(out1.JSONBody), "Echo:") || !strings.Contains(string(out1.JSONBody), `"reasoning_content":"plan"`) {
		t.Fatalf("unexpected turn 1 response: %s", string(out1.JSONBody))
	}
	if len(spawned) != 1 {
		t.Fatalf("expected 1 spawned ACP worker, got %d", len(spawned))
	}

	// Turn 2: appends assistant + new user message -> MUST reuse same ACP worker and send ONLY delta!
	body2 := []byte(`{"model":"gemini-4-neon","messages":[{"role":"system","content":"be brief"},{"role":"user","content":"turn one"},{"role":"assistant","content":"ok"},{"role":"user","content":"turn two only"}]}`)
	out2, err := adapter.ExecuteChat(context.Background(), conn, body2, "gemini-4-neon", true)
	if err != nil {
		t.Fatalf("turn 2 stream failed: %v", err)
	}
	sseBytes, _ := io.ReadAll(out2.Body)
	_ = out2.Body.Close()
	if !strings.Contains(string(sseBytes), "turn two only") || !strings.Contains(string(sseBytes), "[DONE]") {
		t.Fatalf("unexpected turn 2 SSE: %s", string(sseBytes))
	}
	if len(spawned) != 1 {
		t.Fatalf("expected session reuse (still 1 worker), got %d", len(spawned))
	}
	spawned[0].mu.Lock()
	secondPrompt := spawned[0].prompts[1]
	spawned[0].mu.Unlock()
	if strings.Contains(secondPrompt, "be brief") || !strings.Contains(secondPrompt, "turn two only") {
		t.Fatalf("expected delta-only prompt on turn 2, got %q", secondPrompt)
	}

	// ListSessions reports active pooled session with TurnCount == 2.
	snaps := pool.ListSessions()
	if len(snaps) != 1 || snaps[0].TurnCount != 2 {
		t.Fatalf("unexpected session snapshots: %+v", snaps)
	}

	// Suspension error maps to HTTP 403 UpstreamError (no silent downgrade).
	failMsg = "Your account access has been suspended. You can appeal."
	bodySusp := []byte(`{"model":"gemini-4-neon","messages":[{"role":"user","content":"new conversation"}]}`)
	_, err = adapter.ExecuteChat(context.Background(), conn, bodySusp, "gemini-4-neon", false)
	upErr, ok := err.(*UpstreamError)
	if !ok || upErr.StatusCode != http.StatusForbidden || upErr.Code != "account_suspended" {
		t.Fatalf("expected 403 account_suspended UpstreamError, got %#v", err)
	}
}
