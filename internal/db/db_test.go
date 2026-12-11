package db

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ala2524/anti/internal/proto"
)

func setupTestEnv(t *testing.T) (dir string, dbPath string) {
	t.Helper()
	dir = t.TempDir()
	dbPath = filepath.Join(dir, "cloud_accounts.db")
	t.Setenv("ANTI_DATA_DIR", dir)
	t.Setenv("ANTI_DB_PATH", dbPath)
	t.Setenv("AGYRED_DATA_DIR", "")
	t.Setenv("AGYRED_DB_PATH", "")
	t.Setenv("AGM_DATA_DIR", "")
	t.Setenv("AGM_DB_PATH", "")
	t.Setenv("ANTIGRAVITY_AGENT_DIR", "")
	return dir, dbPath
}

func TestStoreLifecycleFindAndSettings(t *testing.T) {
	_, _ = setupTestEnv(t)

	if err := EnsureStore(); err != nil {
		t.Fatalf("EnsureStore: %v", err)
	}

	tok1 := &Token{AccessToken: "acc1", RefreshToken: "ref1", ExpiryTimestamp: time.Now().Unix() + 3600}
	tok2 := &Token{AccessToken: "acc2", RefreshToken: "ref2", ExpiryTimestamp: time.Now().Unix() + 3600}
	q1 := &Quota{Models: map[string]ModelQuota{"claude": {Percentage: 80, ResetTime: "2026-01-01T00:00:00Z"}}}

	// Insert ba@example.com first, then a@example.com; exact match must still win for "a@example.com".
	if err := UpsertAccount("ba@example.com", "BA", "", tok2, nil); err != nil {
		t.Fatalf("UpsertAccount ba: %v", err)
	}
	if err := UpsertAccount("a@example.com", "A", "", tok1, q1); err != nil {
		t.Fatalf("UpsertAccount a: %v", err)
	}
	// Make ba@example.com newer via SetActive so it sorts first in ListAccounts.
	if err := SetActive("ba@example.com"); err != nil {
		t.Fatalf("SetActive: %v", err)
	}

	accounts, err := ListAccounts()
	if err != nil {
		t.Fatalf("ListAccounts: %v", err)
	}
	if len(accounts) != 2 {
		t.Fatalf("expected 2 accounts, got %d", len(accounts))
	}

	exact, err := FindAccount("A@EXAMPLE.COM")
	if err != nil {
		t.Fatalf("FindAccount exact: %v", err)
	}
	if exact.Email != "a@example.com" {
		t.Fatalf("expected exact match a@example.com, got %s", exact.Email)
	}

	if _, err := FindAccount("   "); err == nil {
		t.Fatal("expected error for empty pattern")
	}

	if err := SetActiveForTarget("ide", exact.ID); err != nil {
		t.Fatalf("SetActiveForTarget: %v", err)
	}
	if got := GetActiveForTarget("ide"); got != exact.ID {
		t.Fatalf("GetActiveForTarget got %q want %q", got, exact.ID)
	}

	if err := UpdateTokenJSON("missing@example.com", tok1); err == nil {
		t.Fatal("expected error updating nonexistent account")
	}

	if err := RemoveAccount("ba@example.com"); err != nil {
		t.Fatalf("RemoveAccount: %v", err)
	}
	if err := RemoveAccount("ba@example.com"); err == nil {
		t.Fatal("expected error removing missing account")
	}
}

func TestExportAndImportRawAccountsWithNullQuota(t *testing.T) {
	dir, _ := setupTestEnv(t)

	// Empty DB export should write valid [] JSON array.
	emptyExport := filepath.Join(dir, "empty.json")
	if err := ExportRawAccounts(emptyExport); err != nil {
		t.Fatalf("ExportRawAccounts empty: %v", err)
	}
	rawEmpty, err := os.ReadFile(emptyExport)
	if err != nil {
		t.Fatal(err)
	}
	if string(rawEmpty) != "[]" {
		t.Fatalf("expected [] for empty export, got %q", string(rawEmpty))
	}

	// Upsert account with nil quota (stores SQL NULL in quota_json).
	tok := &Token{AccessToken: "acc", RefreshToken: "ref", ExpiryTimestamp: time.Now().Unix() + 3600}
	if err := UpsertAccount("nilquota@example.com", "Nil Quota", "", tok, nil); err != nil {
		t.Fatalf("UpsertAccount: %v", err)
	}

	exportPath := filepath.Join(dir, "export.json")
	if err := ExportRawAccounts(exportPath); err != nil {
		t.Fatalf("ExportRawAccounts with nil quota: %v", err)
	}

	// Import into a second fresh DB store.
	dir2 := t.TempDir()
	t.Setenv("ANTI_DATA_DIR", dir2)
	t.Setenv("ANTI_DB_PATH", filepath.Join(dir2, "cloud_accounts.db"))
	// Copy master key so imported row can be decrypted in the second store too.
	mkBytes, err := os.ReadFile(filepath.Join(dir, ".mk"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir2, ".mk"), mkBytes, 0o600); err != nil {
		t.Fatal(err)
	}

	n, err := ImportRawAccounts(exportPath)
	if err != nil {
		t.Fatalf("ImportRawAccounts: %v", err)
	}
	if n != 1 {
		t.Fatalf("expected 1 imported account, got %d", n)
	}
	acc, err := FindAccount("nilquota@example.com")
	if err != nil {
		t.Fatalf("FindAccount after import: %v", err)
	}
	if acc.Token == nil || acc.Token.AccessToken != "acc" {
		t.Fatalf("unexpected imported token: %+v", acc.Token)
	}
}

func TestMigrateLegacyAccountsSchemaAndBusyTimeout(t *testing.T) {
	_, dbPath := setupTestEnv(t)

	// Create a minimal legacy table missing several columns.
	conn, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	_, err = conn.Exec(`CREATE TABLE accounts (id TEXT PRIMARY KEY, email TEXT NOT NULL, token_json TEXT NOT NULL)`)
	_ = conn.Close()
	if err != nil {
		t.Fatal(err)
	}

	if err := EnsureStore(); err != nil {
		t.Fatalf("EnsureStore migration failed: %v", err)
	}

	checkConn, err := openSQLite(dbPath, true)
	if err != nil {
		t.Fatalf("openSQLite: %v", err)
	}
	defer checkConn.Close()

	var timeout int
	if err := checkConn.QueryRow(`PRAGMA busy_timeout;`).Scan(&timeout); err != nil {
		t.Fatalf("query busy_timeout: %v", err)
	}
	if timeout != 5000 {
		t.Fatalf("expected busy_timeout=5000, got %d", timeout)
	}

	tok := &Token{AccessToken: "a", RefreshToken: "r", ExpiryTimestamp: 1700000000}
	if err := UpsertAccount("migrated@example.com", "Migrated", "", tok, nil); err != nil {
		t.Fatalf("UpsertAccount on migrated schema: %v", err)
	}
}

func TestInjectTokenAtPathBackupAndContents(t *testing.T) {
	dir := t.TempDir()
	stateDB := filepath.Join(dir, "state.vscdb")

	conn, err := openSQLite(stateDB, false)
	if err != nil {
		t.Fatal(err)
	}
	_, err = conn.Exec(`
		CREATE TABLE ItemTable (key TEXT PRIMARY KEY, value TEXT);
		INSERT INTO ItemTable (key, value) VALUES ('google.antigravity', 'legacy');
		INSERT INTO ItemTable (key, value) VALUES ('keep.me', 'original');
	`)
	_ = conn.Close()
	if err != nil {
		t.Fatal(err)
	}

	// Nil account and nil token must fail cleanly without panicking.
	if err := InjectTokenIntoStateDB(nil, "ide"); err == nil {
		t.Fatal("expected error for nil account")
	}
	if err := InjectTokenIntoStateDB(&Account{Email: "nil@example.com"}, "ide"); err == nil {
		t.Fatal("expected error for nil token")
	}

	// Invalid token must fail BEFORE creating/overwriting backup or mutating DB.
	badAcc := &Account{Email: "bad@example.com", Token: &Token{AccessToken: "", RefreshToken: "r"}}
	if err := injectTokenAtPath(badAcc, stateDB); err == nil {
		t.Fatal("expected error for missing access token")
	}
	if _, err := os.Stat(stateDB + ".backup"); !os.IsNotExist(err) {
		t.Fatal("backup should not be created when token validation fails")
	}

	goodAcc := &Account{
		Email: "user@example.com",
		Name:  "User",
		Token: &Token{AccessToken: "acc-xyz", RefreshToken: "ref-xyz", ExpiryTimestamp: 1700005555},
	}
	if err := injectTokenAtPath(goodAcc, stateDB); err != nil {
		t.Fatalf("injectTokenAtPath: %v", err)
	}

	if _, err := os.Stat(stateDB + ".backup"); err != nil {
		t.Fatalf("expected backup file: %v", err)
	}

	verifyConn, err := openSQLite(stateDB, false)
	if err != nil {
		t.Fatal(err)
	}
	defer verifyConn.Close()

	var unified, authJSON, onboarding, kept string
	if err := verifyConn.QueryRow(`SELECT value FROM ItemTable WHERE key='antigravityUnifiedStateSync.oauthToken'`).Scan(&unified); err != nil {
		t.Fatal(err)
	}
	acc, ref, exp, err := proto.ExtractOAuthFromUnified(unified)
	if err != nil || acc != "acc-xyz" || ref != "ref-xyz" || exp != 1700005555 {
		t.Fatalf("unexpected injected proto: acc=%q ref=%q exp=%d err=%v", acc, ref, exp, err)
	}

	if err := verifyConn.QueryRow(`SELECT value FROM ItemTable WHERE key='antigravityAuthStatus'`).Scan(&authJSON); err != nil {
		t.Fatal(err)
	}
	var authMap map[string]string
	if err := json.Unmarshal([]byte(authJSON), &authMap); err != nil || authMap["email"] != "user@example.com" || authMap["apiKey"] != "acc-xyz" {
		t.Fatalf("unexpected authStatus: %s, err=%v", authJSON, err)
	}

	if err := verifyConn.QueryRow(`SELECT value FROM ItemTable WHERE key='antigravityOnboarding'`).Scan(&onboarding); err != nil || onboarding != "true" {
		t.Fatalf("unexpected onboarding: %q, err=%v", onboarding, err)
	}
	if err := verifyConn.QueryRow(`SELECT value FROM ItemTable WHERE key='keep.me'`).Scan(&kept); err != nil || kept != "original" {
		t.Fatalf("existing unrelated key lost: %q, err=%v", kept, err)
	}
	var legacyCount int
	if err := verifyConn.QueryRow(`SELECT COUNT(*) FROM ItemTable WHERE key='google.antigravity'`).Scan(&legacyCount); err != nil || legacyCount != 0 {
		t.Fatalf("expected google.antigravity deleted, count=%d err=%v", legacyCount, err)
	}
}

func TestIsTokenExpired(t *testing.T) {
	if !IsTokenExpired(nil) {
		t.Fatal("nil token should be expired")
	}
	if !IsTokenExpired(&Token{ExpiryTimestamp: 0}) {
		t.Fatal("zero expiry should be expired")
	}
	if !IsTokenExpired(&Token{ExpiryTimestamp: time.Now().Unix() + 30}) {
		t.Fatal("token within 60s skew window should be expired")
	}
	if IsTokenExpired(&Token{ExpiryTimestamp: time.Now().Unix() + 300}) {
		t.Fatal("token 5m in future should not be expired")
	}
}

func TestNormalizeTierAndPersistence(t *testing.T) {
	_, dbPath := setupTestEnv(t)

	// Legacy table without tier column should migrate cleanly.
	conn, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	_, err = conn.Exec(`CREATE TABLE accounts (id TEXT PRIMARY KEY, email TEXT NOT NULL, token_json TEXT NOT NULL)`)
	_ = conn.Close()
	if err != nil {
		t.Fatal(err)
	}
	if err := EnsureStore(); err != nil {
		t.Fatalf("EnsureStore: %v", err)
	}

	cases := []struct {
		in   string
		want string
		ok   bool
	}{
		{"ultra", "ultra", true},
		{"AI Ultra", "ultra", true},
		{"ai-pro", "pro", true},
		{"Öğrenci", "student", true},
		{"AI_Plus", "plus", true},
		{"Standart", "free", true},
		{"clear", "", true},
		{"", "", true},
		{"enterprise", "", false},
	}
	for _, tc := range cases {
		got, err := NormalizeTier(tc.in)
		if (err == nil) != tc.ok {
			t.Fatalf("NormalizeTier(%q) err=%v wantOK=%v", tc.in, err, tc.ok)
		}
		if err == nil && got != tc.want {
			t.Fatalf("NormalizeTier(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	tok := &Token{AccessToken: "a", RefreshToken: "r", ExpiryTimestamp: time.Now().Unix() + 3600}
	if err := UpsertAccount("tier@example.com", "Tier", "", tok, nil); err != nil {
		t.Fatalf("UpsertAccount: %v", err)
	}
	if err := SetAccountTierIfEmpty("tier@example.com", "student"); err != nil {
		t.Fatalf("SetAccountTierIfEmpty: %v", err)
	}
	acc, err := FindAccount("tier@example.com")
	if err != nil || acc.Tier != "student" {
		t.Fatalf("expected tier=student, got %+v err=%v", acc, err)
	}

	// SetAccountTierIfEmpty must not overwrite an existing non-empty tier.
	if err := SetAccountTierIfEmpty("tier@example.com", "ultra"); err != nil {
		t.Fatalf("SetAccountTierIfEmpty second: %v", err)
	}
	acc, _ = FindAccount("tier@example.com")
	if acc.Tier != "student" {
		t.Fatalf("SetAccountTierIfEmpty overwrote manual tier: got %q", acc.Tier)
	}

	// UpdateAccountTier overwrites and UpsertAccount preserves it.
	if err := UpdateAccountTier("tier@example.com", "AI Ultra"); err != nil {
		t.Fatalf("UpdateAccountTier: %v", err)
	}
	if err := UpsertAccount("tier@example.com", "Tier Updated", "", tok, nil); err != nil {
		t.Fatalf("UpsertAccount preserve: %v", err)
	}
	acc, _ = FindAccount("tier@example.com")
	if acc.Tier != "ultra" {
		t.Fatalf("expected tier=ultra preserved after upsert, got %q", acc.Tier)
	}

	// Clearing works and missing account returns error.
	if err := UpdateAccountTier("tier@example.com", "clear"); err != nil {
		t.Fatalf("UpdateAccountTier clear: %v", err)
	}
	acc, _ = FindAccount("tier@example.com")
	if acc.Tier != "" {
		t.Fatalf("expected empty tier after clear, got %q", acc.Tier)
	}
	if err := UpdateAccountTier("missing@example.com", "pro"); err == nil {
		t.Fatal("expected error for missing account")
	}
}

func TestAddPendingAccountAndAuthState(t *testing.T) {
	_, _ = setupTestEnv(t)

	// Invalid email rejected.
	if _, err := AddPendingAccount("not-an-email", "pro", ""); err == nil {
		t.Fatal("expected error for invalid email")
	}
	if _, err := AddPendingAccount("bad mail@example.com", "pro", ""); err == nil {
		t.Fatal("expected error for email with spaces")
	}

	// Register pending account with tier & name.
	created, err := AddPendingAccount("PoolUser@Example.com", "AI Plus", "Havuz 1")
	if err != nil {
		t.Fatalf("AddPendingAccount create: %v", err)
	}
	if !created {
		t.Fatal("expected created=true for first insert")
	}

	acc, err := FindAccount("pooluser@example.com")
	if err != nil {
		t.Fatalf("FindAccount pending: %v", err)
	}
	if acc.HasAuthToken() {
		t.Fatal("pending account must have HasAuthToken() == false")
	}
	if acc.Tier != "plus" || acc.Status != "pending" || acc.Name != "Havuz 1" {
		t.Fatalf("unexpected pending account: %+v", acc)
	}

	// Re-registering existing account returns created=false and updates tier if provided.
	created2, err := AddPendingAccount("pooluser@example.com", "pro", "Ignored New Name")
	if err != nil {
		t.Fatalf("AddPendingAccount existing: %v", err)
	}
	if created2 {
		t.Fatal("expected created=false for duplicate email")
	}
	acc, _ = FindAccount("pooluser@example.com")
	if acc.Tier != "pro" || acc.Name != "Havuz 1" {
		t.Fatalf("expected tier=pro and preserved name, got tier=%q name=%q", acc.Tier, acc.Name)
	}

	// Completing OAuth login via UpsertAccount upgrades status to active and preserves tier.
	tok := &Token{AccessToken: "acc-live", RefreshToken: "ref-live", ExpiryTimestamp: time.Now().Unix() + 3600}
	if err := UpsertAccount("pooluser@example.com", "Pool User", "", tok, nil); err != nil {
		t.Fatalf("UpsertAccount upgrade: %v", err)
	}
	acc, _ = FindAccount("pooluser@example.com")
	if !acc.HasAuthToken() {
		t.Fatal("expected HasAuthToken() == true after UpsertAccount")
	}
	if acc.Tier != "pro" || acc.Status != "active" || acc.StatusReason != "" {
		t.Fatalf("expected tier=pro status=active reason='', got tier=%q status=%q reason=%q", acc.Tier, acc.Status, acc.StatusReason)
	}

	// Calling AddPendingAccount on an active logged-in account must NOT wipe its token or downgrade status.
	created3, err := AddPendingAccount("pooluser@example.com", "ultra", "")
	if err != nil || created3 {
		t.Fatalf("AddPendingAccount on active: created=%v err=%v", created3, err)
	}
	acc, _ = FindAccount("pooluser@example.com")
	if !acc.HasAuthToken() || acc.Status != "active" || acc.Tier != "ultra" {
		t.Fatalf("active token/status corrupted after re-register: hasTok=%v status=%q tier=%q", acc.HasAuthToken(), acc.Status, acc.Tier)
	}

	// UpdateAccountStatus persists reauth_required + reason.
	if err := UpdateAccountStatus("PoolUser@Example.com", "reauth_required", "invalid_grant"); err != nil {
		t.Fatalf("UpdateAccountStatus: %v", err)
	}
	acc, _ = FindAccount("pooluser@example.com")
	if acc.Status != "reauth_required" || acc.StatusReason != "invalid_grant" {
		t.Fatalf("unexpected status after UpdateAccountStatus: %q / %q", acc.Status, acc.StatusReason)
	}

	// SetAccountCooldown persists future cooldown and clears on UpsertAccount.
	future := time.Now().Add(5 * time.Minute).Unix()
	if err := SetAccountCooldown("pooluser@example.com", future); err != nil {
		t.Fatalf("SetAccountCooldown: %v", err)
	}
	acc, _ = FindAccount("pooluser@example.com")
	if !acc.IsInCooldown() || acc.CooldownUntil != future {
		t.Fatalf("expected active cooldown=%d, got %d (IsInCooldown=%v)", future, acc.CooldownUntil, acc.IsInCooldown())
	}
	if err := UpsertAccount("pooluser@example.com", "Pool User", "", tok, nil); err != nil {
		t.Fatalf("UpsertAccount clears cooldown: %v", err)
	}
	acc, _ = FindAccount("pooluser@example.com")
	if acc.IsInCooldown() || acc.CooldownUntil != 0 {
		t.Fatalf("expected cooldown cleared after UpsertAccount, got %d", acc.CooldownUntil)
	}
}

func TestAccountValidationURLMigration(t *testing.T) {
	_, dbPath := setupTestEnv(t)

	// Legacy table without validation_url column must migrate cleanly.
	conn, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	_, err = conn.Exec(`CREATE TABLE accounts (id TEXT PRIMARY KEY, email TEXT NOT NULL, token_json TEXT NOT NULL)`)
	_ = conn.Close()
	if err != nil {
		t.Fatal(err)
	}
	if err := EnsureStore(); err != nil {
		t.Fatalf("EnsureStore: %v", err)
	}

	tok := &Token{
		AccessToken:     "acc-v",
		RefreshToken:    "ref-v",
		ExpiryTimestamp: time.Now().Add(time.Hour).Unix(),
	}
	if err := UpsertAccount("vuser@example.com", "VUser", "", tok, nil); err != nil {
		t.Fatal(err)
	}
	valURL := "https://accounts.google.com/signin/continue?sarp=1&token=abcdef"
	if err := UpdateAccountStatusWithURL("VUSER@example.com", "validation_required", "Tarayıcı doğrulaması gerekli", valURL); err != nil {
		t.Fatalf("UpdateAccountStatusWithURL: %v", err)
	}
	acc, err := FindAccount("vuser@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if acc.Status != "validation_required" || acc.ValidationURL != valURL {
		t.Fatalf("unexpected account state: status=%q url=%q", acc.Status, acc.ValidationURL)
	}
	// Transitioning back to active automatically clears validation_url.
	if err := UpdateAccountStatus("vuser@example.com", "active", ""); err != nil {
		t.Fatalf("UpdateAccountStatus active: %v", err)
	}
	acc, _ = FindAccount("vuser@example.com")
	if acc.Status != "active" || acc.ValidationURL != "" {
		t.Fatalf("expected cleared validation_url when active, got status=%q url=%q", acc.Status, acc.ValidationURL)
	}
}
