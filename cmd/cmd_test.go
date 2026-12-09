package cmd

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"
	"github.com/ala2524/agyred/internal/aliases"
	"github.com/ala2524/agyred/internal/db"
	"github.com/ala2524/agyred/internal/paths"
	"github.com/ala2524/agyred/internal/target"
)

func isolateStoreEnv(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("ANTI_DATA_DIR", dir)
	t.Setenv("AGYRED_DATA_DIR", dir)
	t.Setenv("AGM_DATA_DIR", dir)
	t.Setenv("ANTIGRAVITY_AGENT_DIR", dir)
	t.Setenv("ANTI_DB_PATH", "")
	t.Setenv("AGYRED_DB_PATH", "")
	t.Setenv("AGM_DB_PATH", "")
	return dir
}

func executeRoot(t *testing.T, stdin string, args ...string) error {
	t.Helper()
	var outBuf, errBuf bytes.Buffer
	RootCmd.SetOut(&outBuf)
	RootCmd.SetErr(&errBuf)
	RootCmd.SetIn(strings.NewReader(stdin))
	RootCmd.SetArgs(args)
	t.Cleanup(func() {
		RootCmd.SetOut(nil)
		RootCmd.SetErr(nil)
		RootCmd.SetIn(nil)
		RootCmd.SetArgs(nil)
		RootCmd.SetContext(nil)
		watchCmd.SetContext(nil)
		_ = switchCmd.Flags().Set("target", "all")
		_ = autoSwitchCmd.Flags().Set("min", "50")
		_ = autoSwitchCmd.Flags().Set("model", "")
		_ = watchCmd.Flags().Set("interval", "10")
	})
	return RootCmd.Execute()
}

func TestShouldSkipStoreInitAndPersistentPreRunE(t *testing.T) {
	if !shouldSkipStoreInit(nil) {
		t.Fatal("expected nil command to skip store init")
	}

	// Ensure completion, help, version, and flags never create DB/key files.
	for _, argv := range [][]string{
		{"help"},
		{"help", "switch"},
		{"completion", "bash"},
		{"completion", "zsh"},
		{"completion", "fish"},
		{"completion", "powershell"},
		{"--help"},
		{"-h"},
		{"switch", "--help"},
		{"switch", "-h"},
		{"--version"},
		{"-v"},
		{cobra.ShellCompRequestCmd, ""},
		{cobra.ShellCompNoDescRequestCmd, ""},
	} {
		dir := isolateStoreEnv(t)
		if err := executeRoot(t, "", argv...); err != nil {
			t.Fatalf("executeRoot(%v) failed: %v", argv, err)
		}
		if _, err := os.Stat(paths.CloudAccountsDBPath()); !os.IsNotExist(err) {
			t.Fatalf("executeRoot(%v) unexpectedly created DB at %s", argv, dir)
		}
		if _, err := os.Stat(paths.MasterKeyPath()); !os.IsNotExist(err) {
			t.Fatalf("executeRoot(%v) unexpectedly created master key at %s", argv, dir)
		}
	}

	// Direct check for a hypothetical version command.
	vCmd := &cobra.Command{Use: "version"}
	if !shouldSkipStoreInit(vCmd) {
		t.Fatal("expected version command to skip store init")
	}

	// Normal command initializes the store.
	dir := isolateStoreEnv(t)
	if err := executeRoot(t, "", "list"); err != nil {
		t.Fatalf("executeRoot(list) failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, paths.DBName)); err != nil {
		t.Fatalf("expected list command to initialize DB: %v", err)
	}
}

func TestFindAccountPrefersExactAndRejectsEmpty(t *testing.T) {
	isolateStoreEnv(t)
	if err := db.EnsureStore(); err != nil {
		t.Fatal(err)
	}

	tok := &db.Token{AccessToken: "a", RefreshToken: "r", ExpiryTimestamp: time.Now().Add(time.Hour).Unix()}
	if err := db.UpsertAccount("alex@example.com", "Alex", "", tok, nil); err != nil {
		t.Fatal(err)
	}
	// Make notalex@example.com more recently used so substring-first would hit it.
	if err := db.UpsertAccount("notalex@example.com", "Not Alex", "", tok, nil); err != nil {
		t.Fatal(err)
	}
	if err := db.SetActive("notalex@example.com"); err != nil {
		t.Fatal(err)
	}

	if _, err := findAccount(""); err == nil {
		t.Fatal("expected error for empty pattern")
	}
	if _, err := findAccount("   "); err == nil {
		t.Fatal("expected error for whitespace pattern")
	}

	// Exact case-insensitive email must win over newer substring match.
	acc, err := findAccount("ALEX@example.com")
	if err != nil {
		t.Fatalf("findAccount exact failed: %v", err)
	}
	if acc.Email != "alex@example.com" {
		t.Fatalf("got %q, want alex@example.com", acc.Email)
	}

	// Partial match still works.
	acc, err = findAccount("notalex")
	if err != nil {
		t.Fatalf("findAccount partial failed: %v", err)
	}
	if acc.Email != "notalex@example.com" {
		t.Fatalf("got %q, want notalex@example.com", acc.Email)
	}

	// Alias resolution works.
	if err := aliases.Set("work", "alex@example.com"); err != nil {
		t.Fatal(err)
	}
	acc, err = findAccount("work")
	if err != nil {
		t.Fatalf("findAccount alias failed: %v", err)
	}
	if acc.Email != "alex@example.com" {
		t.Fatalf("got %q, want alex@example.com", acc.Email)
	}
}

func TestQuotaGroups(t *testing.T) {
	gp, gf, cl := quotaGroups(nil)
	if gp != "-" || gf != "-" || cl != "-" {
		t.Fatalf("got (%s, %s, %s), want (-, -, -)", gp, gf, cl)
	}

	q := &db.Quota{
		Models: map[string]db.ModelQuota{
			"gemini-2.5-pro":   {Percentage: 80},
			"gemini-2.5-pro-2": {Percentage: 45},
			"gemini-2.5-flash": {Percentage: 90},
			"claude-sonnet":    {Percentage: 60},
			"claude-opus":      {Percentage: 25},
		},
	}
	gp, gf, cl = quotaGroups(q)
	if gp != "45%" || gf != "90%" || cl != "25%" {
		t.Fatalf("got (%s, %s, %s), want (45%%, 90%%, 25%%)", gp, gf, cl)
	}
}

func TestAliasAndUnaliasValidation(t *testing.T) {
	isolateStoreEnv(t)

	if err := executeRoot(t, "", "alias", "  ", "a@example.com"); err == nil {
		t.Fatal("expected error for empty alias name")
	}
	if err := executeRoot(t, "", "alias", "work", "  "); err == nil {
		t.Fatal("expected error for empty alias email")
	}
	if err := executeRoot(t, "", "alias", "work", "a@example.com"); err != nil {
		t.Fatalf("alias set failed: %v", err)
	}
	if err := executeRoot(t, "", "alias"); err != nil {
		t.Fatalf("alias list failed: %v", err)
	}
	if got := resolve("work"); got != "a@example.com" {
		t.Fatalf("resolve(work) = %q, want a@example.com", got)
	}
	if err := executeRoot(t, "", "unalias", " "); err == nil {
		t.Fatal("expected error for empty unalias name")
	}
	if err := executeRoot(t, "", "unalias", "work"); err != nil {
		t.Fatalf("unalias failed: %v", err)
	}
	if err := executeRoot(t, "", "unalias", "work"); err == nil {
		t.Fatal("expected error when removing missing alias")
	}
}

func TestExportAndImportBackup(t *testing.T) {
	isolateStoreEnv(t)
	if err := db.EnsureStore(); err != nil {
		t.Fatal(err)
	}
	tok := &db.Token{AccessToken: "a", RefreshToken: "r", ExpiryTimestamp: time.Now().Add(time.Hour).Unix()}
	q := &db.Quota{Models: map[string]db.ModelQuota{"gemini-2.5-pro": {Percentage: 80}}}
	if err := db.UpsertAccount("backup@example.com", "Backup", "", tok, q); err != nil {
		t.Fatal(err)
	}

	if err := executeRoot(t, "", "export", "   "); err == nil {
		t.Fatal("expected error for empty export path")
	}
	if err := executeRoot(t, "", "import-backup", "   "); err == nil {
		t.Fatal("expected error for empty import path")
	}

	backupFile := filepath.Join(t.TempDir(), "backup.json")
	if err := executeRoot(t, "", "export", backupFile); err != nil {
		t.Fatalf("export failed: %v", err)
	}

	// Switch to a fresh isolated DB and import backup.
	isolateStoreEnv(t)
	if err := executeRoot(t, "", "import-backup", backupFile); err != nil {
		t.Fatalf("import-backup failed: %v", err)
	}
	accounts, err := db.ListAccounts()
	if err != nil {
		t.Fatal(err)
	}
	if len(accounts) != 1 || accounts[0].Email != "backup@example.com" {
		t.Fatalf("unexpected imported accounts: %+v", accounts)
	}
}

func TestAutoSwitchValidationAndModelCaseInsensitive(t *testing.T) {
	isolateStoreEnv(t)
	if err := db.EnsureStore(); err != nil {
		t.Fatal(err)
	}

	tok := &db.Token{AccessToken: "a", RefreshToken: "r", ExpiryTimestamp: time.Now().Add(time.Hour).Unix()}
	q := &db.Quota{Models: map[string]db.ModelQuota{"claude-sonnet": {Percentage: 85}}}
	if err := db.UpsertAccount("claude@example.com", "Claude", "", tok, q); err != nil {
		t.Fatal(err)
	}

	if err := executeRoot(t, "n\n", "auto-switch", "--min", "-1"); err == nil {
		t.Fatal("expected error for --min < 0")
	}
	if err := executeRoot(t, "n\n", "auto-switch", "--min", "101"); err == nil {
		t.Fatal("expected error for --min > 100")
	}
	if err := executeRoot(t, "n\n", "auto-switch", "--min", "90", "--model", "Claude"); err == nil {
		t.Fatal("expected error when no account meets threshold")
	}

	// Uppercase/mixed-case --model filter should match lowercase model keys; cancel via stdin.
	if err := executeRoot(t, "n\n", "auto-switch", "--min", "80", "--model", "Claude"); err != nil {
		t.Fatalf("auto-switch with mixed-case --model failed: %v", err)
	}
}

func TestWatchValidationAndCancel(t *testing.T) {
	isolateStoreEnv(t)

	if err := executeRoot(t, "", "watch", "--interval", "0"); err == nil {
		t.Fatal("expected error for --interval 0")
	}
	if err := executeRoot(t, "", "watch", "--interval", "-5"); err == nil {
		t.Fatal("expected error for --interval -5")
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	RootCmd.SetContext(nil)
	watchCmd.SetContext(nil)
	RootCmd.SetArgs([]string{"watch", "--interval", "60"})
	t.Cleanup(func() {
		RootCmd.SetArgs(nil)
		RootCmd.SetContext(nil)
		watchCmd.SetContext(nil)
		_ = watchCmd.Flags().Set("interval", "10")
	})

	done := make(chan error, 1)
	go func() {
		done <- RootCmd.ExecuteContext(ctx)
	}()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("watch with cancelled context returned error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("watch did not exit promptly on cancelled context")
	}
}

func TestRemoveConfirmation(t *testing.T) {
	isolateStoreEnv(t)
	if err := db.EnsureStore(); err != nil {
		t.Fatal(err)
	}
	tok := &db.Token{AccessToken: "a", RefreshToken: "r", ExpiryTimestamp: time.Now().Add(time.Hour).Unix()}
	if err := db.UpsertAccount("del@example.com", "Del", "", tok, nil); err != nil {
		t.Fatal(err)
	}

	// Cancel keeps the account.
	if err := executeRoot(t, "n\n", "remove", "del@example.com"); err != nil {
		t.Fatalf("remove cancel failed: %v", err)
	}
	if _, err := findAccount("del@example.com"); err != nil {
		t.Fatalf("account should remain after cancel: %v", err)
	}

	// Confirm ("yes") removes the account.
	if err := executeRoot(t, "yes\n", "remove", "del@example.com"); err != nil {
		t.Fatalf("remove confirm failed: %v", err)
	}
	if _, err := findAccount("del@example.com"); err == nil {
		t.Fatal("expected account to be removed")
	}
}

func TestDoctorChecks(t *testing.T) {
	isolateStoreEnv(t)
	if err := executeRoot(t, "", "doctor"); err != nil {
		t.Fatalf("doctor on healthy isolated store failed: %v", err)
	}

	// Point ANTI_DATA_DIR to an existing regular file so EnsureStore fails.
	filePath := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(filePath, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ANTI_DATA_DIR", filePath)
	t.Setenv("AGYRED_DATA_DIR", filePath)
	t.Setenv("AGM_DATA_DIR", filePath)
	t.Setenv("ANTIGRAVITY_AGENT_DIR", filePath)
	if err := doctorCmd.RunE(doctorCmd, nil); err == nil {
		t.Fatal("expected doctor to return error when data dir is a file")
	}
}

func TestRootCommandMetadataAndAliases(t *testing.T) {
	if RootCmd.Use != "anti" {
		t.Errorf("RootCmd.Use = %q, want %q", RootCmd.Use, "anti")
	}
	if len(RootCmd.Aliases) != 2 || RootCmd.Aliases[0] != "agyred" || RootCmd.Aliases[1] != "agm" {
		t.Errorf("RootCmd.Aliases = %v, want [agyred agm]", RootCmd.Aliases)
	}
	if !strings.HasPrefix(RootCmd.Short, "anti ") {
		t.Errorf("RootCmd.Short = %q, expected prefix 'anti '", RootCmd.Short)
	}
	if !strings.HasPrefix(RootCmd.Long, "anti ") {
		t.Errorf("RootCmd.Long = %q, expected prefix 'anti '", RootCmd.Long)
	}
	if !strings.Contains(RootCmd.UsageString(), "anti [command]") {
		t.Errorf("RootCmd.UsageString() missing 'anti [command]':\n%s", RootCmd.UsageString())
	}
}

func TestSwitchAccountToTargetGuards(t *testing.T) {
	if err := switchAccountToTarget(nil, target.All); err == nil {
		t.Fatal("expected error for nil account")
	}
	if err := switchAccountToTarget(&db.Account{Email: "x@example.com"}, target.Agy); err == nil {
		t.Fatal("expected error for nil token")
	}
}
