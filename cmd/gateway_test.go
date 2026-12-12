package cmd

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ala2524/anti/internal/db"
)

func setupGatewayCLITestDB(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "cloud_accounts.db")
	t.Setenv("ANTI_DATA_DIR", dir)
	t.Setenv("ANTI_DB_PATH", dbPath)
	t.Setenv("AGM_DATA_DIR", "")
	t.Setenv("AGM_DB_PATH", "")
	t.Setenv("ANTIGRAVITY_AGENT_DIR", "")
	return dir
}

func runCLIForTest(t *testing.T, args ...string) string {
	t.Helper()
	var buf bytes.Buffer
	RootCmd.SetOut(&buf)
	RootCmd.SetErr(&buf)
	RootCmd.SetArgs(args)
	t.Cleanup(func() {
		RootCmd.SetOut(nil)
		RootCmd.SetErr(nil)
		RootCmd.SetArgs(nil)
	})
	if err := RootCmd.Execute(); err != nil {
		t.Fatalf("command %v failed: %v\noutput: %s", args, err, buf.String())
	}
	return buf.String()
}

func TestGatewayCLICommands(t *testing.T) {
	setupGatewayCLITestDB(t)

	presetsOut := runCLIForTest(t, "provider", "presets")
	if !strings.Contains(presetsOut, "codex") || !strings.Contains(presetsOut, "openrouter") {
		t.Fatalf("expected codex and openrouter in presets output: %s", presetsOut)
	}

	addOut := runCLIForTest(t, "provider", "add", "ollama", "--name", "local-ollama", "--models", "qwen2.5-coder")
	if !strings.Contains(addOut, "local-ollama") {
		t.Fatalf("unexpected provider add output: %s", addOut)
	}

	listOut := runCLIForTest(t, "provider", "list")
	if !strings.Contains(listOut, "local-ollama") {
		t.Fatalf("expected local-ollama in provider list: %s", listOut)
	}

	keyOut := runCLIForTest(t, "key", "create", "--name", "dev-cli", "--mode", "pinned", "--connection", "local-ollama", "--rpm", "15")
	if !strings.Contains(keyOut, "anti_sk_") || !strings.Contains(keyOut, "dev-cli") {
		t.Fatalf("unexpected key create output: %s", keyOut)
	}

	keyListOut := runCLIForTest(t, "key", "list")
	if !strings.Contains(keyListOut, "dev-cli") || !strings.Contains(keyListOut, "rpm=15") {
		t.Fatalf("unexpected key list output: %s", keyListOut)
	}

	pauseOut := runCLIForTest(t, "key", "pause", "dev-cli")
	if !strings.Contains(pauseOut, "duraklatıldı") {
		t.Fatalf("unexpected key pause output: %s", pauseOut)
	}

	resumeOut := runCLIForTest(t, "key", "resume", "dev-cli")
	if !strings.Contains(resumeOut, "etkinleştirildi") {
		t.Fatalf("unexpected key resume output: %s", resumeOut)
	}

	revokeOut := runCLIForTest(t, "key", "revoke", "dev-cli")
	if !strings.Contains(revokeOut, "iptal") {
		t.Fatalf("unexpected key revoke output: %s", revokeOut)
	}

	rmOut := runCLIForTest(t, "provider", "remove", "local-ollama", "-y")
	if !strings.Contains(rmOut, "silindi") {
		t.Fatalf("unexpected provider remove output: %s", rmOut)
	}
}

func TestComboCreateRoleSuffixParsing(t *testing.T) {
	setupGatewayCLITestDB(t)

	out := runCLIForTest(
		t,
		"combo", "create",
		"--name", "role-demo",
		"--steps", "codex/gpt-5.4:code,antigravity/gemini-4-carbon-low:fast",
	)
	if !strings.Contains(out, "combo/role-demo") {
		t.Fatalf("unexpected combo create output: %s", out)
	}
	rec, err := db.GetComboByIDOrName("role-demo")
	if err != nil {
		t.Fatalf("GetComboByIDOrName failed: %v", err)
	}
	if len(rec.Steps) != 2 || rec.Steps[0].Role != "code" || rec.Steps[1].Role != "fast" || rec.Steps[0].Model != "gpt-5.4" {
		t.Fatalf("unexpected parsed combo steps: %+v", rec.Steps)
	}
}
