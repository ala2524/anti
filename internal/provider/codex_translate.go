package provider

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const defaultCodexInstructions = "You are a helpful coding assistant."

// ChatToCodexResponsesRequest converts an OpenAI /v1/chat/completions payload into
// a Codex /backend-api/codex/responses payload (forcing store=false and stream=true upstream).
func ChatToCodexResponsesRequest(rawBody []byte, overrideModel string) ([]byte, error) {
	var req map[string]any
	if err := json.Unmarshal(rawBody, &req); err != nil {
		return nil, fmt.Errorf("invalid chat completions JSON: %w", err)
	}
	model, _ := req["model"].(string)
	if strings.TrimSpace(overrideModel) != "" {
		model = overrideModel
	}
	model = strings.TrimSpace(model)
	if model == "" {
		model = "gpt-5.6-sol"
	}

	var instructionsParts []string
	if inst, ok := req["instructions"].(string); ok && strings.TrimSpace(inst) != "" {
		instructionsParts = append(instructionsParts, strings.TrimSpace(inst))
	}

	inputItems := make([]map[string]any, 0)
	if msgs, ok := req["messages"].([]any); ok {
		for _, rawMsg := range msgs {
			msg, ok := rawMsg.(map[string]any)
			if !ok {
				continue
			}
			role, _ := msg["role"].(string)
			role = strings.ToLower(strings.TrimSpace(role))

			switch role {
			case "system":
				txt := extractMessageText(msg["content"])
				if txt != "" {
					instructionsParts = append(instructionsParts, txt)
				}
			case "developer", "user":
				content := normalizeChatContentParts(msg["content"], "input_text")
				inputItems = append(inputItems, map[string]any{
					"type":    "message",
					"role":    role,
					"content": content,
				})
			case "assistant":
				txt := extractMessageText(msg["content"])
				if txt != "" {
					inputItems = append(inputItems, map[string]any{
						"type":    "message",
						"role":    "assistant",
						"content": []map[string]any{{"type": "output_text", "text": txt}},
					})
				}
				if toolCalls, ok := msg["tool_calls"].([]any); ok {
					for _, rawTC := range toolCalls {
						tc, ok := rawTC.(map[string]any)
						if !ok {
							continue
						}
						fn, _ := tc["function"].(map[string]any)
						callID, _ := tc["id"].(string)
						name, _ := fn["name"].(string)
						args, _ := fn["arguments"].(string)
						if name != "" {
							inputItems = append(inputItems, map[string]any{
								"type":      "function_call",
								"call_id":   callID,
								"name":      name,
								"arguments": args,
							})
						}
					}
				}
			case "tool":
				callID, _ := msg["tool_call_id"].(string)
				outText := extractMessageText(msg["content"])
				inputItems = append(inputItems, map[string]any{
					"type":    "function_call_output",
					"call_id": callID,
					"output":  outText,
				})
			}
		}
	}

	instructions := strings.Join(instructionsParts, "\n\n")
	if strings.TrimSpace(instructions) == "" {
		instructions = defaultCodexInstructions
	}

	out := map[string]any{
		"model":        model,
		"instructions": instructions,
		"input":        inputItems,
		"store":        false,
		"stream":       true,
	}

	if tools, ok := req["tools"].([]any); ok && len(tools) > 0 {
		if flat := flattenChatTools(tools); len(flat) > 0 {
			out["tools"] = flat
		}
	}
	if tc, ok := req["tool_choice"]; ok && tc != nil {
		if tcMap, isMap := tc.(map[string]any); isMap {
			if fn, hasFn := tcMap["function"].(map[string]any); hasFn {
				flatTC := map[string]any{"type": "function"}
				if name, _ := fn["name"].(string); name != "" {
					flatTC["name"] = name
				}
				out["tool_choice"] = flatTC
			} else {
				out["tool_choice"] = tc
			}
		} else {
			out["tool_choice"] = tc
		}
	}
	if ptc, ok := req["parallel_tool_calls"]; ok {
		out["parallel_tool_calls"] = ptc
	}
	if effort, ok := req["reasoning_effort"].(string); ok && strings.TrimSpace(effort) != "" {
		out["reasoning"] = map[string]any{"effort": strings.TrimSpace(effort)}
	} else if r, ok := req["reasoning"]; ok && r != nil {
		out["reasoning"] = r
	}

	return json.Marshal(out)
}

// NormalizeCodexResponsesRequest cleans a /v1/responses payload for Codex backend-api/codex/responses.
func NormalizeCodexResponsesRequest(rawBody []byte, overrideModel string) ([]byte, error) {
	var req map[string]any
	if err := json.Unmarshal(rawBody, &req); err != nil {
		return nil, fmt.Errorf("invalid responses JSON: %w", err)
	}
	if strings.TrimSpace(overrideModel) != "" {
		req["model"] = strings.TrimSpace(overrideModel)
	}
	if inst, _ := req["instructions"].(string); strings.TrimSpace(inst) == "" {
		req["instructions"] = defaultCodexInstructions
	}
	req["store"] = false
	req["stream"] = true

	// Normalize input: string -> message item, system -> developer, strip server item IDs.
	switch inp := req["input"].(type) {
	case string:
		req["input"] = []map[string]any{
			{"type": "message", "role": "user", "content": []map[string]any{{"type": "input_text", "text": inp}}},
		}
	case []any:
		cleaned := make([]any, 0, len(inp))
		for _, rawItem := range inp {
			item, ok := rawItem.(map[string]any)
			if !ok {
				continue
			}
			if typ, _ := item["type"].(string); typ == "item_reference" {
				continue
			}
			if role, _ := item["role"].(string); strings.EqualFold(role, "system") {
				item["role"] = "developer"
			}
			if id, _ := item["id"].(string); isCodexServerID(id) {
				delete(item, "id")
			}
			cleaned = append(cleaned, item)
		}
		req["input"] = cleaned
	}

	allowed := map[string]bool{
		"model": true, "input": true, "instructions": true, "tools": true,
		"tool_choice": true, "stream": true, "store": true, "reasoning": true,
		"service_tier": true, "include": true, "prompt_cache_key": true,
		"client_metadata": true, "text": true, "parallel_tool_calls": true,
	}
	filtered := map[string]any{}
	for k, v := range req {
		if allowed[k] {
			filtered[k] = v
		}
	}
	return json.Marshal(filtered)
}

func isCodexServerID(id string) bool {
	return strings.HasPrefix(id, "rs_") ||
		strings.HasPrefix(id, "fc_") ||
		strings.HasPrefix(id, "resp_") ||
		strings.HasPrefix(id, "msg_")
}

func extractMessageText(content any) string {
	switch c := content.(type) {
	case string:
		return c
	case []any:
		var sb strings.Builder
		for _, rawPart := range c {
			part, ok := rawPart.(map[string]any)
			if !ok {
				continue
			}
			if txt, ok := part["text"].(string); ok {
				sb.WriteString(txt)
			}
		}
		return sb.String()
	default:
		return ""
	}
}

func normalizeChatContentParts(content any, textPartType string) []map[string]any {
	switch c := content.(type) {
	case string:
		return []map[string]any{{"type": textPartType, "text": c}}
	case []any:
		out := make([]map[string]any, 0, len(c))
		for _, rawPart := range c {
			part, ok := rawPart.(map[string]any)
			if !ok {
				continue
			}
			typ, _ := part["type"].(string)
			switch typ {
			case "text", "input_text", "output_text":
				if txt, ok := part["text"].(string); ok {
					out = append(out, map[string]any{"type": textPartType, "text": txt})
				}
			case "image_url", "input_image":
				if imgURL, ok := part["image_url"].(string); ok && imgURL != "" {
					out = append(out, map[string]any{"type": "input_image", "image_url": imgURL})
				} else if obj, ok := part["image_url"].(map[string]any); ok {
					if u, _ := obj["url"].(string); u != "" {
						item := map[string]any{"type": "input_image", "image_url": u}
						if d, _ := obj["detail"].(string); d != "" {
							item["detail"] = d
						}
						out = append(out, item)
					}
				}
			}
		}
		if len(out) == 0 {
			return []map[string]any{{"type": textPartType, "text": ""}}
		}
		return out
	default:
		return []map[string]any{{"type": textPartType, "text": ""}}
	}
}

func flattenChatTools(tools []any) []map[string]any {
	var out []map[string]any
	for _, raw := range tools {
		t, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		typ, _ := t["type"].(string)
		if typ == "function" {
			if fn, ok := t["function"].(map[string]any); ok {
				name, _ := fn["name"].(string)
				if strings.TrimSpace(name) == "" {
					continue
				}
				flat := map[string]any{
					"type": "function",
					"name": name,
				}
				if desc, ok := fn["description"].(string); ok && desc != "" {
					flat["description"] = desc
				}
				if params, ok := fn["parameters"]; ok && params != nil {
					flat["parameters"] = params
				}
				if strict, ok := fn["strict"]; ok {
					flat["strict"] = strict
				}
				out = append(out, flat)
				continue
			}
		}
		if name, _ := t["name"].(string); name != "" {
			out = append(out, t)
		}
	}
	return out
}

// codexSSEToolCall tracks streaming function_call items by output index or item ID.
type codexSSEToolCall struct {
	Index     int
	ItemID    string
	CallID    string
	Name      string
	Arguments strings.Builder
}

// CollectCodexSSEResponse reads a Codex SSE stream and returns either a final Responses JSON object
// (when asChatCompletion is false) or an OpenAI /v1/chat/completions JSON object (when true).
func CollectCodexSSEResponse(body io.Reader, model string, asChatCompletion bool) ([]byte, *TokenUsage, error) {
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)

	var (
		respID        = fmt.Sprintf("chatcmpl_%d", time.Now().UnixNano())
		textBuf       strings.Builder
		toolOrder     []string
		toolsByItemID = map[string]*codexSSEToolCall{}
		completedResp map[string]any
		usage         *TokenUsage
	)

	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "" || data == "[DONE]" {
			continue
		}
		var ev map[string]any
		if json.Unmarshal([]byte(data), &ev) != nil {
			continue
		}
		evType, _ := ev["type"].(string)
		switch evType {
		case "error", "response.failed":
			return nil, nil, upstreamErrorFromSSEPayload(ev, data)
		case "response.output_text.delta":
			if delta, _ := ev["delta"].(string); delta != "" {
				textBuf.WriteString(delta)
			}
		case "response.output_item.added":
			if item, ok := ev["item"].(map[string]any); ok {
				if typ, _ := item["type"].(string); typ == "function_call" {
					itemID, _ := item["id"].(string)
					callID, _ := item["call_id"].(string)
					name, _ := item["name"].(string)
					args, _ := item["arguments"].(string)
					key := firstNonEmptyStr(itemID, callID, fmt.Sprintf("tc_%d", len(toolOrder)))
					tc := &codexSSEToolCall{
						Index:  len(toolOrder),
						ItemID: itemID,
						CallID: firstNonEmptyStr(callID, itemID),
						Name:   name,
					}
					tc.Arguments.WriteString(args)
					toolsByItemID[key] = tc
					toolOrder = append(toolOrder, key)
				}
			}
		case "response.function_call_arguments.delta":
			itemID, _ := ev["item_id"].(string)
			delta, _ := ev["delta"].(string)
			if tc, ok := toolsByItemID[itemID]; ok {
				tc.Arguments.WriteString(delta)
			}
		case "response.function_call_arguments.done":
			itemID, _ := ev["item_id"].(string)
			args, _ := ev["arguments"].(string)
			if tc, ok := toolsByItemID[itemID]; ok && args != "" && tc.Arguments.Len() == 0 {
				tc.Arguments.WriteString(args)
			}
		case "response.completed":
			if respObj, ok := ev["response"].(map[string]any); ok {
				completedResp = respObj
				if id, _ := respObj["id"].(string); id != "" {
					respID = id
				}
				if u := extractResponsesUsage(respObj["usage"]); u != nil {
					usage = u
				}
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, nil, err
	}

	if !asChatCompletion {
		if completedResp != nil {
			b, err := json.Marshal(completedResp)
			return b, usage, err
		}
		fallback := map[string]any{
			"id":          respID,
			"object":      "response",
			"model":       model,
			"status":      "completed",
			"output_text": textBuf.String(),
		}
		b, err := json.Marshal(fallback)
		return b, usage, err
	}

	msg := map[string]any{
		"role":    "assistant",
		"content": textBuf.String(),
	}
	finishReason := "stop"
	if len(toolOrder) > 0 {
		var tcs []map[string]any
		for _, key := range toolOrder {
			tc := toolsByItemID[key]
			tcs = append(tcs, map[string]any{
				"id":   tc.CallID,
				"type": "function",
				"function": map[string]any{
					"name":      tc.Name,
					"arguments": tc.Arguments.String(),
				},
			})
		}
		msg["tool_calls"] = tcs
		if textBuf.Len() == 0 {
			msg["content"] = nil
		}
		finishReason = "tool_calls"
	}

	out := map[string]any{
		"id":      respID,
		"object":  "chat.completion",
		"created": time.Now().Unix(),
		"model":   model,
		"choices": []map[string]any{
			{
				"index":         0,
				"message":       msg,
				"finish_reason": finishReason,
			},
		},
	}
	if usage != nil {
		out["usage"] = usage
	}
	b, err := json.Marshal(out)
	return b, usage, err
}

// StreamCodexSSEAsChatCompletions converts a Codex Responses SSE stream into an OpenAI Chat Completions SSE ReadCloser.
func StreamCodexSSEAsChatCompletions(upstream io.ReadCloser, model string) io.ReadCloser {
	pr, pw := io.Pipe()
	go func() {
		defer upstream.Close()
		defer pw.Close()

		scanner := bufio.NewScanner(upstream)
		scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)

		chatID := fmt.Sprintf("chatcmpl_%d", time.Now().UnixNano())
		created := time.Now().Unix()
		sentRole := false
		hasTools := false
		toolIndexByItem := map[string]int{}
		nextToolIdx := 0

		writeChunk := func(delta map[string]any, finishReason *string, usage *TokenUsage) bool {
			choice := map[string]any{
				"index": 0,
				"delta": delta,
			}
			if finishReason != nil {
				choice["finish_reason"] = *finishReason
			} else {
				choice["finish_reason"] = nil
			}
			chunk := map[string]any{
				"id":      chatID,
				"object":  "chat.completion.chunk",
				"created": created,
				"model":   model,
				"choices": []map[string]any{choice},
			}
			if usage != nil {
				chunk["usage"] = usage
			}
			b, err := json.Marshal(chunk)
			if err != nil {
				return true
			}
			_, wErr := fmt.Fprintf(pw, "data: %s\n\n", b)
			return wErr == nil
		}

		writeErr := false
		for scanner.Scan() {
			line := scanner.Text()
			if !strings.HasPrefix(line, "data:") {
				continue
			}
			data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
			if data == "" {
				continue
			}
			if data == "[DONE]" {
				break
			}
			var ev map[string]any
			if json.Unmarshal([]byte(data), &ev) != nil {
				continue
			}
			evType, _ := ev["type"].(string)
			switch evType {
			case "response.created":
				if resp, ok := ev["response"].(map[string]any); ok {
					if id, _ := resp["id"].(string); id != "" {
						chatID = id
					}
				}
				if !sentRole {
					sentRole = true
					if !writeChunk(map[string]any{"role": "assistant", "content": ""}, nil, nil) {
						writeErr = true
					}
				}
			case "response.reasoning_summary_text.delta":
				if !sentRole {
					sentRole = true
					if !writeChunk(map[string]any{"role": "assistant", "content": ""}, nil, nil) {
						writeErr = true
						break
					}
				}
				if delta, _ := ev["delta"].(string); delta != "" {
					if !writeChunk(map[string]any{"reasoning_content": delta}, nil, nil) {
						writeErr = true
					}
				}
			case "response.output_text.delta":
				if !sentRole {
					sentRole = true
					if !writeChunk(map[string]any{"role": "assistant", "content": ""}, nil, nil) {
						writeErr = true
						break
					}
				}
				if delta, _ := ev["delta"].(string); delta != "" {
					if !writeChunk(map[string]any{"content": delta}, nil, nil) {
						writeErr = true
					}
				}
			case "response.output_item.added":
				if item, ok := ev["item"].(map[string]any); ok {
					if typ, _ := item["type"].(string); typ == "function_call" {
						hasTools = true
						itemID, _ := item["id"].(string)
						callID, _ := item["call_id"].(string)
						name, _ := item["name"].(string)
						initArgs, _ := item["arguments"].(string)
						idx := nextToolIdx
						nextToolIdx++
						if itemID != "" {
							toolIndexByItem[itemID] = idx
						}
						if !sentRole {
							sentRole = true
							if !writeChunk(map[string]any{"role": "assistant"}, nil, nil) {
								writeErr = true
								break
							}
						}
						if !writeChunk(map[string]any{
							"tool_calls": []map[string]any{
								{
									"index": idx,
									"id":    firstNonEmptyStr(callID, itemID),
									"type":  "function",
									"function": map[string]any{
										"name":      name,
										"arguments": initArgs,
									},
								},
							},
						}, nil, nil) {
							writeErr = true
						}
					}
				}
			case "response.function_call_arguments.delta":
				itemID, _ := ev["item_id"].(string)
				delta, _ := ev["delta"].(string)
				idx, ok := toolIndexByItem[itemID]
				if !ok {
					idx = nextToolIdx
					nextToolIdx++
					if itemID != "" {
						toolIndexByItem[itemID] = idx
					}
				}
				if delta != "" {
					if !writeChunk(map[string]any{
						"tool_calls": []map[string]any{
							{
								"index": idx,
								"function": map[string]any{
									"arguments": delta,
								},
							},
						},
					}, nil, nil) {
						writeErr = true
					}
				}
			case "response.function_call_arguments.done":
				itemID, _ := ev["item_id"].(string)
				if _, ok := toolIndexByItem[itemID]; !ok {
					if args, _ := ev["arguments"].(string); args != "" {
						idx := nextToolIdx
						nextToolIdx++
						if itemID != "" {
							toolIndexByItem[itemID] = idx
						}
						if !writeChunk(map[string]any{
							"tool_calls": []map[string]any{
								{
									"index": idx,
									"function": map[string]any{
										"arguments": args,
									},
								},
							},
						}, nil, nil) {
							writeErr = true
						}
					}
				}
			case "error", "response.failed":
				upErr := upstreamErrorFromSSEPayload(ev, data)
				errPayload, _ := json.Marshal(map[string]any{
					"error": map[string]any{"message": upErr.Message, "type": upErr.Code},
				})
				if _, wErr := fmt.Fprintf(pw, "data: %s\n\n", errPayload); wErr != nil {
					writeErr = true
				}
			case "response.incomplete":
				reason := "length"
				if !writeChunk(map[string]any{}, &reason, nil) {
					writeErr = true
				}
			case "response.completed":
				var u *TokenUsage
				if resp, ok := ev["response"].(map[string]any); ok {
					u = extractResponsesUsage(resp["usage"])
				}
				reason := "stop"
				if hasTools {
					reason = "tool_calls"
				}
				if !writeChunk(map[string]any{}, &reason, u) {
					writeErr = true
				}
			}
			if writeErr {
				break
			}
		}
		if !writeErr {
			if scErr := scanner.Err(); scErr != nil {
				errPayload, _ := json.Marshal(map[string]any{
					"error": map[string]any{"message": scErr.Error(), "type": "stream_error"},
				})
				_, _ = fmt.Fprintf(pw, "data: %s\n\n", errPayload)
			}
			_, _ = io.WriteString(pw, "data: [DONE]\n\n")
		}
	}()
	return pr
}

func extractResponsesUsage(raw any) *TokenUsage {
	m, ok := raw.(map[string]any)
	if !ok || m == nil {
		return nil
	}
	inTok := int(toFloat(m["input_tokens"]))
	if inTok == 0 {
		inTok = int(toFloat(m["prompt_tokens"]))
	}
	outTok := int(toFloat(m["output_tokens"]))
	if outTok == 0 {
		outTok = int(toFloat(m["completion_tokens"]))
	}
	totTok := int(toFloat(m["total_tokens"]))
	if totTok == 0 {
		totTok = inTok + outTok
	}
	return &TokenUsage{
		PromptTokens:     inTok,
		CompletionTokens: outTok,
		TotalTokens:      totTok,
	}
}

func toFloat(v any) float64 {
	if f, ok := v.(float64); ok {
		return f
	}
	return 0
}

func firstNonEmptyStr(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// peekCodexSSEHandshake reads initial SSE handshake events until real user output begins or an in-stream
// error/overload event is encountered, returning either an UpstreamError or a reassembled ReadCloser.
func peekCodexSSEHandshake(rc io.ReadCloser) (io.ReadCloser, *UpstreamError) {
	var buf bytes.Buffer
	reader := bufio.NewReaderSize(rc, 64*1024)
	const maxHandshakeEvents = 64
	const maxHandshakeBytes = 512 * 1024

	for events := 0; events < maxHandshakeEvents && buf.Len() < maxHandshakeBytes; {
		line, err := reader.ReadString('\n')
		if line != "" {
			buf.WriteString(line)
			if strings.HasPrefix(line, "data:") {
				events++
				payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
				if payload != "" && payload != "[DONE]" {
					var ev map[string]any
					if json.Unmarshal([]byte(payload), &ev) == nil {
						typ, _ := ev["type"].(string)
						if typ == "response.output_text.delta" || typ == "response.function_call_arguments.delta" {
							return &combinedReadCloser{r: io.MultiReader(&buf, reader), c: rc}, nil
						}
						if typ == "error" || typ == "response.failed" {
							_ = rc.Close()
							return nil, upstreamErrorFromSSEPayload(ev, payload)
						}
					} else if upErr := detectCodexSSEError(payload); upErr != nil {
						_ = rc.Close()
						return nil, upErr
					}
				}
			}
		}
		if err != nil {
			if err == io.EOF {
				break
			}
			_ = rc.Close()
			return nil, &UpstreamError{
				ProviderID: "codex",
				StatusCode: http.StatusBadGateway,
				Code:       "sse_read_error",
				Message:    err.Error(),
			}
		}
	}
	return &combinedReadCloser{r: io.MultiReader(&buf, reader), c: rc}, nil
}

func detectCodexSSEError(payload string) *UpstreamError {
	var ev map[string]any
	if json.Unmarshal([]byte(payload), &ev) == nil {
		typ, _ := ev["type"].(string)
		if typ == "error" || typ == "response.failed" {
			return upstreamErrorFromSSEPayload(ev, payload)
		}
		return nil
	}
	low := strings.ToLower(payload)
	isOverload := strings.Contains(low, "server_is_overloaded") || strings.Contains(low, "service_unavailable_error")
	isCapacity := strings.Contains(low, "selected model is at capacity") || strings.Contains(low, "model_at_capacity")
	isLimit := strings.Contains(low, "rate_limit_exceeded") || strings.Contains(low, "usage_limit_reached")
	if !isOverload && !isCapacity && !isLimit {
		return nil
	}
	status := http.StatusServiceUnavailable
	if isLimit {
		status = http.StatusTooManyRequests
	}
	return &UpstreamError{
		ProviderID:      "codex",
		StatusCode:      status,
		Code:            "codex_sse_error",
		Message:         truncateMsg(payload, 240),
		Overloaded:      isOverload,
		Capacity:        isCapacity,
		AccountFallback: isOverload || isCapacity || isLimit,
	}
}

func upstreamErrorFromSSEPayload(ev map[string]any, raw string) *UpstreamError {
	low := strings.ToLower(raw)
	msg := ""
	if eObj, ok := ev["error"].(map[string]any); ok {
		msg, _ = eObj["message"].(string)
	}
	if msg == "" {
		msg, _ = ev["message"].(string)
	}
	if msg == "" {
		msg = truncateMsg(raw, 240)
	}
	isOverload := strings.Contains(low, "server_is_overloaded") || strings.Contains(low, "service_unavailable")
	isCapacity := strings.Contains(low, "capacity")
	isLimit := strings.Contains(low, "rate_limit") || strings.Contains(low, "usage_limit")
	status := http.StatusBadGateway
	if isLimit {
		status = http.StatusTooManyRequests
	} else if isOverload || isCapacity {
		status = http.StatusServiceUnavailable
	}
	return &UpstreamError{
		ProviderID:      "codex",
		StatusCode:      status,
		Code:            "codex_sse_error",
		Message:         msg,
		Overloaded:      isOverload,
		Capacity:        isCapacity,
		AccountFallback: isOverload || isCapacity || isLimit,
	}
}

func truncateMsg(s string, max int) string {
	s = strings.TrimSpace(s)
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}

type combinedReadCloser struct {
	r io.Reader
	c io.Closer
}

func (c *combinedReadCloser) Read(p []byte) (int, error) { return c.r.Read(p) }
func (c *combinedReadCloser) Close() error               { return c.c.Close() }
