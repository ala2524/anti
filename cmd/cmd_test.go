package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"
	"github.com/ala2524/anti/internal/aliases"
	"github.com/ala2524/anti/internal/api"
	"github.com/ala2524/anti/internal/db"
	"github.com/ala2524/anti/internal/device"
	"github.com/ala2524/anti/internal/paths"
	"github.com/ala2524/anti/internal/target"
	"github.com/ala2524/anti/internal/version"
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

func resetRootCmdState() {
	RootCmd.SetOut(nil)
	RootCmd.SetErr(nil)
	RootCmd.SetIn(nil)
	RootCmd.SetArgs(nil)
	RootCmd.SetContext(nil)
	watchCmd.SetContext(nil)
	for _, name := range []string{"help", "version"} {
		if f := RootCmd.Flags().Lookup(name); f != nil {
			_ = f.Value.Set("false")
			f.Changed = false
		}
	}
	for _, c := range RootCmd.Commands() {
		if f := c.Flags().Lookup("help"); f != nil {
			_ = f.Value.Set("false")
			f.Changed = false
		}
	}
	if f := RootCmd.PersistentFlags().Lookup("portable"); f != nil {
		_ = f.Value.Set("false")
		f.Changed = false
	}
	if f := RootCmd.PersistentFlags().Lookup("data-dir"); f != nil {
		_ = f.Value.Set("")
		f.Changed = false
	}
	flagPortable = false
	flagDataDir = ""
	_ = switchCmd.Flags().Set("target", "all")
	_ = switchCmd.Flags().Set("no-sync", "false")
	_ = switchCmd.Flags().Set("skip-device-check", "false")
	switchNoSync = false
	switchSkipDeviceCheck = false
	_ = verifyDeviceCmd.Flags().Set("check", "false")
	_ = verifyDeviceCmd.Flags().Set("json", "false")
	_ = verifyDeviceCmd.Flags().Set("force", "false")
	_ = verifyDeviceCmd.Flags().Set("no-import", "false")
	verifyCheckOnly = false
	verifyJSON = false
	verifyForce = false
	verifyNoImport = false
	_ = listCmd.Flags().Set("json", "false")
	_ = listCmd.Flags().Set("live", "false")
	_ = removeCmd.Flags().Set("yes", "false")
	_ = autoSwitchCmd.Flags().Set("min", "50")
	_ = autoSwitchCmd.Flags().Set("model", "")
	_ = autoSwitchCmd.Flags().Set("group", "all")
	_ = autoSwitchCmd.Flags().Set("prefer-tier", "true")
	_ = autoSwitchCmd.Flags().Set("yes", "false")
	autoSwitchGroup = "all"
	autoSwitchPreferTier = true
	_ = watchCmd.Flags().Set("interval", "60")
	watchInterval = 60
	_ = warmupCmd.Flags().Set("accounts", "")
	_ = warmupCmd.Flags().Set("group", "gemini")
	_ = warmupCmd.Flags().Set("delay", "60")
	_ = warmupCmd.Flags().Set("max", "3")
	_ = warmupCmd.Flags().Set("dry-run", "false")
	_ = warmupCmd.Flags().Set("yes", "false")
	warmupAccounts = ""
	warmupGroup = "gemini"
	warmupDelay = 60
	warmupMax = 3
	warmupDryRun = false
	warmupYes = false
	_ = loginCmd.Flags().Set("email", "")
	_ = loginCmd.Flags().Set("tier", "")
	loginEmailHint = ""
	loginTierTag = ""
	_ = registerCmd.Flags().Set("tier", "")
	_ = registerCmd.Flags().Set("name", "")
	registerTier = ""
	registerName = ""
	paths.SetPortableOverride(false)
	paths.SetDataDirOverride("")
}

func executeRootWithOutput(t *testing.T, stdin string, args ...string) (string, string, error) {
	t.Helper()
	resetRootCmdState()
	defer resetRootCmdState()
	t.Cleanup(resetRootCmdState)

	var outBuf, errBuf bytes.Buffer
	RootCmd.SetOut(&outBuf)
	RootCmd.SetErr(&errBuf)
	RootCmd.SetIn(strings.NewReader(stdin))
	RootCmd.SetArgs(args)
	err := RootCmd.Execute()
	return outBuf.String(), errBuf.String(), err
}

func executeRoot(t *testing.T, stdin string, args ...string) error {
	t.Helper()
	_, _, err := executeRootWithOutput(t, stdin, args...)
	return err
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
		{"version"},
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
	if err := executeRoot(t, "", "watch", "--interval", "30"); err == nil {
		t.Fatal("expected error for --interval < 60")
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

func TestVersionSubcommandAndFlag(t *testing.T) {
	origV, origC, origD := version.Version, version.Commit, version.BuildDate
	origRootV := RootCmd.Version
	t.Cleanup(func() {
		version.Version, version.Commit, version.BuildDate = origV, origC, origD
		RootCmd.Version = origRootV
	})

	version.Version = "v1.2.3"
	version.Commit = "abc1234"
	version.BuildDate = "2026-12-09T10:00:00Z"
	RootCmd.Version = version.String()

	out, _, err := executeRootWithOutput(t, "", "version")
	if err != nil {
		t.Fatalf("version subcommand failed: %v", err)
	}
	wantSub := "anti v1.2.3 (commit abc1234, built 2026-12-09T10:00:00Z)"
	if !strings.Contains(out, wantSub) {
		t.Fatalf("version output = %q, want substring %q", out, wantSub)
	}

	flagOut, _, err := executeRootWithOutput(t, "", "--version")
	if err != nil {
		t.Fatalf("--version failed: %v", err)
	}
	if !strings.Contains(flagOut, "anti version v1.2.3") {
		t.Fatalf("--version output = %q, want substring 'anti version v1.2.3'", flagOut)
	}
}

func TestGlobalDataDirAndPortableFlags(t *testing.T) {
	envDir := isolateStoreEnv(t)
	cliDir := filepath.Join(t.TempDir(), "cli-data")

	out, _, err := executeRootWithOutput(t, "", "--data-dir", cliDir, "init")
	if err != nil {
		t.Fatalf("--data-dir init failed: %v", err)
	}
	if !strings.Contains(out, "standard ("+cliDir+")") {
		t.Fatalf("init output missing standard mode for %s:\n%s", cliDir, out)
	}
	if _, err := os.Stat(filepath.Join(cliDir, paths.DBName)); err != nil {
		t.Fatalf("expected DB in --data-dir %s: %v", cliDir, err)
	}
	if _, err := os.Stat(filepath.Join(envDir, paths.DBName)); !os.IsNotExist(err) {
		t.Fatalf("did not expect DB in envDir %s when --data-dir was set", envDir)
	}

	statusOut, _, err := executeRootWithOutput(t, "", "--data-dir", cliDir, "status")
	if err != nil {
		t.Fatalf("--data-dir status failed: %v", err)
	}
	if !strings.Contains(statusOut, "standard ("+cliDir+")") {
		t.Fatalf("status output missing mode:\n%s", statusOut)
	}

	docOut, _, err := executeRootWithOutput(t, "", "--data-dir", cliDir, "doctor")
	if err != nil {
		t.Fatalf("--data-dir doctor failed: %v", err)
	}
	if !strings.Contains(docOut, "MODE: standard ("+cliDir+")") {
		t.Fatalf("doctor output missing MODE:\n%s", docOut)
	}

	// Test --portable flag with cleared data dir env vars.
	for _, k := range []string{"ANTI_DATA_DIR", "AGYRED_DATA_DIR", "AGM_DATA_DIR", "ANTIGRAVITY_AGENT_DIR"} {
		t.Setenv(k, "")
	}
	portDataDir := filepath.Join(paths.PortableRootDir(), "data")
	t.Cleanup(func() {
		_ = os.RemoveAll(portDataDir)
	})

	portOut, _, err := executeRootWithOutput(t, "", "--portable", "status")
	if err != nil {
		t.Fatalf("--portable status failed: %v", err)
	}
	if !strings.Contains(portOut, "portable ("+portDataDir+")") {
		t.Fatalf("--portable status output missing portable mode (%s):\n%s", portDataDir, portOut)
	}
}

func TestRemoveYesFlagAndAutoSwitchYesFlag(t *testing.T) {
	isolateStoreEnv(t)
	if err := db.EnsureStore(); err != nil {
		t.Fatal(err)
	}
	tok := &db.Token{AccessToken: "a", RefreshToken: "r", ExpiryTimestamp: time.Now().Add(time.Hour).Unix()}
	if err := db.UpsertAccount("yesrm@example.com", "YesRm", "", tok, nil); err != nil {
		t.Fatal(err)
	}
	if err := db.UpsertAccount("yesrm2@example.com", "YesRm2", "", tok, nil); err != nil {
		t.Fatal(err)
	}

	// -y removes without stdin confirmation.
	out, _, err := executeRootWithOutput(t, "", "remove", "-y", "yesrm@example.com")
	if err != nil {
		t.Fatalf("remove -y failed: %v", err)
	}
	if !strings.Contains(out, "Removed yesrm@example.com") {
		t.Fatalf("unexpected remove -y output: %q", out)
	}
	if _, err := findAccount("yesrm@example.com"); err == nil {
		t.Fatal("expected yesrm@example.com to be removed")
	}

	// --yes removes without stdin confirmation.
	if err := executeRoot(t, "", "remove", "--yes", "yesrm2@example.com"); err != nil {
		t.Fatalf("remove --yes failed: %v", err)
	}
	if _, err := findAccount("yesrm2@example.com"); err == nil {
		t.Fatal("expected yesrm2@example.com to be removed")
	}

	// auto-switch -y skips confirmation prompt and reaches switchAccountToTarget.
	if f := autoSwitchCmd.Flags().ShorthandLookup("y"); f == nil || f.Name != "yes" {
		t.Fatalf("expected -y/--yes flag on auto-switch")
	}
	backupFile := filepath.Join(t.TempDir(), "niltok.json")
	backupJSON := `[{"email":"nil-tok@example.com","name":"NilTok","token_json":"corrupt","quota_json":"{\"models\":{\"claude-sonnet\":{\"percentage\":90}}}"}]`
	if err := os.WriteFile(backupFile, []byte(backupJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ImportRawAccounts(backupFile); err != nil {
		t.Fatal(err)
	}
	// Without -y and empty stdin, auto-switch cancels cleanly.
	cancelOut, _, err := executeRootWithOutput(t, "", "auto-switch", "--min", "80")
	if err != nil {
		t.Fatalf("auto-switch cancel failed: %v", err)
	}
	if !strings.Contains(cancelOut, "Cancelled.") {
		t.Fatalf("expected Cancelled. without -y, got %q", cancelOut)
	}
	// With -y, confirmation is skipped and nil token error is returned.
	_, _, err = executeRootWithOutput(t, "", "auto-switch", "--min", "80", "-y")
	if err == nil || !strings.Contains(err.Error(), "could not decrypt token") {
		t.Fatalf("expected auto-switch -y to bypass prompt and fail on nil token, got: %v", err)
	}
}

func TestListCommandJSON(t *testing.T) {
	isolateStoreEnv(t)
	if err := db.EnsureStore(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		listJSON = false
	})

	// Empty store returns [].
	out, _, err := executeRootWithOutput(t, "", "list", "--json")
	if err != nil {
		t.Fatalf("list --json (empty) failed: %v", err)
	}
	if strings.TrimSpace(out) != "[]" {
		t.Fatalf("expected [] for empty store, got %q", out)
	}

	tok := &db.Token{
		AccessToken:     "tok-json",
		RefreshToken:    "ref-json",
		ExpiryTimestamp: time.Now().Add(time.Hour).Unix(),
	}
	future5h := time.Now().Add(3 * time.Hour).UTC().Format(time.RFC3339)
	futureWk := time.Now().Add(72 * time.Hour).UTC().Format(time.RFC3339)
	quota := &db.Quota{
		Models: map[string]db.ModelQuota{
			"gemini-2.5-pro":   {Percentage: 80, ResetTime: future5h},
			"gemini-2.5-flash": {Percentage: 60, ResetTime: future5h},
			"claude-sonnet-4":  {Percentage: 40, ResetTime: futureWk},
		},
		UsageGroups: []db.QuotaGroup{
			{
				Name: "Gemini Models",
				Buckets: []db.QuotaBucket{
					{ID: "gemini-weekly", Name: "Weekly Limit Remaining", Window: "weekly", RemainingPct: 13, UsedPct: 87, ResetTime: futureWk},
					{ID: "gemini-5h", Name: "Five Hour Limit Remaining", Window: "5h", RemainingPct: 59, UsedPct: 41, ResetTime: future5h},
				},
			},
		},
		UpdatedAt: time.Now().UTC().Format(time.RFC3339),
	}
	if err := db.UpsertAccount("json@example.com", "JSON User", "", tok, quota); err != nil {
		t.Fatal(err)
	}
	acc, err := db.FindAccount("json@example.com")
	if err != nil {
		t.Fatal(err)
	}
	_ = db.SetActiveForTarget(string(target.Agy), acc.ID)

	out, _, err = executeRootWithOutput(t, "", "list", "--json")
	if err != nil {
		t.Fatalf("list --json failed: %v", err)
	}
	var parsed []listAccountJSON
	if err := json.Unmarshal([]byte(out), &parsed); err != nil {
		t.Fatalf("invalid json output: %v\n%s", err, out)
	}
	if len(parsed) != 1 {
		t.Fatalf("expected 1 account, got %d", len(parsed))
	}
	got := parsed[0]
	if got.Email != "json@example.com" || !got.ActiveCLI || got.ActiveIDE {
		t.Fatalf("unexpected account identity/active flags: %+v", got)
	}
	if got.FiveHourRemainingPct == nil || *got.FiveHourRemainingPct != 59 || got.WeeklyRemainingPct == nil || *got.WeeklyRemainingPct != 13 {
		t.Fatalf("unexpected 5h/weekly remaining: 5h=%v weekly=%v", got.FiveHourRemainingPct, got.WeeklyRemainingPct)
	}
	if got.AvgRemainingPct == nil || *got.AvgRemainingPct != 36 || got.AvgUsedPct == nil || *got.AvgUsedPct != 64 {
		t.Fatalf("unexpected avg remaining/used from usage_groups: %v / %v", got.AvgRemainingPct, got.AvgUsedPct)
	}
	if got.FiveHourResetTime != future5h || got.WeeklyResetTime != futureWk || got.GeminiWeeklyResetTime != futureWk || !got.WeeklyStarted || !got.HasLiveUsage {
		t.Fatalf("unexpected reset breakdown in list --json: 5h=%q wk=%q gem=%q started=%v live=%v",
			got.FiveHourResetTime, got.WeeklyResetTime, got.GeminiWeeklyResetTime, got.WeeklyStarted, got.HasLiveUsage)
	}
	if len(got.Models) != 3 {
		t.Fatalf("expected 3 models, got %d", len(got.Models))
	}
	for _, m := range got.Models {
		if m.RemainingPct+m.UsedPct != 100 {
			t.Fatalf("expected remaining+used=100 for %s, got %d+%d", m.Name, m.RemainingPct, m.UsedPct)
		}
	}
}

func TestTierCommandAndListJSON(t *testing.T) {
	isolateStoreEnv(t)
	if err := db.EnsureStore(); err != nil {
		t.Fatal(err)
	}
	tok := &db.Token{
		AccessToken:     "tok-t",
		RefreshToken:    "ref-t",
		ExpiryTimestamp: time.Now().Add(time.Hour).Unix(),
	}
	if err := db.UpsertAccount("ultra@example.com", "Ultra", "", tok, nil); err != nil {
		t.Fatal(err)
	}

	// Set valid tier via CLI
	out, _, err := executeRootWithOutput(t, "", "tier", "ultra@example.com", "ultra")
	if err != nil {
		t.Fatalf("anti tier ultra failed: %v", err)
	}
	if !strings.Contains(out, "ultra") {
		t.Fatalf("unexpected tier output: %q", out)
	}

	// Verify tier appears in `anti list --json`
	listOut, _, err := executeRootWithOutput(t, "", "list", "--json")
	if err != nil {
		t.Fatalf("list --json failed: %v", err)
	}
	var parsed []listAccountJSON
	if err := json.Unmarshal([]byte(listOut), &parsed); err != nil {
		t.Fatalf("unmarshal list --json: %v", err)
	}
	if len(parsed) != 1 || parsed[0].Tier != "ultra" {
		t.Fatalf("expected tier=ultra in list --json, got %+v", parsed)
	}

	// Clear tier via CLI
	out, _, err = executeRootWithOutput(t, "", "tier", "ultra@example.com", "clear")
	if err != nil {
		t.Fatalf("anti tier clear failed: %v", err)
	}
	if !strings.Contains(out, "Cleared tier") {
		t.Fatalf("unexpected clear output: %q", out)
	}

	// Invalid tier fails
	if _, _, err := executeRootWithOutput(t, "", "tier", "ultra@example.com", "platinum"); err == nil {
		t.Fatal("expected error for invalid tier")
	}
}

func TestRegisterCommandPendingValidationAndSwitchGuard(t *testing.T) {
	isolateStoreEnv(t)
	if err := db.EnsureStore(); err != nil {
		t.Fatal(err)
	}

	out, _, err := executeRootWithOutput(t, "", "register", "--tier", "plus", "--name", "Havuz Hesap", "pool1@example.com", "pool2@example.com")
	if err != nil {
		t.Fatalf("anti register failed: %v", err)
	}
	if !strings.Contains(out, "Added pool1@example.com") || !strings.Contains(out, "Added pool2@example.com") {
		t.Fatalf("unexpected register output: %q", out)
	}

	// list --json reports logged_in=false, auth_state="pending_login", tier="plus"
	listOut, _, err := executeRootWithOutput(t, "", "list", "--json")
	if err != nil {
		t.Fatalf("list --json failed: %v", err)
	}
	var parsed []listAccountJSON
	if err := json.Unmarshal([]byte(listOut), &parsed); err != nil {
		t.Fatalf("unmarshal list --json: %v", err)
	}
	if len(parsed) != 2 {
		t.Fatalf("expected 2 registered accounts, got %d", len(parsed))
	}
	for _, a := range parsed {
		if a.LoggedIn || a.AuthState != "pending_login" || a.Tier != "plus" {
			t.Fatalf("unexpected pending json entry: %+v", a)
		}
	}

	// switch rejects pending account cleanly with login guidance
	if _, _, err := executeRootWithOutput(t, "", "switch", "pool1@example.com"); err == nil || !strings.Contains(err.Error(), "not logged in") {
		t.Fatalf("expected switch error for pending account, got %v", err)
	}

	// validate reports pending accounts without failing
	valOut, _, err := executeRootWithOutput(t, "", "validate")
	if err != nil {
		t.Fatalf("validate with pending accounts failed: %v\n%s", err, valOut)
	}
	if !strings.Contains(valOut, "pending login") || !strings.Contains(valOut, "Pending login: 2") {
		t.Fatalf("expected pending login summary in validate output, got %q", valOut)
	}
}

func TestAutoSwitchUsageGroupsCooldownAndPreferTier(t *testing.T) {
	isolateStoreEnv(t)
	if err := db.EnsureStore(); err != nil {
		t.Fatal(err)
	}
	tok := &db.Token{AccessToken: "a", RefreshToken: "r", ExpiryTimestamp: time.Now().Add(time.Hour).Unix()}

	// Account 1: Ultra, high Claude (90%) + low Gemini (10%)
	qUltra := &db.Quota{
		Models: map[string]db.ModelQuota{"gemini-2.5-pro": {Percentage: 100}},
		UsageGroups: []db.QuotaGroup{
			{Name: "Gemini Models", Buckets: []db.QuotaBucket{{Window: "weekly", RemainingPct: 10}, {Window: "5h", RemainingPct: 20}}},
			{Name: "Claude and GPT models", Buckets: []db.QuotaBucket{{Window: "weekly", RemainingPct: 90}, {Window: "5h", RemainingPct: 95}}},
		},
	}
	// Account 2: Plus, high Gemini (85%) + high Claude (85%), in cooldown!
	qCooldown := &db.Quota{
		Models: map[string]db.ModelQuota{"gemini-2.5-pro": {Percentage: 100}},
		UsageGroups: []db.QuotaGroup{
			{Name: "Gemini Models", Buckets: []db.QuotaBucket{{Window: "weekly", RemainingPct: 85}, {Window: "5h", RemainingPct: 90}}},
		},
	}
	// Account 3: Student, healthy Gemini (75%) + low Claude (15%)
	qStudent := &db.Quota{
		Models: map[string]db.ModelQuota{"gemini-2.5-pro": {Percentage: 100}},
		UsageGroups: []db.QuotaGroup{
			{Name: "Gemini Models", Buckets: []db.QuotaBucket{{Window: "weekly", RemainingPct: 75}, {Window: "5h", RemainingPct: 80}}},
			{Name: "Claude and GPT models", Buckets: []db.QuotaBucket{{Window: "weekly", RemainingPct: 15}, {Window: "5h", RemainingPct: 20}}},
		},
	}

	if err := db.UpsertAccount("ultra@example.com", "U", "", tok, qUltra); err != nil {
		t.Fatal(err)
	}
	_ = db.UpdateAccountTier("ultra@example.com", "ultra")

	if err := db.UpsertAccount("cooled@example.com", "C", "", tok, qCooldown); err != nil {
		t.Fatal(err)
	}
	_ = db.UpdateAccountTier("cooled@example.com", "pro")
	_ = db.SetAccountCooldown("cooled@example.com", time.Now().Add(10*time.Minute).Unix())

	if err := db.UpsertAccount("student@example.com", "S", "", tok, qStudent); err != nil {
		t.Fatal(err)
	}
	_ = db.UpdateAccountTier("student@example.com", "student")

	// --group gemini must skip cooled@example.com AND ultra@example.com (10% < 60%) -> picks student@example.com (75%)
	outGem, _, err := executeRootWithOutput(t, "n\n", "auto-switch", "--group", "gemini", "--min", "60")
	if err != nil {
		t.Fatalf("auto-switch --group gemini failed: %v", err)
	}
	if !strings.Contains(outGem, "student@example.com") {
		t.Fatalf("expected student@example.com for gemini group, got: %q", outGem)
	}

	// --group claude picks ultra@example.com (90%)
	outClaude, _, err := executeRootWithOutput(t, "n\n", "auto-switch", "--group", "claude", "--min", "60")
	if err != nil {
		t.Fatalf("auto-switch --group claude failed: %v", err)
	}
	if !strings.Contains(outClaude, "ultra@example.com") {
		t.Fatalf("expected ultra@example.com for claude group, got: %q", outClaude)
	}
}

func TestWarmupDryRunPacingFailFastAndRestore(t *testing.T) {
	isolateStoreEnv(t)
	if err := db.EnsureStore(); err != nil {
		t.Fatal(err)
	}

	origRead := warmupReadCredFn
	origWrite := warmupWriteCredFn
	origVal := warmupValidateFn
	origFetch := warmupFetchUsageFn
	origPick := warmupPickModelFn
	origPrompt := warmupPromptFn
	origSleep := warmupSleepFn
	origDevCheck := deviceCheckFn
	t.Cleanup(func() {
		warmupReadCredFn = origRead
		warmupWriteCredFn = origWrite
		warmupValidateFn = origVal
		warmupFetchUsageFn = origFetch
		warmupPickModelFn = origPick
		warmupPromptFn = origPrompt
		warmupSleepFn = origSleep
		deviceCheckFn = origDevCheck
	})
	deviceCheckFn = func(context.Context) device.Status {
		return device.Status{AgyInstalled: true, CLIAuthenticated: true, CredStorePresent: true, DeviceStatePresent: true, Verified: true}
	}

	tok := &db.Token{AccessToken: "orig-acc", RefreshToken: "orig-ref", ExpiryTimestamp: time.Now().Add(time.Hour).Unix()}
	futureReset := time.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339)

	// Unstarted Ultra & Student + already-started Pro + pending + cooldown
	_ = db.UpsertAccount("orig@example.com", "Orig", "", tok, &db.Quota{
		Models:      map[string]db.ModelQuota{},
		UsageGroups: []db.QuotaGroup{{Name: "Gemini Models", Buckets: []db.QuotaBucket{{Window: "weekly", RemainingPct: 50, ResetTime: futureReset}}}},
	})
	origAcc, _ := db.FindAccount("orig@example.com")
	_ = db.SetActiveForTarget(string(target.Agy), origAcc.ID)

	_ = db.UpsertAccount("ultra-unstarted@example.com", "Ultra", "", &db.Token{AccessToken: "u-acc", RefreshToken: "u-ref", ExpiryTimestamp: time.Now().Add(time.Hour).Unix()}, nil)
	_ = db.UpdateAccountTier("ultra-unstarted@example.com", "ultra")

	_ = db.UpsertAccount("student-unstarted@example.com", "Student", "", &db.Token{AccessToken: "s-acc", RefreshToken: "s-ref", ExpiryTimestamp: time.Now().Add(time.Hour).Unix()}, nil)
	_ = db.UpdateAccountTier("student-unstarted@example.com", "student")

	_ = db.UpsertAccount("cooled-unstarted@example.com", "Cooled", "", &db.Token{AccessToken: "c-acc", RefreshToken: "c-ref", ExpiryTimestamp: time.Now().Add(time.Hour).Unix()}, nil)
	_ = db.SetAccountCooldown("cooled-unstarted@example.com", time.Now().Add(10*time.Minute).Unix())

	_, _ = db.AddPendingAccount("pending@example.com", "pro", "")

	// 1. Rejects delay < 30s and --max out of 1..50 bounds
	if _, _, err := executeRootWithOutput(t, "", "warmup", "--delay", "15", "--dry-run"); err == nil {
		t.Fatal("expected error for --delay < 30")
	}
	if _, _, err := executeRootWithOutput(t, "", "warmup", "--max", "0", "--dry-run"); err == nil {
		t.Fatal("expected error for --max 0")
	}
	if _, _, err := executeRootWithOutput(t, "", "warmup", "--max", "51", "--dry-run"); err == nil {
		t.Fatal("expected error for --max 51")
	}
	if _, _, err := executeRootWithOutput(t, "", "warmup", "--max", "25", "--dry-run"); err != nil {
		t.Fatalf("expected --max 25 to succeed, got: %v", err)
	}

	// 2. --dry-run lists ultra-unstarted & student-unstarted in tier order, skipping cooled/pending/orig
	dryOut, _, err := executeRootWithOutput(t, "", "warmup", "--dry-run", "--max", "2")
	if err != nil {
		t.Fatalf("warmup --dry-run failed: %v", err)
	}
	idxUltra := strings.Index(dryOut, "ultra-unstarted@example.com")
	idxStudent := strings.Index(dryOut, "student-unstarted@example.com")
	if idxUltra < 0 || idxStudent < 0 || idxUltra > idxStudent {
		t.Fatalf("expected ultra before student in dry-run output:\n%s", dryOut)
	}
	if strings.Contains(dryOut, "cooled-unstarted") || strings.Contains(dryOut, "pending@") || strings.Contains(dryOut, "orig@") {
		t.Fatalf("dry-run unexpectedly included ineligible accounts:\n%s", dryOut)
	}

	// 3. Real run with mocked hooks: prompts ultra-unstarted, sleeps, skips student because live pre-check shows active, restores orig cred.
	var written []string
	var prompts []string
	var slept time.Duration
	fetchSeq := 0
	warmupReadCredFn = func() (*db.Token, error) { return tok, nil }
	warmupWriteCredFn = func(t *db.Token) error {
		written = append(written, t.AccessToken)
		return nil
	}
	warmupValidateFn = func(a *db.Account) (bool, bool, error) { return true, false, nil }
	warmupPickModelFn = func(ctx context.Context, group string) string { return "gemini-4-carbon-low" }
	warmupSleepFn = func(ctx context.Context, d time.Duration) error {
		slept = d
		return nil
	}
	warmupFetchUsageFn = func(ctx context.Context) ([]db.QuotaGroup, error) {
		fetchSeq++
		switch fetchSeq {
		case 1: // pre-check ultra -> not started
			return []db.QuotaGroup{{Name: "Gemini Models", Buckets: []db.QuotaBucket{{Window: "weekly", RemainingPct: 100}}}}, nil
		case 2: // post-check ultra -> started!
			return []db.QuotaGroup{{Name: "Gemini Models", Buckets: []db.QuotaBucket{{Window: "weekly", RemainingPct: 99, ResetTime: futureReset}}}}, nil
		default: // pre-check student -> already started on server -> skip prompt!
			return []db.QuotaGroup{{Name: "Gemini Models", Buckets: []db.QuotaBucket{{Window: "weekly", RemainingPct: 95, ResetTime: futureReset}}}}, nil
		}
	}
	warmupPromptFn = func(ctx context.Context, model, prompt string) (string, error) {
		prompts = append(prompts, model)
		return "OK", nil
	}

	out, _, err := executeRootWithOutput(t, "", "warmup", "--delay", "30", "--max", "2", "--yes")
	if err != nil {
		t.Fatalf("warmup execution failed: %v\n%s", err, out)
	}
	if len(prompts) != 1 || prompts[0] != "gemini-4-carbon-low" {
		t.Fatalf("expected exactly 1 prompt using gemini-4-carbon-low, got %v", prompts)
	}
	if slept != 30*time.Second {
		t.Fatalf("expected 30s sleep between accounts, got %v", slept)
	}
	if len(written) == 0 || written[len(written)-1] != "orig-acc" {
		t.Fatalf("expected original CLI credential restored last, got written=%v", written)
	}

	// Verify DB saved weekly reset time for ultra-unstarted
	uReloaded, _ := db.FindAccount("ultra-unstarted@example.com")
	if uReloaded.Quota == nil || !api.GroupWeeklyStarted(uReloaded.Quota.UsageGroups, "gemini") {
		t.Fatalf("expected weekly cycle persisted in DB for ultra-unstarted, got %+v", uReloaded.Quota)
	}

	// 4. Fail-fast on 429 marks cooldown and restores orig cred
	_ = db.UpsertAccount("rate429@example.com", "Rate429", "", &db.Token{AccessToken: "r-acc", RefreshToken: "r-ref", ExpiryTimestamp: time.Now().Add(time.Hour).Unix()}, nil)
	written = nil
	warmupFetchUsageFn = func(ctx context.Context) ([]db.QuotaGroup, error) {
		return []db.QuotaGroup{{Name: "Gemini Models", Buckets: []db.QuotaBucket{{Window: "weekly", RemainingPct: 100}}}}, nil
	}
	warmupPromptFn = func(ctx context.Context, model, prompt string) (string, error) {
		return "HTTP 429 rate limit", fmt.Errorf("exit status 1")
	}
	if _, _, err := executeRootWithOutput(t, "", "warmup", "--accounts", "rate429@example.com", "--yes"); err == nil || !strings.Contains(err.Error(), "rate limit") {
		t.Fatalf("expected fail-fast rate limit error, got: %v", err)
	}
	rReloaded, _ := db.FindAccount("rate429@example.com")
	if !rReloaded.IsInCooldown() {
		t.Fatal("expected cooldown set on rate429 after 429")
	}
	if len(written) == 0 || written[len(written)-1] != "orig-acc" {
		t.Fatalf("expected original CLI credential restored after fail-fast, got %v", written)
	}

	// 5. Fail-fast on 403 / suspension marks account as blocked (NOT reauth_required) and restores orig cred
	_ = db.UpsertAccount("susp403@example.com", "Susp403", "", &db.Token{AccessToken: "s-acc", RefreshToken: "s-ref", ExpiryTimestamp: time.Now().Add(time.Hour).Unix()}, nil)
	written = nil
	warmupPromptFn = func(ctx context.Context, model, prompt string) (string, error) {
		return "Your account access has been suspended. You can appeal.", fmt.Errorf("exit status 1")
	}
	if _, _, err := executeRootWithOutput(t, "", "warmup", "--accounts", "susp403@example.com", "--yes"); err == nil || !strings.Contains(err.Error(), "suspended/blocked") {
		t.Fatalf("expected fail-fast suspended/blocked error, got: %v", err)
	}
	sReloaded, _ := db.FindAccount("susp403@example.com")
	if sReloaded.Status != "blocked" {
		t.Fatalf("expected status=blocked on suspended warmup prompt, got %q (reason=%q)", sReloaded.Status, sReloaded.StatusReason)
	}
	if len(written) == 0 || written[len(written)-1] != "orig-acc" {
		t.Fatalf("expected original CLI credential restored after blocked fail-fast, got %v", written)
	}

	// 6. Score places blocked strictly below reauth_required and anti unblock clears it
	_, _, scoreBlk := computeOptimalAccountScore(sReloaded, "all", "", time.Now())
	_, _, scoreReauth := computeOptimalAccountScore(&db.Account{Email: "r@example.com", Status: "reauth_required"}, "all", "", time.Now())
	if scoreBlk >= scoreReauth {
		t.Fatalf("expected blocked score (%.1f) < reauth_required score (%.1f)", scoreBlk, scoreReauth)
	}
	if _, _, err := executeRootWithOutput(t, "", "unblock", "susp403@example.com"); err != nil {
		t.Fatalf("anti unblock failed: %v", err)
	}
	sUnblocked, _ := db.FindAccount("susp403@example.com")
	if sUnblocked.Status != "active" {
		t.Fatalf("expected status=active after unblock, got %q", sUnblocked.Status)
	}
	if _, _, err := executeRootWithOutput(t, "", "block", "susp403@example.com", "--reason", "manual test"); err != nil {
		t.Fatalf("anti block failed: %v", err)
	}
	sBlockedAgain, _ := db.FindAccount("susp403@example.com")
	if sBlockedAgain.Status != "blocked" || sBlockedAgain.StatusReason != "[manual] manual test" {
		t.Fatalf("expected status=blocked reason='[manual] manual test', got %q %q", sBlockedAgain.Status, sBlockedAgain.StatusReason)
	}

	// 7. anti probe detects prompt-level suspension even when OAuth token is valid and restores orig cred
	_ = db.UpdateAccountStatus("susp403@example.com", "active", "")
	written = nil
	warmupPromptFn = func(ctx context.Context, model, prompt string) (string, error) {
		return "Hesabın erişimi durduruldu, itiraz edebilirsiniz", fmt.Errorf("exit status 1")
	}
	if _, _, err := executeRootWithOutput(t, "", "probe", "susp403@example.com"); err == nil || !strings.Contains(err.Error(), "suspended/blocked") {
		t.Fatalf("expected suspended/blocked error from anti probe, got: %v", err)
	}
	probed, _ := db.FindAccount("susp403@example.com")
	if probed.Status != "blocked" {
		t.Fatalf("expected status=blocked after anti probe, got %q", probed.Status)
	}
	if len(written) == 0 || written[len(written)-1] != "orig-acc" {
		t.Fatalf("expected original CLI credential restored after probe, got %v", written)
	}
}

func TestLoginPositionalEmailAndAlias(t *testing.T) {
	isolateStoreEnv(t)
	if err := db.EnsureStore(); err != nil {
		t.Fatal(err)
	}
	if err := aliases.Set("work", "work-alias@example.com"); err != nil {
		t.Fatal(err)
	}

	origLoginFn := loginAndSaveWithHintFn
	t.Cleanup(func() {
		loginAndSaveWithHintFn = origLoginFn
		loginEmailHint = ""
		loginTierTag = ""
		if f := loginCmd.Flags().Lookup("email"); f != nil {
			f.Changed = false
			_ = f.Value.Set("")
		}
		if f := loginCmd.Flags().Lookup("tier"); f != nil {
			f.Changed = false
			_ = f.Value.Set("")
		}
	})

	var gotHint string
	loginAndSaveWithHintFn = func(loginHint string, onURL func(string)) (*db.Account, error) {
		gotHint = loginHint
		return &db.Account{Email: loginHint}, nil
	}

	// 1. Positional email argument: `anti login user@example.com`
	if _, _, err := executeRootWithOutput(t, "", "login", "user@example.com"); err != nil {
		t.Fatalf("positional login failed: %v", err)
	}
	if gotHint != "user@example.com" {
		t.Fatalf("expected hint=user@example.com, got %q", gotHint)
	}

	// 2. Positional alias resolves: `anti login work`
	if _, _, err := executeRootWithOutput(t, "", "login", "work"); err != nil {
		t.Fatalf("positional alias login failed: %v", err)
	}
	if gotHint != "work-alias@example.com" {
		t.Fatalf("expected resolved alias hint=work-alias@example.com, got %q", gotHint)
	}

	// 3. Explicit --email flag takes precedence over positional arg
	if _, _, err := executeRootWithOutput(t, "", "login", "--email", "flag@example.com", "pos@example.com"); err != nil {
		t.Fatalf("flag precedence login failed: %v", err)
	}
	if gotHint != "flag@example.com" {
		t.Fatalf("expected flag hint=flag@example.com, got %q", gotHint)
	}

	// 4. Reject >1 positional args
	if _, _, err := executeRootWithOutput(t, "", "login", "a@example.com", "b@example.com"); err == nil {
		t.Fatal("expected error when passing 2 positional args to login")
	}
}

func TestOptimalSixBandRankingAndBlockExclusion(t *testing.T) {
	isolateStoreEnv(t)
	if err := db.EnsureStore(); err != nil {
		t.Fatal(err)
	}

	now := time.Now()
	tomorrowISO := now.Add(18 * time.Hour).UTC().Format(time.RFC3339)
	sixDaysISO := now.Add(6 * 24 * time.Hour).UTC().Format(time.RFC3339)
	tok := &db.Token{AccessToken: "a", RefreshToken: "r", ExpiryTimestamp: now.Add(time.Hour).Unix()}

	// Account A: Weekly 2%, 5h 100% -> Band 3 (near-zero weekly makes 5h %100 irrelevant!)
	_ = db.UpsertAccount("nearzero@example.com", "NearZero", "", tok, &db.Quota{
		Models: map[string]db.ModelQuota{"gemini-2.5-pro": {Percentage: 100}},
		UsageGroups: []db.QuotaGroup{{
			Name:    "Gemini Models",
			Buckets: []db.QuotaBucket{{Window: "weekly", RemainingPct: 2, ResetTime: sixDaysISO}, {Window: "5h", RemainingPct: 100}},
		}},
	})

	// Account B: Weekly 45% resetting tomorrow (<1d), 5h 45% -> Band 1 with high burn-urgency bonus!
	_ = db.UpsertAccount("expiring@example.com", "Expiring", "", tok, &db.Quota{
		Models: map[string]db.ModelQuota{"gemini-2.5-pro": {Percentage: 45}},
		UsageGroups: []db.QuotaGroup{{
			Name:    "Gemini Models",
			Buckets: []db.QuotaBucket{{Window: "weekly", RemainingPct: 45, ResetTime: tomorrowISO}, {Window: "5h", RemainingPct: 45}},
		}},
	})

	// Account C: Weekly 60% resetting in 6 days, 5h 60% -> Band 1 lower burn urgency
	_ = db.UpsertAccount("farsix@example.com", "FarSix", "", tok, &db.Quota{
		Models: map[string]db.ModelQuota{"gemini-2.5-pro": {Percentage: 60}},
		UsageGroups: []db.QuotaGroup{{
			Name:    "Gemini Models",
			Buckets: []db.QuotaBucket{{Window: "weekly", RemainingPct: 60, ResetTime: sixDaysISO}, {Window: "5h", RemainingPct: 60}},
		}},
	})

	// Account D: High quota but BLOCKED -> Band 6, must be skipped by auto-switch
	_ = db.UpsertAccount("blocked@example.com", "Blocked", "", tok, &db.Quota{
		Models: map[string]db.ModelQuota{"gemini-2.5-pro": {Percentage: 100}},
		UsageGroups: []db.QuotaGroup{{
			Name:    "Gemini Models",
			Buckets: []db.QuotaBucket{{Window: "weekly", RemainingPct: 100}, {Window: "5h", RemainingPct: 100}},
		}},
	})
	_ = db.UpdateAccountStatus("blocked@example.com", "blocked", "403 PERMISSION_DENIED")

	// Account E: High quota but PAID DISABLED -> Band 6, must be skipped by auto-switch
	_ = db.UpsertAccount("paidoff@example.com", "PaidOff", "", tok, &db.Quota{
		Models: map[string]db.ModelQuota{"gemini-2.5-pro": {Percentage: 95}},
		UsageGroups: []db.QuotaGroup{{
			Name:    "Gemini Models",
			Buckets: []db.QuotaBucket{{Window: "weekly", RemainingPct: 95}, {Window: "5h", RemainingPct: 95}},
		}},
	})
	_ = db.UpdateAccountStatus("paidoff@example.com", "paid_disabled", "Sunucu planı Free görünüyor")

	aNear, _ := db.FindAccount("nearzero@example.com")
	bExp, _ := db.FindAccount("expiring@example.com")
	cFar, _ := db.FindAccount("farsix@example.com")
	dBlk, _ := db.FindAccount("blocked@example.com")
	ePaid, _ := db.FindAccount("paidoff@example.com")

	bandA, _, _ := computeOptimalAccountScore(aNear, "all", "", now)
	bandB, _, effB := computeOptimalAccountScore(bExp, "all", "", now)
	bandC, _, effC := computeOptimalAccountScore(cFar, "all", "", now)
	bandD, _, _ := computeOptimalAccountScore(dBlk, "all", "", now)
	bandE, _, _ := computeOptimalAccountScore(ePaid, "all", "", now)

	if bandA != 3 || bandB != 1 || bandC != 1 || bandD != 6 || bandE != 6 {
		t.Fatalf("unexpected bands: near=%d exp=%d far=%d blk=%d paid=%d", bandA, bandB, bandC, bandD, bandE)
	}
	if effB <= effC {
		t.Fatalf("expected expiring-tomorrow 45%% account (%.1f) to outscore 6-day 60%% account (%.1f)", effB, effC)
	}

	// Verify list --json exposes health_status, status_reason, and efficiency_score
	listOut, _, err := executeRootWithOutput(t, "", "list", "--json")
	if err != nil {
		t.Fatalf("list --json failed: %v", err)
	}
	var parsed []listAccountJSON
	if err := json.Unmarshal([]byte(listOut), &parsed); err != nil {
		t.Fatalf("unmarshal list --json: %v", err)
	}
	seenBlocked, seenPaidOff := false, false
	for _, row := range parsed {
		if row.Email == "blocked@example.com" && row.HealthStatus == "blocked" && row.AuthState == "blocked" {
			seenBlocked = true
		}
		if row.Email == "paidoff@example.com" && row.HealthStatus == "paid_disabled" && row.AuthState == "paid_disabled" {
			seenPaidOff = true
		}
	}
	if !seenBlocked || !seenPaidOff {
		t.Fatalf("expected blocked and paid_disabled in list --json: %+v", parsed)
	}

	// Verify auto-switch selects expiring@example.com (skips blocked 100%, paidoff 95%, nearzero 2%, and beats 6-day 60%)
	asOut, _, err := executeRootWithOutput(t, "n\n", "auto-switch", "--min", "40")
	if err != nil {
		t.Fatalf("auto-switch failed: %v", err)
	}
	if !strings.Contains(asOut, "expiring@example.com") {
		t.Fatalf("expected expiring@example.com from auto-switch, got: %q", asOut)
	}

	// Verify validateCmd marks blocked and paid_disabled via validateEligibilityFn
	origEligFn := validateEligibilityFn
	t.Cleanup(func() {
		validateEligibilityFn = origEligFn
	})
	validateEligibilityFn = func(a *db.Account) (string, string, error) {
		switch a.Email {
		case "blocked@example.com":
			return "blocked", "403 PERMISSION_DENIED", nil
		case "paidoff@example.com":
			return "paid_disabled", "Sunucu planı Free", nil
		default:
			return "active", "", nil
		}
	}
	valOut, _, valErr := executeRootWithOutput(t, "", "validate")
	if valErr == nil || !strings.Contains(valOut, "BLOCKED") || !strings.Contains(valOut, "PAID DISABLED") {
		t.Fatalf("expected validate to report BLOCKED & PAID DISABLED and fail on blocked count, err=%v out=%q", valErr, valOut)
	}
}

func TestVerifyDeviceCheckAndRun(t *testing.T) {
	isolateStoreEnv(t)

	origCheck := deviceCheckFn
	origVerify := deviceVerifyFn
	origRead := deviceReadCredFn
	origImport := deviceImportTokenFn
	t.Cleanup(func() {
		deviceCheckFn = origCheck
		deviceVerifyFn = origVerify
		deviceReadCredFn = origRead
		deviceImportTokenFn = origImport
	})

	// 1. --check --json when unverified -> outputs JSON and exits with error.
	deviceCheckFn = func(context.Context) device.Status {
		return device.Status{
			AgyInstalled:      true,
			AgyPath:           "agy.exe",
			Verified:          false,
			NeedsVerification: true,
			Reason:            "Bu cihazda Antigravity CLI oturumu doğrulanmamış",
		}
	}
	out, _, err := executeRootWithOutput(t, "", "verify-device", "--check", "--json")
	if err == nil || !strings.Contains(out, `"needs_verification": true`) {
		t.Fatalf("expected --check --json error + JSON payload, err=%v out=%q", err, out)
	}

	// 2. Normal `verify-device` when already verified -> skips browser invocation.
	verifyCalls := 0
	deviceCheckFn = func(context.Context) device.Status {
		return device.Status{
			AgyInstalled:       true,
			AgyPath:            "agy.exe",
			CLIAuthenticated:   true,
			CredStorePresent:   true,
			DeviceStatePresent: true,
			Verified:           true,
			NeedsVerification:  false,
		}
	}
	deviceVerifyFn = func(context.Context, io.Writer, io.Writer, io.Reader) error {
		verifyCalls++
		return nil
	}
	out, _, err = executeRootWithOutput(t, "", "verify-device")
	if err != nil || verifyCalls != 0 || !strings.Contains(out, "zaten doğrulanmış") {
		t.Fatalf("expected verified device to skip browser, calls=%d err=%v out=%q", verifyCalls, err, out)
	}

	// 3. --force runs browser verification even when already verified.
	deviceReadCredFn = func() (*db.Token, error) {
		return &db.Token{AccessToken: "a", RefreshToken: "r"}, nil
	}
	deviceImportTokenFn = func(_ *db.Token, _, _ string) (*db.Account, error) {
		return &db.Account{Email: "verified@example.com"}, nil
	}
	out, _, err = executeRootWithOutput(t, "", "verify-device", "--force")
	if err != nil || verifyCalls != 1 || !strings.Contains(out, "verified@example.com") {
		t.Fatalf("expected --force to run browser verify & import account, calls=%d err=%v out=%q", verifyCalls, err, out)
	}
}

func TestSwitchDeviceVerificationPreFlight(t *testing.T) {
	isolateStoreEnv(t)
	if err := db.EnsureStore(); err != nil {
		t.Fatal(err)
	}
	tok := &db.Token{AccessToken: "target-a", RefreshToken: "target-r", ExpiryTimestamp: time.Now().Add(time.Hour).Unix()}
	if err := db.UpsertAccount("target@example.com", "Target", "", tok, nil); err != nil {
		t.Fatal(err)
	}

	origCheck := deviceCheckFn
	origVerify := deviceVerifyFn
	origRead := deviceReadCredFn
	origImport := deviceImportTokenFn
	origSwitchOne := switchOneFn
	t.Cleanup(func() {
		deviceCheckFn = origCheck
		deviceVerifyFn = origVerify
		deviceReadCredFn = origRead
		deviceImportTokenFn = origImport
		switchOneFn = origSwitchOne
	})

	var events []string
	switchOneFn = func(acc *db.Account, tgt target.Target) error {
		events = append(events, "switch:"+acc.Email+":"+string(tgt))
		return nil
	}
	deviceReadCredFn = func() (*db.Token, error) { return nil, fmt.Errorf("skip") }

	// 1. Verified device skips browser verification and switches directly.
	deviceCheckFn = func(context.Context) device.Status {
		return device.Status{AgyInstalled: true, Verified: true}
	}
	deviceVerifyFn = func(context.Context, io.Writer, io.Writer, io.Reader) error {
		events = append(events, "verify")
		return nil
	}
	if _, _, err := executeRootWithOutput(t, "", "switch", "target@example.com", "--target", "cli", "--no-sync"); err != nil {
		t.Fatalf("verified CLI switch failed: %v", err)
	}
	if len(events) != 1 || events[0] != "switch:target@example.com:agy" {
		t.Fatalf("expected direct switch without verify, got events=%v", events)
	}

	// 2. Unverified device runs browser verification BEFORE switching to target@example.com.
	events = nil
	deviceCheckFn = func(context.Context) device.Status {
		return device.Status{AgyInstalled: true, Verified: false, NeedsVerification: true, Reason: "ilk onay gerekli"}
	}
	out, _, err := executeRootWithOutput(t, "", "switch", "target@example.com", "--target", "cli", "--no-sync")
	if err != nil {
		t.Fatalf("unverified CLI switch with successful verification failed: %v\n%s", err, out)
	}
	if len(events) != 2 || events[0] != "verify" || events[1] != "switch:target@example.com:agy" {
		t.Fatalf("expected [verify, switch], got events=%v", events)
	}

	// 3. Failed verification aborts switch cleanly.
	events = nil
	deviceVerifyFn = func(context.Context, io.Writer, io.Writer, io.Reader) error {
		return fmt.Errorf("user closed browser")
	}
	if _, _, err := executeRootWithOutput(t, "", "switch", "target@example.com", "--target", "cli", "--no-sync"); err == nil {
		t.Fatal("expected error when pre-flight device verification fails")
	}
	if len(events) != 0 {
		t.Fatalf("expected switch not to execute when verify fails, got events=%v", events)
	}

	// 4. --skip-device-check bypasses pre-flight check.
	events = nil
	if _, _, err := executeRootWithOutput(t, "", "switch", "target@example.com", "--target", "cli", "--no-sync", "--skip-device-check"); err != nil {
		t.Fatalf("--skip-device-check switch failed: %v", err)
	}
	if len(events) != 1 || events[0] != "switch:target@example.com:agy" {
		t.Fatalf("expected direct switch with --skip-device-check, got events=%v", events)
	}
}

func TestDoctorIncludesDeviceVerify(t *testing.T) {
	isolateStoreEnv(t)
	origCheck := deviceCheckFn
	t.Cleanup(func() {
		deviceCheckFn = origCheck
	})
	deviceCheckFn = func(context.Context) device.Status {
		return device.Status{AgyInstalled: false, Verified: false, NeedsVerification: true, Reason: "agy yok"}
	}
	out, _, err := executeRootWithOutput(t, "", "doctor")
	if err != nil {
		t.Fatalf("doctor returned error on warn-only device check: %v", err)
	}
	if !strings.Contains(out, "DEVICE_VERIFY:") || !strings.Contains(out, "anti verify-device") {
		t.Fatalf("expected DEVICE_VERIFY warning in doctor output:\n%s", out)
	}
}
