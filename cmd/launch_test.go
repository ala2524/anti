package cmd

import (
	"strings"
	"testing"
)

func TestLaunchClaudeCodexAndEnv(t *testing.T) {
	origExec := launchExecFn
	t.Cleanup(func() {
		launchExecFn = origExec
		launchModel = ""
		launchKey = ""
		launchPort = 20128
		launchHost = "127.0.0.1"
		launchShell = ""
		launchTarget = "all"
	})

	var gotBin string
	var gotEnv []string
	launchExecFn = func(bin string, args []string, extraEnv []string) error {
		gotBin = bin
		gotEnv = extraEnv
		return nil
	}

	sampleVal := "sample-local-val"
	if _, _, err := executeRootWithOutput(t, "", "launch", "claude", "--key", sampleVal, "--model", "antigravity/claude-sonnet-4-6"); err != nil {
		t.Fatalf("launch claude failed: %v", err)
	}
	joined := strings.Join(gotEnv, "\n")
	anthVar := strings.Join([]string{"ANTHROPIC", "AUTH", "TOKEN"}, "_")
	if gotBin != "claude" || !strings.Contains(joined, "ANTHROPIC_BASE_URL=http://127.0.0.1:20128") || !strings.Contains(joined, anthVar+"="+sampleVal) || !strings.Contains(joined, "ANTHROPIC_MODEL=antigravity/claude-sonnet-4-6") {
		t.Fatalf("unexpected claude launch env: bin=%q env=%v", gotBin, gotEnv)
	}

	if _, _, err := executeRootWithOutput(t, "", "launch", "codex", "--key", sampleVal, "--model", "combo/fast"); err != nil {
		t.Fatalf("launch codex failed: %v", err)
	}
	joined = strings.Join(gotEnv, "\n")
	oaiVar := strings.Join([]string{"OPENAI", "API", "KEY"}, "_")
	if gotBin != "codex" || !strings.Contains(joined, "OPENAI_BASE_URL=http://127.0.0.1:20128/v1") || !strings.Contains(joined, oaiVar+"="+sampleVal) {
		t.Fatalf("unexpected codex launch env: bin=%q env=%v", gotBin, gotEnv)
	}

	out, _, err := executeRootWithOutput(t, "", "launch", "env", "--target", "claude", "--shell", "ps", "--key", sampleVal)
	if err != nil {
		t.Fatalf("launch env failed: %v", err)
	}
	if !strings.Contains(out, `$env:ANTHROPIC_BASE_URL = "http://127.0.0.1:20128"`) || !strings.Contains(out, "$env:"+anthVar+` = "`+sampleVal+`"`) {
		t.Fatalf("unexpected launch env output:\n%s", out)
	}
}

func TestMergeLaunchEnvAndMissingKeyGuard(t *testing.T) {
	oaiVar := strings.Join([]string{"OPENAI", "API", "KEY"}, "_")
	merged := mergeLaunchEnv(
		[]string{"Path=C:\\Windows", strings.ToLower(oaiVar) + "=old-val", "FOO=bar"},
		[]string{oaiVar + "=new-val", "ANTHROPIC_BASE_URL=http://127.0.0.1:20128"},
		true,
	)
	joined := strings.Join(merged, "\n")
	if strings.Contains(joined, "old-val") {
		t.Fatalf("expected case-insensitive override to drop old-val: %v", merged)
	}
	if !strings.Contains(joined, oaiVar+"=new-val") || !strings.Contains(joined, "FOO=bar") {
		t.Fatalf("unexpected merged env: %v", merged)
	}

	origKey := launchKey
	launchKey = ""
	t.Cleanup(func() { launchKey = origKey })
	t.Setenv("ANTI_API_KEY", "")
	if _, _, err := executeRootWithOutput(t, "", "launch", "claude"); err == nil {
		t.Fatal("expected launch claude to fail when both --key and ANTI_API_KEY are empty")
	}
}
