package proxy

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/ala2524/anti/internal/apikey"
	"github.com/ala2524/anti/internal/provider"
)

type anthropicMessageReq struct {
	Model         string          `json:"model"`
	System        json.RawMessage `json:"system,omitempty"`
	Messages      []anthropicMsg  `json:"messages"`
	MaxTokens     int             `json:"max_tokens,omitempty"`
	Temperature   *float64        `json:"temperature,omitempty"`
	TopP          *float64        `json:"top_p,omitempty"`
	StopSequences []string        `json:"stop_sequences,omitempty"`
	Stream        bool            `json:"stream,omitempty"`
	Tools         []anthropicTool `json:"tools,omitempty"`
	ToolChoice    json.RawMessage `json:"tool_choice,omitempty"`
	Thinking      *struct {
		Type         string `json:"type"`
		BudgetTokens int    `json:"budget_tokens,omitempty"`
	} `json:"thinking,omitempty"`
}

type anthropicMsg struct {
	Role    string          `json:"role"`
	Content json.RawMessage `json:"content"`
}

type anthropicContentBlock struct {
	Type      string          `json:"type"`
	Text      string          `json:"text,omitempty"`
	Thinking  string          `json:"thinking,omitempty"`
	ID        string          `json:"id,omitempty"`
	Name      string          `json:"name,omitempty"`
	Input     json.RawMessage `json:"input,omitempty"`
	ToolUseID string          `json:"tool_use_id,omitempty"`
	Content   json.RawMessage `json:"content,omitempty"`
	IsError   bool            `json:"is_error,omitempty"`
	Source    *struct {
		Type      string `json:"type"`
		MediaType string `json:"media_type"`
		Data      string `json:"data"`
		URL       string `json:"url"`
	} `json:"source,omitempty"`
}

type anthropicTool struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	InputSchema json.RawMessage `json:"input_schema,omitempty"`
}

func (m *Manager) handleAnthropicMessages(w http.ResponseWriter, r *http.Request) {
	m.handleInference(w, r, "anthropic_messages", "/v1/messages")
}

func (m *Manager) handleAnthropicCountTokens(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAnthropicError(w, http.StatusMethodNotAllowed, "invalid_request_error", "POST bekleniyor")
		return
	}
	if _, err := m.authenticateRequest(r); err != nil {
		writeAnthropicPolicyOrRouterError(w, err)
		return
	}
	rawBody, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxProxyReqBytes))
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeAnthropicError(w, http.StatusRequestEntityTooLarge, "invalid_request_error", "request body exceeds 16 MiB limit")
			return
		}
		writeAnthropicError(w, http.StatusBadRequest, "invalid_request_error", err.Error())
		return
	}
	var req anthropicMessageReq
	if err := json.Unmarshal(rawBody, &req); err != nil {
		writeAnthropicError(w, http.StatusBadRequest, "invalid_request_error", err.Error())
		return
	}
	chars := len(req.System)
	for _, msg := range req.Messages {
		chars += len(msg.Content) + 12
	}
	for _, t := range req.Tools {
		chars += len(t.Name) + len(t.Description) + len(t.InputSchema) + 16
	}
	est := chars / 4
	if est < 1 {
		est = 1
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"input_tokens": est,
	})
}

func extractAnthropicSystemText(raw json.RawMessage) string {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var blocks []anthropicContentBlock
	if json.Unmarshal(raw, &blocks) == nil {
		var parts []string
		for _, b := range blocks {
			if strings.TrimSpace(b.Text) != "" {
				parts = append(parts, b.Text)
			}
		}
		return strings.Join(parts, "\n\n")
	}
	return ""
}

func extractToolResultText(raw json.RawMessage) string {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var blocks []anthropicContentBlock
	if json.Unmarshal(raw, &blocks) == nil {
		var parts []string
		for _, b := range blocks {
			switch {
			case b.Text != "":
				parts = append(parts, b.Text)
			case b.Type == "image" && b.Source != nil:
				if b.Source.URL != "" {
					parts = append(parts, "[image: "+b.Source.URL+"]")
				} else {
					parts = append(parts, "[image]")
				}
			case len(b.Content) > 0:
				if nested := extractToolResultText(b.Content); nested != "" {
					parts = append(parts, nested)
				}
			}
		}
		return strings.Join(parts, "\n")
	}
	return trimmed
}

// translateAnthropicToOpenAIChat converts an Anthropic /v1/messages JSON payload
// into a standard OpenAI /v1/chat/completions JSON payload so any anti provider or combo can serve it.
func translateAnthropicToOpenAIChat(raw []byte) ([]byte, string, bool, error) {
	var req anthropicMessageReq
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, "", false, err
	}

	var outMsgs []map[string]any
	if sys := extractAnthropicSystemText(req.System); sys != "" {
		outMsgs = append(outMsgs, map[string]any{
			"role":    "system",
			"content": sys,
		})
	}

	for _, msg := range req.Messages {
		role := strings.TrimSpace(msg.Role)
		if role == "" {
			role = "user"
		}
		var plain string
		if json.Unmarshal(msg.Content, &plain) == nil {
			outMsgs = append(outMsgs, map[string]any{
				"role":    role,
				"content": plain,
			})
			continue
		}

		var blocks []anthropicContentBlock
		if err := json.Unmarshal(msg.Content, &blocks); err != nil {
			outMsgs = append(outMsgs, map[string]any{
				"role":    role,
				"content": string(msg.Content),
			})
			continue
		}

		var textParts []string
		var contentParts []map[string]any
		hasImage := false
		var toolCalls []map[string]any
		var toolResults []map[string]any

		for _, b := range blocks {
			switch b.Type {
			case "text":
				if b.Text != "" {
					textParts = append(textParts, b.Text)
					contentParts = append(contentParts, map[string]any{
						"type": "text",
						"text": b.Text,
					})
				}
			case "image":
				if b.Source != nil {
					hasImage = true
					imgURL := b.Source.URL
					if imgURL == "" && b.Source.Data != "" {
						mt := b.Source.MediaType
						if mt == "" {
							mt = "image/png"
						}
						imgURL = "data:" + mt + ";base64," + b.Source.Data
					}
					if imgURL != "" {
						contentParts = append(contentParts, map[string]any{
							"type": "image_url",
							"image_url": map[string]any{
								"url": imgURL,
							},
						})
					}
				}
			case "tool_use":
				argsStr := strings.TrimSpace(string(b.Input))
				if argsStr == "" || argsStr == "null" {
					argsStr = "{}"
				}
				callID := b.ID
				if callID == "" {
					callID = fmt.Sprintf("call_%d", time.Now().UnixNano())
				}
				toolCalls = append(toolCalls, map[string]any{
					"id":   callID,
					"type": "function",
					"function": map[string]any{
						"name":      b.Name,
						"arguments": argsStr,
					},
				})
			case "tool_result":
				resText := extractToolResultText(b.Content)
				if b.IsError && resText != "" {
					resText = "[error] " + resText
				}
				toolResults = append(toolResults, map[string]any{
					"role":         "tool",
					"tool_call_id": b.ToolUseID,
					"content":      resText,
				})
			}
		}

		// Tool results become OpenAI role="tool" messages first.
		for _, tr := range toolResults {
			outMsgs = append(outMsgs, tr)
		}

		if role == "assistant" {
			if len(textParts) > 0 || len(toolCalls) > 0 {
				m := map[string]any{
					"role": "assistant",
				}
				if len(textParts) > 0 {
					m["content"] = strings.Join(textParts, "\n")
				} else {
					m["content"] = ""
				}
				if len(toolCalls) > 0 {
					m["tool_calls"] = toolCalls
				}
				outMsgs = append(outMsgs, m)
			}
		} else if hasImage {
			outMsgs = append(outMsgs, map[string]any{
				"role":    role,
				"content": contentParts,
			})
		} else if len(textParts) > 0 {
			outMsgs = append(outMsgs, map[string]any{
				"role":    role,
				"content": strings.Join(textParts, "\n"),
			})
		}
	}

	payload := map[string]any{
		"model":    req.Model,
		"messages": outMsgs,
		"stream":   req.Stream,
	}
	if req.Stream {
		payload["stream_options"] = map[string]any{"include_usage": true}
	}
	if req.MaxTokens > 0 {
		payload["max_tokens"] = req.MaxTokens
	}
	if req.Temperature != nil {
		payload["temperature"] = *req.Temperature
	}
	if req.TopP != nil {
		payload["top_p"] = *req.TopP
	}
	if len(req.StopSequences) > 0 {
		payload["stop"] = req.StopSequences
	}
	if len(req.Tools) > 0 {
		tools := make([]map[string]any, 0, len(req.Tools))
		for _, t := range req.Tools {
			var params any = map[string]any{"type": "object", "properties": map[string]any{}}
			if len(t.InputSchema) > 0 && strings.TrimSpace(string(t.InputSchema)) != "null" {
				var parsed any
				if json.Unmarshal(t.InputSchema, &parsed) == nil {
					params = parsed
				}
			}
			fn := map[string]any{
				"name":       t.Name,
				"parameters": params,
			}
			if t.Description != "" {
				fn["description"] = t.Description
			}
			tools = append(tools, map[string]any{
				"type":     "function",
				"function": fn,
			})
		}
		payload["tools"] = tools
	}
	if req.Thinking != nil && strings.EqualFold(strings.TrimSpace(req.Thinking.Type), "enabled") {
		effort := "medium"
		switch {
		case req.Thinking.BudgetTokens >= 16000:
			effort = "high"
		case req.Thinking.BudgetTokens > 0 && req.Thinking.BudgetTokens < 4000:
			effort = "low"
		}
		payload["reasoning_effort"] = effort
	}
	if len(req.ToolChoice) > 0 && strings.TrimSpace(string(req.ToolChoice)) != "null" {
		var tc struct {
			Type                   string `json:"type"`
			Name                   string `json:"name"`
			DisableParallelToolUse bool   `json:"disable_parallel_tool_use"`
		}
		if json.Unmarshal(req.ToolChoice, &tc) == nil {
			if tc.DisableParallelToolUse {
				payload["parallel_tool_calls"] = false
			}
			switch tc.Type {
			case "auto":
				payload["tool_choice"] = "auto"
			case "any":
				payload["tool_choice"] = "required"
			case "none":
				payload["tool_choice"] = "none"
			case "tool":
				if tc.Name != "" {
					payload["tool_choice"] = map[string]any{
						"type":     "function",
						"function": map[string]any{"name": tc.Name},
					}
				}
			}
		}
	}

	b, err := json.Marshal(payload)
	if err != nil {
		return nil, "", false, err
	}
	return b, req.Model, req.Stream, nil
}

func mapFinishReasonToAnthropic(reason string) string {
	switch strings.ToLower(strings.TrimSpace(reason)) {
	case "tool_calls", "function_call":
		return "tool_use"
	case "length", "max_tokens":
		return "max_tokens"
	case "stop_sequence":
		return "stop_sequence"
	case "stop", "":
		return "end_turn"
	default:
		return "end_turn"
	}
}

func writeAnthropicStreamOrJSON(w http.ResponseWriter, out *provider.StreamOrJSON, requestedModel string) *provider.TokenUsage {
	if out.IsStream && out.Body != nil {
		defer out.Body.Close()
		return translateOpenAISSEToAnthropicSSE(w, out.Body, out.StatusCode, requestedModel)
	}
	return translateOpenAIJSONToAnthropicJSON(w, out, requestedModel)
}

func translateOpenAIJSONToAnthropicJSON(w http.ResponseWriter, out *provider.StreamOrJSON, requestedModel string) *provider.TokenUsage {
	var parsed struct {
		ID      string `json:"id"`
		Model   string `json:"model"`
		Choices []struct {
			FinishReason string `json:"finish_reason"`
			Message      struct {
				Content          string `json:"content"`
				ReasoningContent string `json:"reasoning_content"`
				ToolCalls        []struct {
					ID       string `json:"id"`
					Function struct {
						Name      string `json:"name"`
						Arguments string `json:"arguments"`
					} `json:"function"`
				} `json:"tool_calls"`
			} `json:"message"`
		} `json:"choices"`
		Usage *struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(out.JSONBody, &parsed); err != nil {
		writeAnthropicError(w, http.StatusBadGateway, "api_error", "upstream response parse failed")
		return nil
	}

	msgID := parsed.ID
	if msgID == "" {
		msgID = fmt.Sprintf("msg_%d", time.Now().UnixNano())
	} else if !strings.HasPrefix(msgID, "msg_") {
		msgID = "msg_" + msgID
	}
	model := parsed.Model
	if model == "" {
		model = requestedModel
	}

	var content []map[string]any
	stopReason := "end_turn"
	if len(parsed.Choices) > 0 {
		ch := parsed.Choices[0]
		stopReason = mapFinishReasonToAnthropic(ch.FinishReason)
		if ch.Message.ReasoningContent != "" {
			content = append(content, map[string]any{
				"type":     "thinking",
				"thinking": ch.Message.ReasoningContent,
			})
		}
		if ch.Message.Content != "" {
			content = append(content, map[string]any{
				"type": "text",
				"text": ch.Message.Content,
			})
		}
		for _, tc := range ch.Message.ToolCalls {
			inputObj := map[string]any{}
			if strings.TrimSpace(tc.Function.Arguments) != "" {
				var p any
				if json.Unmarshal([]byte(tc.Function.Arguments), &p) == nil {
					if m, ok := p.(map[string]any); ok {
						inputObj = m
					} else if p != nil {
						inputObj = map[string]any{"value": p}
					}
				}
			}
			id := tc.ID
			if id == "" {
				id = fmt.Sprintf("toolu_%d", time.Now().UnixNano())
			}
			content = append(content, map[string]any{
				"type":  "tool_use",
				"id":    id,
				"name":  tc.Function.Name,
				"input": inputObj,
			})
		}
	}
	if len(content) == 0 {
		content = append(content, map[string]any{"type": "text", "text": ""})
	}

	var usage *provider.TokenUsage
	inTok, outTok := 0, 0
	if parsed.Usage != nil {
		inTok = parsed.Usage.PromptTokens
		outTok = parsed.Usage.CompletionTokens
		usage = &provider.TokenUsage{PromptTokens: inTok, CompletionTokens: outTok}
	}

	resp := map[string]any{
		"id":            msgID,
		"type":          "message",
		"role":          "assistant",
		"model":         model,
		"content":       content,
		"stop_reason":   stopReason,
		"stop_sequence": nil,
		"usage": map[string]any{
			"input_tokens":  inTok,
			"output_tokens": outTok,
		},
	}
	status := out.StatusCode
	if status <= 0 {
		status = http.StatusOK
	}
	writeJSON(w, status, resp)
	return usage
}

func writeAnthropicSSEEvent(w http.ResponseWriter, flusher http.Flusher, event string, payload any) {
	b, err := json.Marshal(payload)
	if err != nil {
		return
	}
	_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, string(b))
	if flusher != nil {
		flusher.Flush()
	}
}

func translateOpenAISSEToAnthropicSSE(w http.ResponseWriter, body io.Reader, statusCode int, requestedModel string) *provider.TokenUsage {
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	if statusCode <= 0 {
		statusCode = http.StatusOK
	}
	w.WriteHeader(statusCode)
	flusher, _ := w.(http.Flusher)

	msgID := fmt.Sprintf("msg_%d", time.Now().UnixNano())
	started := false
	nextBlockIdx := 0
	activeBlockIdx := -1
	activeBlockType := ""
	stopReason := "end_turn"
	var observed provider.TokenUsage

	type toolBlockState struct {
		index       int
		blockIdx    int
		id          string
		name        string
		pendingArgs strings.Builder
		started     bool
		closed      bool
	}
	toolBlocks := map[int]*toolBlockState{}
	var toolOrder []int
	activeToolIdx := -1

	ensureStarted := func(model string) {
		if started {
			return
		}
		started = true
		if model == "" {
			model = requestedModel
		}
		writeAnthropicSSEEvent(w, flusher, "message_start", map[string]any{
			"type": "message_start",
			"message": map[string]any{
				"id":            msgID,
				"type":          "message",
				"role":          "assistant",
				"model":         model,
				"content":       []any{},
				"stop_reason":   nil,
				"stop_sequence": nil,
				"usage": map[string]any{
					"input_tokens":  observed.PromptTokens,
					"output_tokens": 0,
				},
			},
		})
	}

	closeActiveBlock := func() {
		if activeBlockIdx >= 0 {
			writeAnthropicSSEEvent(w, flusher, "content_block_stop", map[string]any{
				"type":  "content_block_stop",
				"index": activeBlockIdx,
			})
			if activeBlockType == "tool_use" && activeToolIdx >= 0 {
				if tb := toolBlocks[activeToolIdx]; tb != nil {
					tb.closed = true
				}
				activeToolIdx = -1
			}
			activeBlockIdx = -1
			activeBlockType = ""
		}
	}

	startToolBlock := func(tb *toolBlockState) {
		if tb.started {
			return
		}
		closeActiveBlock()
		tb.blockIdx = nextBlockIdx
		nextBlockIdx++
		tb.started = true
		activeBlockIdx = tb.blockIdx
		activeBlockType = "tool_use"
		activeToolIdx = tb.index
		id := tb.id
		if id == "" {
			id = fmt.Sprintf("toolu_%d_%d", time.Now().UnixNano(), tb.index)
			tb.id = id
		}
		writeAnthropicSSEEvent(w, flusher, "content_block_start", map[string]any{
			"type":  "content_block_start",
			"index": tb.blockIdx,
			"content_block": map[string]any{
				"type":  "tool_use",
				"id":    tb.id,
				"name":  tb.name,
				"input": map[string]any{},
			},
		})
		if tb.pendingArgs.Len() > 0 {
			writeAnthropicSSEEvent(w, flusher, "content_block_delta", map[string]any{
				"type":  "content_block_delta",
				"index": tb.blockIdx,
				"delta": map[string]any{
					"type":         "input_json_delta",
					"partial_json": tb.pendingArgs.String(),
				},
			})
			tb.pendingArgs.Reset()
		}
	}

	flushPendingTools := func() {
		for _, tcIdx := range toolOrder {
			tb := toolBlocks[tcIdx]
			if tb == nil || tb.closed {
				continue
			}
			if !tb.started {
				startToolBlock(tb)
			} else if tb.pendingArgs.Len() > 0 && activeToolIdx == tcIdx {
				writeAnthropicSSEEvent(w, flusher, "content_block_delta", map[string]any{
					"type":  "content_block_delta",
					"index": tb.blockIdx,
					"delta": map[string]any{
						"type":         "input_json_delta",
						"partial_json": tb.pendingArgs.String(),
					},
				})
				tb.pendingArgs.Reset()
			}
			if activeToolIdx == tcIdx {
				closeActiveBlock()
			}
		}
	}

	var streamErrMsg string
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "" || data == "[DONE]" {
			continue
		}
		var chunk struct {
			ID    string `json:"id"`
			Model string `json:"model"`
			Error *struct {
				Message string `json:"message"`
				Type    string `json:"type"`
			} `json:"error"`
			Choices []struct {
				FinishReason string `json:"finish_reason"`
				Delta        struct {
					Content          string `json:"content"`
					ReasoningContent string `json:"reasoning_content"`
					ToolCalls        []struct {
						Index    int    `json:"index"`
						ID       string `json:"id"`
						Function struct {
							Name      string `json:"name"`
							Arguments string `json:"arguments"`
						} `json:"function"`
					} `json:"tool_calls"`
				} `json:"delta"`
			} `json:"choices"`
			Usage *struct {
				PromptTokens     int `json:"prompt_tokens"`
				CompletionTokens int `json:"completion_tokens"`
			} `json:"usage"`
		}
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			continue
		}
		if chunk.Error != nil && strings.TrimSpace(chunk.Error.Message) != "" {
			streamErrMsg = chunk.Error.Message
			break
		}
		if chunk.Usage != nil {
			if chunk.Usage.PromptTokens > 0 {
				observed.PromptTokens = chunk.Usage.PromptTokens
			}
			if chunk.Usage.CompletionTokens > 0 {
				observed.CompletionTokens = chunk.Usage.CompletionTokens
			}
		}
		if chunk.ID != "" && !started {
			if strings.HasPrefix(chunk.ID, "msg_") {
				msgID = chunk.ID
			} else {
				msgID = "msg_" + chunk.ID
			}
		}
		ensureStarted(chunk.Model)

		if len(chunk.Choices) == 0 {
			continue
		}
		ch := chunk.Choices[0]
		if ch.FinishReason != "" {
			stopReason = mapFinishReasonToAnthropic(ch.FinishReason)
		}

		if ch.Delta.ReasoningContent != "" {
			if activeBlockType != "thinking" {
				closeActiveBlock()
				activeBlockIdx = nextBlockIdx
				nextBlockIdx++
				activeBlockType = "thinking"
				writeAnthropicSSEEvent(w, flusher, "content_block_start", map[string]any{
					"type":  "content_block_start",
					"index": activeBlockIdx,
					"content_block": map[string]any{
						"type":     "thinking",
						"thinking": "",
					},
				})
			}
			writeAnthropicSSEEvent(w, flusher, "content_block_delta", map[string]any{
				"type":  "content_block_delta",
				"index": activeBlockIdx,
				"delta": map[string]any{
					"type":     "thinking_delta",
					"thinking": ch.Delta.ReasoningContent,
				},
			})
		}

		if ch.Delta.Content != "" {
			if activeBlockType != "text" {
				closeActiveBlock()
				activeBlockIdx = nextBlockIdx
				nextBlockIdx++
				activeBlockType = "text"
				writeAnthropicSSEEvent(w, flusher, "content_block_start", map[string]any{
					"type":  "content_block_start",
					"index": activeBlockIdx,
					"content_block": map[string]any{
						"type": "text",
						"text": "",
					},
				})
			}
			writeAnthropicSSEEvent(w, flusher, "content_block_delta", map[string]any{
				"type":  "content_block_delta",
				"index": activeBlockIdx,
				"delta": map[string]any{
					"type": "text_delta",
					"text": ch.Delta.Content,
				},
			})
		}

		for _, tc := range ch.Delta.ToolCalls {
			tb, ok := toolBlocks[tc.Index]
			if !ok {
				tb = &toolBlockState{
					index: tc.Index,
					id:    tc.ID,
					name:  tc.Function.Name,
				}
				toolBlocks[tc.Index] = tb
				toolOrder = append(toolOrder, tc.Index)
			} else {
				if tb.id == "" && tc.ID != "" {
					tb.id = tc.ID
				}
				if tb.name == "" && tc.Function.Name != "" {
					tb.name = tc.Function.Name
				}
			}
			if tb.closed {
				continue
			}
			// Stream the first/active tool block live once its name is known; buffer concurrent/interleaved indices cleanly.
			if !tb.started {
				if tc.Function.Arguments != "" {
					tb.pendingArgs.WriteString(tc.Function.Arguments)
				}
				if tb.name != "" && (activeBlockType != "tool_use" || activeToolIdx == tc.Index) {
					startToolBlock(tb)
				}
				continue
			}
			if activeToolIdx == tc.Index {
				if tc.Function.Arguments != "" {
					writeAnthropicSSEEvent(w, flusher, "content_block_delta", map[string]any{
						"type":  "content_block_delta",
						"index": tb.blockIdx,
						"delta": map[string]any{
							"type":         "input_json_delta",
							"partial_json": tc.Function.Arguments,
						},
					})
				}
			} else if tc.Function.Arguments != "" {
				tb.pendingArgs.WriteString(tc.Function.Arguments)
			}
		}
	}
	if streamErrMsg == "" {
		if scErr := scanner.Err(); scErr != nil {
			streamErrMsg = scErr.Error()
		}
	}

	if streamErrMsg != "" {
		ensureStarted(requestedModel)
		closeActiveBlock()
		writeAnthropicSSEEvent(w, flusher, "error", map[string]any{
			"type": "error",
			"error": map[string]any{
				"type":    "api_error",
				"message": streamErrMsg,
			},
		})
		if observed.PromptTokens == 0 && observed.CompletionTokens == 0 {
			return nil
		}
		return &observed
	}

	ensureStarted(requestedModel)
	closeActiveBlock()
	flushPendingTools()

	usageMap := map[string]any{
		"output_tokens": observed.CompletionTokens,
	}
	if observed.PromptTokens > 0 {
		usageMap["input_tokens"] = observed.PromptTokens
	}
	writeAnthropicSSEEvent(w, flusher, "message_delta", map[string]any{
		"type": "message_delta",
		"delta": map[string]any{
			"stop_reason":   stopReason,
			"stop_sequence": nil,
		},
		"usage": usageMap,
	})
	writeAnthropicSSEEvent(w, flusher, "message_stop", map[string]any{
		"type": "message_stop",
	})

	if observed.PromptTokens == 0 && observed.CompletionTokens == 0 {
		return nil
	}
	return &observed
}

func writeAnthropicError(w http.ResponseWriter, status int, errType, msg string) {
	if status <= 0 {
		status = http.StatusInternalServerError
	}
	if errType == "" {
		errType = "api_error"
	}
	writeJSON(w, status, map[string]any{
		"type": "error",
		"error": map[string]any{
			"type":    errType,
			"message": msg,
		},
	})
}

func writeAnthropicPolicyOrRouterError(w http.ResponseWriter, err error) {
	if pe, ok := err.(*apikey.PolicyError); ok && pe.RetryAfter > 0 {
		w.Header().Set("Retry-After", fmt.Sprintf("%d", int(pe.RetryAfter.Seconds())+1))
	}
	if upErr, ok := err.(*provider.UpstreamError); ok && upErr.RetryAfter > 0 {
		w.Header().Set("Retry-After", fmt.Sprintf("%d", int(upErr.RetryAfter.Seconds())+1))
	}
	status := policyStatusCode(err)
	errType := "api_error"
	switch status {
	case http.StatusUnauthorized:
		errType = "authentication_error"
	case http.StatusForbidden:
		errType = "permission_error"
	case http.StatusTooManyRequests:
		errType = "rate_limit_error"
	case http.StatusBadRequest:
		errType = "invalid_request_error"
	case http.StatusServiceUnavailable:
		errType = "overloaded_error"
	}
	writeAnthropicError(w, status, errType, err.Error())
}
