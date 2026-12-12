package proxy

import "testing"

func TestFastLaneDetectionAndSelection(t *testing.T) {
	// 1. Title generation without tools triggers fast-lane.
	titleBody := []byte(`{"model":"claude-opus-4-6-thinking","max_tokens":64,"messages":[{"role":"system","content":"Generate a short title (3-5 word title) for this chat."},{"role":"user","content":"Help me fix Go tests"}]}`)
	matched, reason := DetectFastLaneTask(titleBody)
	if !matched || reason != "title_generation" {
		t.Fatalf("expected title_generation fast-lane, got matched=%v reason=%q", matched, reason)
	}
	target, redirected := SelectFastLaneModel("antigravity", "claude-opus-4-6-thinking", []string{"claude-opus-4-6-thinking", "gemini-4-carbon-low"})
	if !redirected || target != "gemini-4-carbon-low" {
		t.Fatalf("expected redirect to gemini-4-carbon-low, got target=%q redirected=%v", target, redirected)
	}

	// 2. Agentic turn with tools NEVER triggers fast-lane (no silent downgrade).
	toolBody := []byte(`{"model":"claude-opus-4-6-thinking","tools":[{"type":"function","function":{"name":"read_file"}}],"messages":[{"role":"user","content":"generate a short title and edit main.go"}]}`)
	if m, _ := DetectFastLaneTask(toolBody); m {
		t.Fatal("expected tool-bearing request NOT to trigger fast-lane")
	}

	// 3. Normal coding request does NOT trigger fast-lane.
	codeBody := []byte(`{"model":"gemini-4-neon","messages":[{"role":"user","content":"Refactor internal/proxy/server.go"}]}`)
	if m, _ := DetectFastLaneTask(codeBody); m {
		t.Fatal("expected normal coding prompt NOT to trigger fast-lane")
	}

	// 4. Already-fast model is not redirected.
	if _, redir := SelectFastLaneModel("antigravity", "gemini-4-carbon-low", nil); redir {
		t.Fatal("expected already-fast model not to redirect")
	}
}

func TestFastLaneBlocksAndResponsesInput(t *testing.T) {
	// 1. Chat content array blocks trigger fast-lane.
	blockBody := []byte(`{"model":"gemini-4-hydrogen-high","max_tokens":64,"messages":[{"role":"user","content":[{"type":"text","text":"Please generate a short title for this conversation."}]}]}`)
	if matched, reason := DetectFastLaneTask(blockBody); !matched || reason != "title_generation" {
		t.Fatalf("expected block content title_generation fast-lane, got matched=%v reason=%q", matched, reason)
	}

	// 2. Responses API input + max_output_tokens triggers conversation_recap fast-lane.
	respBody := []byte(`{"model":"gpt-5.4","max_output_tokens":128,"input":[{"role":"user","content":[{"type":"input_text","text":"Provide a brief recap of what we decided."}]}]}`)
	if matched, reason := DetectFastLaneTask(respBody); !matched || reason != "conversation_recap" {
		t.Fatalf("expected responses input conversation_recap fast-lane, got matched=%v reason=%q", matched, reason)
	}
}
