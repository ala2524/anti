package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/ala2524/anti/internal/api"
	"github.com/ala2524/anti/internal/db"
	"github.com/ala2524/anti/internal/process"
)

// AntigravityACPAdapter bridges standard OpenAI/Anthropic gateway requests
// onto the official `agy acp` stdio server with per-session delta forwarding.
type AntigravityACPAdapter struct {
	pool *ACPPool
}

// NewAntigravityACPAdapter returns an adapter backed by the default ACP session pool.
func NewAntigravityACPAdapter() *AntigravityACPAdapter {
	return &AntigravityACPAdapter{pool: DefaultACPPool()}
}

func (a *AntigravityACPAdapter) AdapterID() string { return "antigravity_acp" }

func (a *AntigravityACPAdapter) EnsureFreshAuth(_ context.Context, _ *db.ProviderConnection) (*db.ConnectionAuth, error) {
	if process.FindAgyExecutable() == "" {
		return nil, fmt.Errorf("agy CLI bulunamadı; Antigravity CLI kurulu ve oturum açılmış olmalı")
	}
	return &db.ConnectionAuth{}, nil
}

func (a *AntigravityACPAdapter) FetchQuota(ctx context.Context, _ *db.ProviderConnection) (*db.Quota, error) {
	groups, err := api.FetchCLIUsage(ctx)
	if err != nil {
		return nil, err
	}
	return &db.Quota{
		UsageGroups: groups,
		UpdatedAt:   time.Now().UTC().Format(time.RFC3339),
	}, nil
}

func (a *AntigravityACPAdapter) DiscoverModels(ctx context.Context, _ *db.ProviderConnection) ([]ModelInfo, error) {
	now := time.Now().Unix()
	seen := map[string]bool{}
	var models []ModelInfo
	add := func(id string) {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			return
		}
		seen[id] = true
		models = append(models, ModelInfo{
			ID:         id,
			Object:     "model",
			Created:    now,
			OwnedBy:    "antigravity",
			ProviderID: "antigravity",
		})
	}
	pool := a.pool
	if pool == nil {
		pool = DefaultACPPool()
	}
	for _, m := range pool.ProbeModels(ctx) {
		add(m)
	}
	// Surface live models discovered from Antigravity accounts DB when present.
	if accounts, err := db.ListAccounts(); err == nil {
		for _, acc := range accounts {
			if acc.Quota == nil {
				continue
			}
			for mName := range acc.Quota.Models {
				add(mName)
			}
		}
	}
	if p, ok := GetPreset("antigravity"); ok {
		for _, m := range p.DefaultModels {
			add(m)
		}
	}
	return models, nil
}

type chatMsgLite struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
}

func flattenMsgContent(v any) string {
	if v == nil {
		return ""
	}
	switch c := v.(type) {
	case string:
		return c
	case []any:
		var parts []string
		for _, item := range c {
			if m, ok := item.(map[string]any); ok {
				if t, ok := m["text"].(string); ok && t != "" {
					parts = append(parts, t)
				}
			}
		}
		return strings.Join(parts, "\n")
	default:
		b, _ := json.Marshal(v)
		return string(b)
	}
}

func extractMessagesForACP(rawBody []byte, isResponses bool) ([]chatMsgLite, error) {
	if isResponses {
		var req struct {
			Instructions string `json:"instructions"`
			Input        any    `json:"input"`
		}
		if err := json.Unmarshal(rawBody, &req); err != nil {
			return nil, err
		}
		var out []chatMsgLite
		if strings.TrimSpace(req.Instructions) != "" {
			out = append(out, chatMsgLite{Role: "system", Content: req.Instructions})
		}
		switch inp := req.Input.(type) {
		case string:
			out = append(out, chatMsgLite{Role: "user", Content: inp})
		case []any:
			for _, item := range inp {
				m, ok := item.(map[string]any)
				if !ok {
					continue
				}
				role, _ := m["role"].(string)
				if role == "" {
					role = "user"
				}
				out = append(out, chatMsgLite{Role: role, Content: flattenMsgContent(m["content"])})
			}
		}
		return out, nil
	}

	var req struct {
		Messages []chatMsgLite `json:"messages"`
	}
	if err := json.Unmarshal(rawBody, &req); err != nil {
		return nil, err
	}
	return req.Messages, nil
}

func buildACPSessionKeyAndDelta(msgs []chatMsgLite, model string) (sessionKey string, prefixDigest string, fullPrompt string) {
	var sysParts []string
	var firstUser string
	var formatted []string
	for _, m := range msgs {
		txt := strings.TrimSpace(flattenMsgContent(m.Content))
		if txt == "" {
			continue
		}
		role := strings.ToLower(strings.TrimSpace(m.Role))
		if role == "system" || role == "developer" {
			sysParts = append(sysParts, txt)
		} else if role == "user" && firstUser == "" {
			firstUser = txt
		}
		formatted = append(formatted, fmt.Sprintf("[%s]: %s", role, txt))
	}
	sessionKey = hashStrings(model, strings.Join(sysParts, "\n"), firstUser)
	prefixDigest = hashStrings(formatted...)
	fullPrompt = strings.Join(formatted, "\n\n")
	return sessionKey, prefixDigest, fullPrompt
}

func formatDeltaPrompt(msgs []chatMsgLite, startIdx int) string {
	// Skip leading assistant replies right after prevCount because the ACP session
	// already retains its own generated assistant turns in conversation memory.
	for startIdx < len(msgs) && strings.EqualFold(strings.TrimSpace(msgs[startIdx].Role), "assistant") {
		startIdx++
	}
	var parts []string
	for i := startIdx; i < len(msgs); i++ {
		txt := strings.TrimSpace(flattenMsgContent(msgs[i].Content))
		if txt == "" {
			continue
		}
		role := strings.ToLower(strings.TrimSpace(msgs[i].Role))
		if role == "user" && i == len(msgs)-1 && len(parts) == 0 {
			parts = append(parts, txt)
		} else {
			parts = append(parts, fmt.Sprintf("[%s]: %s", role, txt))
		}
	}
	return strings.Join(parts, "\n\n")
}

func mapACPErrorToUpstream(err error) error {
	if err == nil {
		return nil
	}
	var invalidModelErr *ACPInvalidModelError
	if errors.As(err, &invalidModelErr) {
		return &UpstreamError{
			ProviderID: "antigravity",
			StatusCode: http.StatusBadRequest,
			Code:       "invalid_model",
			Message:    invalidModelErr.Error(),
		}
	}
	if strings.Contains(strings.ToLower(err.Error()), "authentication required") {
		return &UpstreamError{
			ProviderID:  "antigravity",
			StatusCode:  http.StatusUnauthorized,
			Code:        "reauth_required",
			Message:     err.Error(),
			AuthRevoked: true,
		}
	}
	st, reason, _ := api.ClassifyCLIError(err.Error())
	switch st {
	case "cooldown":
		return &UpstreamError{
			ProviderID: "antigravity",
			StatusCode: http.StatusTooManyRequests,
			Code:       "rate_limit_exceeded",
			Message:    reason,
		}
	case "validation_required":
		return &UpstreamError{
			ProviderID: "antigravity",
			StatusCode: http.StatusForbidden,
			Code:       "validation_required",
			Message:    reason,
		}
	case "blocked":
		// Persist suspension on active Antigravity account if available.
		if activeID := db.GetActiveForTarget("agy"); activeID != "" {
			if accs, lErr := db.ListAccounts(); lErr == nil {
				for _, acc := range accs {
					if acc.ID == activeID {
						persistReason := reason
						if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(persistReason)), "[prompt]") {
							persistReason = "[prompt] " + persistReason
						}
						_ = db.UpdateAccountStatus(acc.Email, "blocked", persistReason)
						break
					}
				}
			}
		}
		return &UpstreamError{
			ProviderID: "antigravity",
			StatusCode: http.StatusForbidden,
			Code:       "account_suspended",
			Message:    reason,
		}
	case "reauth_required":
		return &UpstreamError{
			ProviderID:  "antigravity",
			StatusCode:  http.StatusUnauthorized,
			Code:        "reauth_required",
			Message:     reason,
			AuthRevoked: true,
		}
	default:
		return &UpstreamError{
			ProviderID: "antigravity",
			StatusCode: http.StatusBadGateway,
			Code:       "acp_error",
			Message:    err.Error(),
		}
	}
}

func (a *AntigravityACPAdapter) ExecuteChat(ctx context.Context, conn *db.ProviderConnection, rawBody []byte, model string, stream bool) (*StreamOrJSON, error) {
	return a.execute(ctx, conn, rawBody, model, stream, false)
}

func isRetryableACPPipeError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, io.EOF) {
		return true
	}
	low := strings.ToLower(err.Error())
	return strings.Contains(low, "eof") ||
		strings.Contains(low, "broken pipe") ||
		strings.Contains(low, "closed pipe") ||
		strings.Contains(low, "session closed")
}

func (a *AntigravityACPAdapter) ExecuteResponses(ctx context.Context, conn *db.ProviderConnection, rawBody []byte, model string, stream bool) (*StreamOrJSON, error) {
	return a.execute(ctx, conn, rawBody, model, stream, true)
}

func (a *AntigravityACPAdapter) execute(ctx context.Context, _ *db.ProviderConnection, rawBody []byte, model string, stream bool, isResponses bool) (*StreamOrJSON, error) {
	msgs, err := extractMessagesForACP(rawBody, isResponses)
	if err != nil {
		return nil, &UpstreamError{ProviderID: "antigravity", StatusCode: http.StatusBadRequest, Code: "invalid_request", Message: err.Error()}
	}
	if len(msgs) == 0 {
		return nil, &UpstreamError{ProviderID: "antigravity", StatusCode: http.StatusBadRequest, Code: "empty_messages", Message: "en az bir mesaj gerekli"}
	}

	sessionKey, fullDigest, fullPrompt := buildACPSessionKeyAndDelta(msgs, model)
	pool := a.pool
	if pool == nil {
		pool = DefaultACPPool()
	}

	sess, reused, err := pool.Acquire(ctx, sessionKey, model)
	if err != nil {
		return nil, mapACPErrorToUpstream(err)
	}

	promptText := fullPrompt
	if reused {
		sess.metaMu.Lock()
		prevCount := sess.lastMsgCount
		prevDigest := sess.lastMsgDigest
		sess.metaMu.Unlock()
		if prevCount > 0 && prevCount < len(msgs) {
			_, curPrefixDigest, _ := buildACPSessionKeyAndDelta(msgs[:prevCount], model)
			if curPrefixDigest == prevDigest {
				if delta := formatDeltaPrompt(msgs, prevCount); delta != "" {
					promptText = delta
				}
			} else {
				// Conversation history branched/edited; reset into a clean ACP session.
				pool.Drop(sessionKey)
				sess, _, err = pool.Acquire(ctx, sessionKey, model)
				if err != nil {
					return nil, mapACPErrorToUpstream(err)
				}
			}
		} else if prevCount > 0 && len(msgs) <= prevCount {
			// Conversation rewound/retried; reset into a clean ACP session.
			pool.Drop(sessionKey)
			sess, _, err = pool.Acquire(ctx, sessionKey, model)
			if err != nil {
				return nil, mapACPErrorToUpstream(err)
			}
		}
	}

	estPromptTokens := len(promptText) / 4
	if estPromptTokens < 1 {
		estPromptTokens = 1
	}

	if stream {
		pr, pw := io.Pipe()
		reqID := fmt.Sprintf("chatcmpl-acp-%d", time.Now().UnixNano())
		if isResponses {
			reqID = fmt.Sprintf("resp_acp_%d", time.Now().UnixNano())
		}
		firstEventCh := make(chan error, 1)
		var firstOnce sync.Once
		signalReady := func(err error) {
			firstOnce.Do(func() {
				firstEventCh <- err
			})
		}
		go func() {
			defer pw.Close()
			var outChars int
			var respCreatedSent bool
			var respTextBuf strings.Builder
			emitChunk := func(kind, text string) {
				outChars += len(text)
				signalReady(nil)
				if isResponses {
					if !respCreatedSent {
						respCreatedSent = true
						createdEv := map[string]any{
							"type": "response.created",
							"response": map[string]any{
								"id":     reqID,
								"object": "response",
								"model":  model,
								"status": "in_progress",
							},
						}
						if b, mErr := json.Marshal(createdEv); mErr == nil {
							_, _ = fmt.Fprintf(pw, "event: response.created\ndata: %s\n\n", string(b))
						}
					}
					if kind == "thinking" {
						ev := map[string]any{"type": "response.reasoning_summary_text.delta", "delta": text}
						if b, mErr := json.Marshal(ev); mErr == nil {
							_, _ = fmt.Fprintf(pw, "event: response.reasoning_summary_text.delta\ndata: %s\n\n", string(b))
						}
					} else {
						respTextBuf.WriteString(text)
						ev := map[string]any{"type": "response.output_text.delta", "delta": text}
						if b, mErr := json.Marshal(ev); mErr == nil {
							_, _ = fmt.Fprintf(pw, "event: response.output_text.delta\ndata: %s\n\n", string(b))
						}
					}
					return
				}
				delta := map[string]any{}
				if kind == "thinking" {
					delta["reasoning_content"] = text
				} else {
					delta["content"] = text
				}
				chunk := map[string]any{
					"id":      reqID,
					"object":  "chat.completion.chunk",
					"created": time.Now().Unix(),
					"model":   model,
					"choices": []map[string]any{
						{"index": 0, "delta": delta, "finish_reason": nil},
					},
				}
				if b, mErr := json.Marshal(chunk); mErr == nil {
					_, _ = fmt.Fprintf(pw, "data: %s\n\n", string(b))
				}
			}
			stopReason, pErr := sess.promptStream(ctx, promptText, emitChunk)
			if pErr != nil && reused && outChars == 0 && ctx.Err() == nil && isRetryableACPPipeError(pErr) {
				pool.Drop(sessionKey)
				if freshSess, _, acqErr := pool.Acquire(ctx, sessionKey, model); acqErr == nil {
					sess = freshSess
					promptText = fullPrompt
					estPromptTokens = len(promptText) / 4
					if estPromptTokens < 1 {
						estPromptTokens = 1
					}
					stopReason, pErr = sess.promptStream(ctx, promptText, emitChunk)
				}
			}
			if pErr != nil {
				pool.Drop(sessionKey)
				upErr := mapACPErrorToUpstream(pErr)
				if outChars == 0 {
					signalReady(upErr)
					return
				}
				errChunk, _ := json.Marshal(map[string]any{
					"error": map[string]any{"message": pErr.Error(), "type": "acp_error"},
				})
				_, _ = fmt.Fprintf(pw, "data: %s\n\n", string(errChunk))
				_, _ = io.WriteString(pw, "data: [DONE]\n\n")
				return
			}
			signalReady(nil)
			sess.metaMu.Lock()
			sess.lastMsgCount = len(msgs)
			sess.lastMsgDigest = fullDigest
			sess.metaMu.Unlock()

			estCompTokens := outChars / 4
			if estCompTokens < 1 && outChars > 0 {
				estCompTokens = 1
			}
			if isResponses {
				if !respCreatedSent {
					createdEv := map[string]any{
						"type": "response.created",
						"response": map[string]any{
							"id":     reqID,
							"object": "response",
							"model":  model,
							"status": "in_progress",
						},
					}
					if b, mErr := json.Marshal(createdEv); mErr == nil {
						_, _ = fmt.Fprintf(pw, "event: response.created\ndata: %s\n\n", string(b))
					}
				}
				compEv := map[string]any{
					"type": "response.completed",
					"response": map[string]any{
						"id":     reqID,
						"object": "response",
						"model":  model,
						"status": "completed",
						"output": []map[string]any{
							{
								"type": "message",
								"role": "assistant",
								"content": []map[string]any{
									{"type": "output_text", "text": respTextBuf.String()},
								},
							},
						},
						"usage": map[string]any{
							"input_tokens":  estPromptTokens,
							"output_tokens": estCompTokens,
							"total_tokens":  estPromptTokens + estCompTokens,
						},
					},
				}
				if b, mErr := json.Marshal(compEv); mErr == nil {
					_, _ = fmt.Fprintf(pw, "event: response.completed\ndata: %s\n\n", string(b))
				}
				_, _ = io.WriteString(pw, "data: [DONE]\n\n")
				return
			}
			finalChunk := map[string]any{
				"id":      reqID,
				"object":  "chat.completion.chunk",
				"created": time.Now().Unix(),
				"model":   model,
				"choices": []map[string]any{
					{"index": 0, "delta": map[string]any{}, "finish_reason": stopReason},
				},
				"usage": map[string]any{
					"prompt_tokens":     estPromptTokens,
					"completion_tokens": estCompTokens,
					"total_tokens":      estPromptTokens + estCompTokens,
				},
			}
			if b, mErr := json.Marshal(finalChunk); mErr == nil {
				_, _ = fmt.Fprintf(pw, "data: %s\n\n", string(b))
			}
			_, _ = io.WriteString(pw, "data: [DONE]\n\n")
		}()

		if firstErr := <-firstEventCh; firstErr != nil {
			_ = pr.Close()
			return nil, firstErr
		}

		return &StreamOrJSON{
			StatusCode:  http.StatusOK,
			ContentType: "text/event-stream",
			IsStream:    true,
			Body:        pr,
		}, nil
	}

	var textBuf, thinkBuf strings.Builder
	collectChunk := func(kind, text string) {
		if kind == "thinking" {
			thinkBuf.WriteString(text)
		} else {
			textBuf.WriteString(text)
		}
	}
	stopReason, pErr := sess.promptStream(ctx, promptText, collectChunk)
	if pErr != nil && reused && textBuf.Len() == 0 && thinkBuf.Len() == 0 && ctx.Err() == nil && isRetryableACPPipeError(pErr) {
		pool.Drop(sessionKey)
		if freshSess, _, acqErr := pool.Acquire(ctx, sessionKey, model); acqErr == nil {
			sess = freshSess
			promptText = fullPrompt
			estPromptTokens = len(promptText) / 4
			if estPromptTokens < 1 {
				estPromptTokens = 1
			}
			stopReason, pErr = sess.promptStream(ctx, promptText, collectChunk)
		}
	}
	if pErr != nil {
		pool.Drop(sessionKey)
		return nil, mapACPErrorToUpstream(pErr)
	}
	sess.metaMu.Lock()
	sess.lastMsgCount = len(msgs)
	sess.lastMsgDigest = fullDigest
	sess.metaMu.Unlock()

	estCompTokens := (textBuf.Len() + thinkBuf.Len()) / 4
	if estCompTokens < 1 && (textBuf.Len()+thinkBuf.Len()) > 0 {
		estCompTokens = 1
	}

	var resp map[string]any
	if isResponses {
		resp = map[string]any{
			"id":     fmt.Sprintf("resp_acp_%d", time.Now().UnixNano()),
			"object": "response",
			"model":  model,
			"status": "completed",
			"output": []map[string]any{
				{
					"type": "message",
					"role": "assistant",
					"content": []map[string]any{
						{"type": "output_text", "text": textBuf.String()},
					},
				},
			},
			"usage": map[string]any{
				"input_tokens":  estPromptTokens,
				"output_tokens": estCompTokens,
				"total_tokens":  estPromptTokens + estCompTokens,
			},
		}
	} else {
		msgObj := map[string]any{
			"role":    "assistant",
			"content": textBuf.String(),
		}
		if thinkBuf.Len() > 0 {
			msgObj["reasoning_content"] = thinkBuf.String()
		}
		resp = map[string]any{
			"id":      fmt.Sprintf("chatcmpl-acp-%d", time.Now().UnixNano()),
			"object":  "chat.completion",
			"created": time.Now().Unix(),
			"model":   model,
			"choices": []map[string]any{
				{
					"index":         0,
					"message":       msgObj,
					"finish_reason": stopReason,
				},
			},
			"usage": map[string]any{
				"prompt_tokens":     estPromptTokens,
				"completion_tokens": estCompTokens,
				"total_tokens":      estPromptTokens + estCompTokens,
			},
		}
	}
	b, _ := json.Marshal(resp)
	return &StreamOrJSON{
		StatusCode:  http.StatusOK,
		ContentType: "application/json",
		JSONBody:    b,
		Usage: &TokenUsage{
			PromptTokens:     estPromptTokens,
			CompletionTokens: estCompTokens,
			TotalTokens:      estPromptTokens + estCompTokens,
		},
	}, nil
}
