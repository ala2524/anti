package proxy

import (
	"encoding/json"
	"os"
	"strings"
	"sync/atomic"
)

var fastLaneHitCount atomic.Int64

// FastLaneHits returns the total number of auxiliary requests routed to a fast/flash model.
func FastLaneHits() int64 {
	return fastLaneHitCount.Load()
}

// FastLaneEnabled reports whether Flash Fast-Lane routing is enabled globally and for the request.
func FastLaneEnabled(headerVal string) bool {
	if strings.EqualFold(strings.TrimSpace(os.Getenv("ANTI_FAST_LANE")), "0") ||
		strings.EqualFold(strings.TrimSpace(os.Getenv("ANTI_FAST_LANE")), "false") {
		return false
	}
	hv := strings.ToLower(strings.TrimSpace(headerVal))
	return hv != "off" && hv != "0" && hv != "false"
}

// DetectFastLaneTask inspects a canonical OpenAI chat/responses body to identify
// low-cost auxiliary harness tasks (title generation, recap, classifier) that should
// not consume flagship Pro/Claude/Opus quota. Never triggers when tools are attached.
func DetectFastLaneTask(rawBody []byte) (bool, string) {
	var parsed struct {
		MaxTokens       int `json:"max_tokens"`
		MaxOutputTokens int `json:"max_output_tokens"`
		Tools           []any `json:"tools"`
		Messages        []struct {
			Role    string `json:"role"`
			Content any    `json:"content"`
		} `json:"messages"`
		Input any `json:"input"`
	}
	if err := json.Unmarshal(rawBody, &parsed); err != nil {
		return false, ""
	}
	// Never divert agentic turns that include tool definitions.
	if len(parsed.Tools) > 0 {
		return false, ""
	}
	maxTok := parsed.MaxTokens
	if maxTok <= 0 {
		maxTok = parsed.MaxOutputTokens
	}
	var sysBuf, userBuf strings.Builder
	for _, m := range parsed.Messages {
		txt := extractTextAny(m.Content)
		if strings.TrimSpace(txt) == "" {
			continue
		}
		role := strings.ToLower(strings.TrimSpace(m.Role))
		if role == "system" || role == "developer" {
			sysBuf.WriteString(strings.ToLower(txt))
			sysBuf.WriteByte('\n')
		} else if role == "user" {
			userBuf.WriteString(strings.ToLower(txt))
			userBuf.WriteByte('\n')
		}
	}
	if parsed.Input != nil {
		switch inp := parsed.Input.(type) {
		case string:
			userBuf.WriteString(strings.ToLower(inp))
			userBuf.WriteByte('\n')
		case []any:
			for _, item := range inp {
				if m, ok := item.(map[string]any); ok {
					role, _ := m["role"].(string)
					var txt string
					if c, hasC := m["content"]; hasC {
						txt = extractTextAny(c)
					} else if t, hasT := m["text"].(string); hasT {
						txt = t
					}
					if strings.TrimSpace(txt) == "" {
						continue
					}
					lowRole := strings.ToLower(strings.TrimSpace(role))
					if lowRole == "system" || lowRole == "developer" {
						sysBuf.WriteString(strings.ToLower(txt))
						sysBuf.WriteByte('\n')
					} else {
						userBuf.WriteString(strings.ToLower(txt))
						userBuf.WriteByte('\n')
					}
				} else if s, ok := item.(string); ok {
					userBuf.WriteString(strings.ToLower(s))
					userBuf.WriteByte('\n')
				}
			}
		}
	}
	combined := sysBuf.String() + "\n" + userBuf.String()

	titleNeedles := []string{
		"write a concise title",
		"generate a short title",
		"generate a title",
		"3-5 word title",
		"title for this conversation",
		"title for this chat",
		"new conversation title",
	}
	for _, n := range titleNeedles {
		if strings.Contains(combined, n) {
			return true, "title_generation"
		}
	}

	recapNeedles := []string{
		"brief recap",
		"summarize this conversation",
		"summarize the conversation so far",
		"conversation summary",
	}
	for _, n := range recapNeedles {
		if strings.Contains(combined, n) && maxTok > 0 && maxTok <= 512 {
			return true, "conversation_recap"
		}
	}

	classifierNeedles := []string{
		"classify whether",
		"return only true or false",
		"output only json",
		"auto mode classifier",
	}
	for _, n := range classifierNeedles {
		if strings.Contains(combined, n) && maxTok > 0 && maxTok <= 256 {
			return true, "classifier"
		}
	}

	return false, ""
}

func isAlreadyFastModel(model string) bool {
	m := strings.ToLower(strings.TrimSpace(model))
	for _, k := range []string{"flash", "mini", "haiku", "carbon-low", "nano", "lite", "luna", "8b"} {
		if strings.Contains(m, k) {
			return true
		}
	}
	return false
}

// SelectFastLaneModel picks a fast/cheap model on the same provider when available.
func SelectFastLaneModel(providerID, requestedModel string, available []string) (string, bool) {
	if isAlreadyFastModel(requestedModel) {
		return requestedModel, false
	}
	// Prefer explicit fast models from the connection's model list first.
	for _, m := range available {
		if isAlreadyFastModel(m) {
			return m, true
		}
	}
	// Provider-specific sensible fast-lane defaults.
	switch strings.ToLower(strings.TrimSpace(providerID)) {
	case "antigravity":
		return "gemini-4-carbon-low", true
	case "codex":
		return "gpt-5.6-luna", true
	case "openai":
		return "gpt-4.1-mini", true
	case "xai":
		return "grok-3-mini", true
	default:
		return requestedModel, false
	}
}
