package db

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ala2524/anti/internal/crypto"
	"github.com/ala2524/anti/internal/paths"
	"github.com/ala2524/anti/internal/proto"
	_ "modernc.org/sqlite"
)

// Token is the decrypted OAuth token payload.
type Token struct {
	AccessToken     string `json:"access_token"`
	RefreshToken    string `json:"refresh_token"`
	ExpiryTimestamp int64  `json:"expiry_timestamp"`
	ExpiresIn       int64  `json:"expires_in,omitempty"`
	TokenType       string `json:"token_type,omitempty"`
	IDToken         string `json:"id_token,omitempty"`
	Email           string `json:"email,omitempty"`
	ProjectID       string `json:"project_id,omitempty"`
	IsGcpTos        *bool  `json:"is_gcp_tos,omitempty"`
	OAuthClientKey  string `json:"oauth_client_key,omitempty"`
}

// ModelQuota is a single model remaining percentage.
type ModelQuota struct {
	Percentage int    `json:"percentage"`
	ResetTime  string `json:"resetTime"`
}

// QuotaBucket holds one quota window (e.g. 5h or weekly) inside a QuotaGroup.
type QuotaBucket struct {
	ID                string  `json:"id"`
	Name              string  `json:"name"`
	Description       string  `json:"description,omitempty"`
	Window            string  `json:"window"` // "weekly" | "5h"
	RemainingFraction float64 `json:"remaining_fraction"`
	RemainingPct      int     `json:"remaining_pct"`
	UsedPct           int     `json:"used_pct"`
	ResetTime         string  `json:"reset_time,omitempty"`
}

// QuotaGroup holds shared quota buckets for a model group (e.g. Gemini Models, Claude and GPT models).
type QuotaGroup struct {
	Name        string        `json:"name"`
	Description string        `json:"description,omitempty"`
	Buckets     []QuotaBucket `json:"buckets"`
}

// Quota holds model quotas and grouped 5-hour / weekly usage limits.
type Quota struct {
	Models      map[string]ModelQuota `json:"models"`
	UsageGroups []QuotaGroup          `json:"usage_groups,omitempty"`
	UpdatedAt   string                `json:"updated_at,omitempty"`
}

// Account is a cloud account row with optional decrypted fields.
type Account struct {
	ID            string
	Provider      string
	Email         string
	Name          string
	AvatarURL     string
	Tier          string
	Status        string
	StatusReason  string
	ValidationURL string
	CooldownUntil int64
	LastUsed      int64
	CreatedAt     int64
	IsActive      bool
	TokenJSON     string
	QuotaJSON     string
	Token         *Token
	Quota         *Quota
}

// HasAuthToken reports whether the account has a stored OAuth refresh token.
func (a *Account) HasAuthToken() bool {
	return a != nil && a.Token != nil && strings.TrimSpace(a.Token.RefreshToken) != ""
}

// IsPending reports whether the account was pre-registered without any OAuth token payload yet.
func (a *Account) IsPending() bool {
	return a != nil && strings.TrimSpace(a.TokenJSON) == ""
}

// IsInCooldown reports whether this account is temporarily paused due to API rate limiting.
func (a *Account) IsInCooldown() bool {
	return a != nil && a.CooldownUntil > time.Now().Unix()
}

// NormalizeTier validates and normalizes an account tier tag.
// Accepted tiers: ultra, pro, student, plus, free, or empty/clear to remove.
func NormalizeTier(raw string) (string, error) {
	cleaned := strings.ToLower(strings.TrimSpace(raw))
	switch cleaned {
	case "", "none", "clear", "-":
		return "", nil
	case "ultra", "ai-ultra", "ai ultra", "ai_ultra":
		return "ultra", nil
	case "pro", "ai-pro", "ai pro", "ai_pro":
		return "pro", nil
	case "student", "ogrenci", "öğrenci", "edu":
		return "student", nil
	case "plus", "ai-plus", "ai plus", "ai_plus":
		return "plus", nil
	case "free", "standard", "standart", "basic":
		return "free", nil
	default:
		return "", fmt.Errorf("invalid tier %q (valid: ultra, pro, student, plus, free, clear)", raw)
	}
}

// pooledDB wraps a cached *sql.DB so existing `defer conn.Close()` callers
// reuse the process-wide pool instead of tearing down SQLite and WAL state on every call.
type pooledDB struct {
	*sql.DB
}

func (p *pooledDB) Close() error { return nil }

var (
	dbPoolMu    sync.Mutex
	dbPool      = map[string]*sql.DB{}
	schemaReady = map[string]bool{}
)

// CloseDBPool closes and clears all cached SQLite connection pools (used on shutdown or data-dir change).
func CloseDBPool() {
	dbPoolMu.Lock()
	defer dbPoolMu.Unlock()
	for k, conn := range dbPool {
		if conn != nil {
			_ = conn.Close()
		}
		delete(dbPool, k)
		delete(schemaReady, k)
	}
}

// SnapshotSQLiteFile creates a consistent, WAL-consolidated copy of srcPath at dstPath via VACUUM INTO.
func SnapshotSQLiteFile(srcPath, dstPath string) error {
	conn, err := openSQLite(srcPath, false)
	if err != nil {
		return err
	}
	defer conn.Close()
	escaped := strings.ReplaceAll(dstPath, "'", "''")
	_, err = conn.Exec(`VACUUM INTO '` + escaped + `'`)
	return err
}

// EnsureStore creates the data dir, master key, and SQLite schema if missing.
// Safe to call on every command; makes the CLI fully standalone.
func EnsureStore() error {
	if _, err := paths.EnsureAgentDir(); err != nil {
		return err
	}
	if _, err := crypto.EnsureMasterKey(); err != nil {
		return err
	}
	return ensureSchemaOnce(resolveDBPath())
}

func resolveDBPath() string {
	dbPath := paths.CloudAccountsDBPath()
	// Prefer an already-existing foreign path if env not set and we found one elsewhere
	if !paths.HasDBPathOverride() {
		if found := paths.FindDBPath(); found != "" {
			dbPath = found
		}
	}
	return filepath.Clean(dbPath)
}

func openSQLite(dbPath string, wal bool) (*sql.DB, error) {
	dsn := dbPath
	sep := "?"
	if strings.Contains(dsn, "?") {
		sep = "&"
	}
	dsn += sep + "_pragma=busy_timeout(5000)"
	if wal {
		dsn += "&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)"
	}
	conn, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	// SQLite handles concurrent writers best with a single connection per pool
	// and ensures connection-scoped PRAGMAs (like busy_timeout) apply consistently.
	conn.SetMaxOpenConns(1)
	if testing.Testing() {
		// Release file handles between operations so Windows t.TempDir() cleanup never fails.
		conn.SetMaxIdleConns(0)
	} else {
		conn.SetMaxIdleConns(1)
	}
	if _, err := conn.Exec(`PRAGMA busy_timeout = 5000;`); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("set sqlite busy_timeout: %w", err)
	}
	if wal {
		_, _ = conn.Exec(`PRAGMA journal_mode = WAL; PRAGMA synchronous = NORMAL;`)
	}
	return conn, nil
}

func getOrOpenPooledDB(dbPath string) (*sql.DB, error) {
	clean := filepath.Clean(dbPath)
	dbPoolMu.Lock()
	defer dbPoolMu.Unlock()

	if existing := dbPool[clean]; existing != nil {
		if _, err := os.Stat(clean); err == nil && existing.Ping() == nil {
			return existing, nil
		}
		_ = existing.Close()
		delete(dbPool, clean)
		delete(schemaReady, clean)
	}

	if err := os.MkdirAll(filepath.Dir(clean), 0o700); err != nil {
		return nil, err
	}
	conn, err := openSQLite(clean, true)
	if err != nil {
		return nil, err
	}
	dbPool[clean] = conn
	return conn, nil
}

func ensureSchemaOnce(dbPath string) error {
	clean := filepath.Clean(dbPath)
	dbPoolMu.Lock()
	ready := schemaReady[clean]
	dbPoolMu.Unlock()
	if ready {
		if _, err := os.Stat(clean); err == nil {
			return nil
		}
	}
	if err := ensureSchema(clean); err != nil {
		return err
	}
	dbPoolMu.Lock()
	schemaReady[clean] = true
	dbPoolMu.Unlock()
	return nil
}

func ensureSchema(dbPath string) error {
	conn, err := getOrOpenPooledDB(dbPath)
	if err != nil {
		return err
	}

	_, err = conn.Exec(`
		CREATE TABLE IF NOT EXISTS accounts (
			id TEXT PRIMARY KEY,
			provider TEXT NOT NULL,
			email TEXT NOT NULL,
			name TEXT,
			avatar_url TEXT,
			token_json TEXT NOT NULL,
			quota_json TEXT,
			device_profile_json TEXT,
			device_history_json TEXT,
			created_at INTEGER NOT NULL,
			last_used INTEGER NOT NULL,
			status TEXT DEFAULT 'active',
			status_reason TEXT,
			validation_url TEXT DEFAULT '',
			is_active INTEGER DEFAULT 0,
			proxy_url TEXT,
			tier TEXT DEFAULT '',
			cooldown_until INTEGER DEFAULT 0
		);
		CREATE INDEX IF NOT EXISTS idx_accounts_email ON accounts(email);
		CREATE TABLE IF NOT EXISTS settings (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL
		);
		CREATE TABLE IF NOT EXISTS provider_connections (
			id TEXT PRIMARY KEY,
			provider_id TEXT NOT NULL,
			adapter TEXT NOT NULL,
			label TEXT NOT NULL,
			email TEXT DEFAULT '',
			base_url TEXT DEFAULT '',
			workspace_id TEXT DEFAULT '',
			workspace_name TEXT DEFAULT '',
			workspaces_json TEXT DEFAULT '[]',
			plan_type TEXT DEFAULT '',
			auth_type TEXT NOT NULL,
			secret_json TEXT NOT NULL,
			quota_json TEXT DEFAULT '',
			models_json TEXT DEFAULT '[]',
			status TEXT DEFAULT 'active',
			status_reason TEXT DEFAULT '',
			priority INTEGER DEFAULT 100,
			enabled INTEGER DEFAULT 1,
			cooldown_until INTEGER DEFAULT 0,
			last_refresh_at INTEGER DEFAULT 0,
			last_used_at INTEGER DEFAULT 0,
			created_at INTEGER NOT NULL
		);
		CREATE INDEX IF NOT EXISTS idx_provider_connections_provider ON provider_connections(provider_id);
		CREATE INDEX IF NOT EXISTS idx_provider_connections_email ON provider_connections(email);
		CREATE TABLE IF NOT EXISTS api_keys (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL UNIQUE,
			key_prefix TEXT NOT NULL,
			key_hash TEXT NOT NULL UNIQUE,
			routing_mode TEXT NOT NULL DEFAULT 'pinned',
			allowed_providers_json TEXT DEFAULT '[]',
			allowed_connections_json TEXT DEFAULT '[]',
			pinned_connection_id TEXT DEFAULT '',
			pinned_workspace_id TEXT DEFAULT '',
			allowed_models_json TEXT DEFAULT '[]',
			rpm_limit INTEGER DEFAULT 20,
			daily_req_limit INTEGER DEFAULT 0,
			min_quota_pct INTEGER DEFAULT 10,
			enabled INTEGER DEFAULT 1,
			expires_at INTEGER DEFAULT 0,
			created_at INTEGER NOT NULL,
			last_used_at INTEGER DEFAULT 0
		);
		CREATE TABLE IF NOT EXISTS proxy_usage_logs (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			timestamp INTEGER NOT NULL,
			api_key_id TEXT,
			connection_id TEXT,
			provider_id TEXT,
			workspace_id TEXT,
			model TEXT,
			endpoint TEXT,
			status_code INTEGER,
			prompt_tokens INTEGER DEFAULT 0,
			completion_tokens INTEGER DEFAULT 0,
			latency_ms INTEGER DEFAULT 0,
			error_code TEXT DEFAULT ''
		);
		CREATE INDEX IF NOT EXISTS idx_proxy_usage_ts ON proxy_usage_logs(timestamp);
		CREATE INDEX IF NOT EXISTS idx_proxy_usage_key_ts ON proxy_usage_logs(api_key_id, timestamp);
		CREATE TABLE IF NOT EXISTS proxy_combos (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL UNIQUE,
			description TEXT DEFAULT '',
			strategy TEXT NOT NULL DEFAULT 'priority_fallback',
			steps_json TEXT NOT NULL DEFAULT '[]',
			enabled INTEGER DEFAULT 1,
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL
		);
		CREATE INDEX IF NOT EXISTS idx_proxy_combos_name ON proxy_combos(name);
		CREATE TABLE IF NOT EXISTS account_usage_snapshots (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			timestamp INTEGER NOT NULL,
			email TEXT NOT NULL,
			tier TEXT DEFAULT '',
			gem_pro_pct INTEGER DEFAULT -1,
			gem_flash_pct INTEGER DEFAULT -1,
			claude_pct INTEGER DEFAULT -1,
			five_hour_pct INTEGER DEFAULT -1,
			weekly_pct INTEGER DEFAULT -1,
			source TEXT DEFAULT ''
		);
		CREATE INDEX IF NOT EXISTS idx_acc_snap_ts ON account_usage_snapshots(timestamp);
		CREATE INDEX IF NOT EXISTS idx_acc_snap_email_ts ON account_usage_snapshots(email, timestamp);
		CREATE TABLE IF NOT EXISTS account_activity_logs (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			timestamp INTEGER NOT NULL,
			email TEXT DEFAULT '',
			action TEXT NOT NULL,
			target TEXT DEFAULT '',
			status TEXT DEFAULT 'ok',
			detail TEXT DEFAULT ''
		);
		CREATE INDEX IF NOT EXISTS idx_acc_act_ts ON account_activity_logs(timestamp);
	`)
	if err != nil {
		return err
	}
	if err := migrateAccountsSchema(conn); err != nil {
		return err
	}
	for _, p := range []string{dbPath, dbPath + "-wal", dbPath + "-shm"} {
		if _, statErr := os.Stat(p); statErr == nil {
			_ = crypto.RestrictOwnerOnly(p)
		}
	}
	return nil
}

func migrateAccountsSchema(conn *sql.DB) error {
	rows, err := conn.Query(`PRAGMA table_info(accounts)`)
	if err != nil {
		return err
	}
	existing := map[string]bool{}
	for rows.Next() {
		var cid int
		var name, typ string
		var notnull int
		var dflt sql.NullString
		var pk int
		if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
			_ = rows.Close()
			return err
		}
		existing[strings.ToLower(name)] = true
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	_ = rows.Close()

	migrations := []struct {
		col string
		def string
	}{
		{"provider", "TEXT DEFAULT 'google'"},
		{"name", "TEXT"},
		{"avatar_url", "TEXT"},
		{"quota_json", "TEXT"},
		{"device_profile_json", "TEXT"},
		{"device_history_json", "TEXT"},
		{"created_at", "INTEGER DEFAULT 0"},
		{"last_used", "INTEGER DEFAULT 0"},
		{"status", "TEXT DEFAULT 'active'"},
		{"status_reason", "TEXT"},
		{"validation_url", "TEXT DEFAULT ''"},
		{"is_active", "INTEGER DEFAULT 0"},
		{"proxy_url", "TEXT"},
		{"tier", "TEXT DEFAULT ''"},
		{"cooldown_until", "INTEGER DEFAULT 0"},
	}
	for _, m := range migrations {
		if existing[m.col] {
			continue
		}
		if _, err := conn.Exec(fmt.Sprintf("ALTER TABLE accounts ADD COLUMN %s %s", m.col, m.def)); err != nil {
			return fmt.Errorf("migrate accounts.%s: %w", m.col, err)
		}
	}
	return nil
}

func openDB() (*pooledDB, string, error) {
	if err := EnsureStore(); err != nil {
		return nil, "", err
	}
	dbPath := resolveDBPath()
	conn, err := getOrOpenPooledDB(dbPath)
	if err != nil {
		return nil, "", err
	}
	return &pooledDB{DB: conn}, dbPath, nil
}

// ListAccounts reads and decrypts accounts.
func ListAccounts() ([]Account, error) {
	conn, _, err := openDB()
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	rows, err := conn.Query(`SELECT id, provider, email, COALESCE(name,''), COALESCE(avatar_url,''), COALESCE(tier,''),
		COALESCE(status,'active'), COALESCE(status_reason,''), COALESCE(validation_url,''), COALESCE(cooldown_until,0),
		COALESCE(last_used,0), COALESCE(created_at,0), COALESCE(is_active,0),
		COALESCE(token_json,''), COALESCE(quota_json,'')
		FROM accounts ORDER BY last_used DESC`)
	if err != nil {
		return nil, fmt.Errorf("query accounts: %w", err)
	}
	defer rows.Close()

	key, keyErr := crypto.LoadMasterKey()

	var accounts []Account
	for rows.Next() {
		var a Account
		var active int
		if err := rows.Scan(&a.ID, &a.Provider, &a.Email, &a.Name, &a.AvatarURL, &a.Tier,
			&a.Status, &a.StatusReason, &a.ValidationURL, &a.CooldownUntil,
			&a.LastUsed, &a.CreatedAt, &active, &a.TokenJSON, &a.QuotaJSON); err != nil {
			return nil, err
		}
		a.IsActive = active != 0

		if keyErr == nil {
			if plain, err := crypto.DecryptValue(key, a.TokenJSON); err == nil && plain != "" {
				var t Token
				if json.Unmarshal([]byte(plain), &t) == nil {
					a.Token = &t
				}
			}
			if plain, err := crypto.DecryptValue(key, a.QuotaJSON); err == nil && plain != "" {
				var q Quota
				if json.Unmarshal([]byte(plain), &q) == nil {
					a.Quota = &q
				}
			}
		}
		accounts = append(accounts, a)
	}
	return accounts, rows.Err()
}

// FindAccount matches by exact email (case-insensitive) first, then substring.
func FindAccount(pattern string) (*Account, error) {
	if strings.TrimSpace(pattern) == "" {
		return nil, fmt.Errorf("empty account pattern")
	}
	accounts, err := ListAccounts()
	if err != nil {
		return nil, err
	}
	for i := range accounts {
		if strings.EqualFold(accounts[i].Email, pattern) {
			return &accounts[i], nil
		}
	}
	for i := range accounts {
		if paths.MatchEmail(accounts[i].Email, pattern) {
			return &accounts[i], nil
		}
	}
	return nil, fmt.Errorf("account matching %q not found", pattern)
}

// UpsertAccount inserts or updates an account (encrypts token/quota).
func UpsertAccount(email, name, avatar string, token *Token, quota *Quota) error {
	if strings.TrimSpace(email) == "" {
		return fmt.Errorf("email is required")
	}
	if token == nil {
		return fmt.Errorf("token is required")
	}
	if err := EnsureStore(); err != nil {
		return err
	}
	key, err := crypto.EnsureMasterKey()
	if err != nil {
		return err
	}

	tokenRaw, err := json.Marshal(token)
	if err != nil {
		return err
	}
	encToken, err := crypto.EncryptValue(key, string(tokenRaw))
	if err != nil {
		return err
	}
	var encQuota string
	if quota != nil {
		qRaw, err := json.Marshal(quota)
		if err != nil {
			return err
		}
		encQuota, err = crypto.EncryptValue(key, string(qRaw))
		if err != nil {
			return err
		}
	}

	conn, _, err := openDB()
	if err != nil {
		return err
	}
	defer conn.Close()

	tx, err := conn.Begin()
	if err != nil {
		return err
	}
	now := time.Now().Unix()
	var existingID string
	err = tx.QueryRow(`SELECT id FROM accounts WHERE LOWER(email) = LOWER(?)`, email).Scan(&existingID)
	if err == sql.ErrNoRows {
		id := newID()
		_, err = tx.Exec(`
			INSERT INTO accounts (id, provider, email, name, avatar_url, token_json, quota_json,
				created_at, last_used, status, status_reason, is_active)
			VALUES (?, 'google', ?, ?, ?, ?, ?, ?, ?, 'active', '', 0)`,
			id, email, name, avatar, encToken, nullIfEmpty(encQuota), now, now,
		)
		if err != nil {
			_ = tx.Rollback()
			return err
		}
		return tx.Commit()
	}
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	_, err = tx.Exec(`
		UPDATE accounts SET email = ?, name = ?, avatar_url = ?, token_json = ?,
			quota_json = COALESCE(NULLIF(?, ''), quota_json), last_used = ?, status = 'active', status_reason = '', validation_url = '', cooldown_until = 0
		WHERE id = ?`,
		email, name, avatar, encToken, encQuota, now, existingID,
	)
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

// AddPendingAccount pre-registers an email without a password or OAuth token.
// Returns created=true if a new row was inserted, or created=false if it already existed.
func AddPendingAccount(email, tier, name string) (bool, error) {
	cleaned := strings.TrimSpace(email)
	if cleaned == "" || !strings.Contains(cleaned, "@") || strings.ContainsAny(cleaned, " \t\r\n") {
		return false, fmt.Errorf("invalid email address %q", email)
	}
	normTier, err := NormalizeTier(tier)
	if err != nil {
		return false, err
	}
	cleanName := strings.TrimSpace(name)

	if err := EnsureStore(); err != nil {
		return false, err
	}
	conn, _, err := openDB()
	if err != nil {
		return false, err
	}
	defer conn.Close()

	tx, err := conn.Begin()
	if err != nil {
		return false, err
	}
	var existingID, existingTok, existingName string
	err = tx.QueryRow(
		`SELECT id, COALESCE(token_json,''), COALESCE(name,'') FROM accounts WHERE LOWER(email) = LOWER(?)`,
		cleaned,
	).Scan(&existingID, &existingTok, &existingName)
	if err == sql.ErrNoRows {
		now := time.Now().Unix()
		id := newID()
		_, err = tx.Exec(`
			INSERT INTO accounts (id, provider, email, name, avatar_url, token_json, quota_json,
				created_at, last_used, status, status_reason, is_active, tier)
			VALUES (?, 'google', ?, ?, '', '', NULL, ?, 0, 'pending', '', 0, ?)`,
			id, cleaned, cleanName, now, normTier,
		)
		if err != nil {
			_ = tx.Rollback()
			return false, err
		}
		if err := tx.Commit(); err != nil {
			return false, err
		}
		return true, nil
	}
	if err != nil {
		_ = tx.Rollback()
		return false, err
	}

	if normTier != "" {
		if _, err := tx.Exec(`UPDATE accounts SET tier = ? WHERE id = ?`, normTier, existingID); err != nil {
			_ = tx.Rollback()
			return false, err
		}
	}
	if cleanName != "" && strings.TrimSpace(existingName) == "" {
		if _, err := tx.Exec(`UPDATE accounts SET name = ? WHERE id = ?`, cleanName, existingID); err != nil {
			_ = tx.Rollback()
			return false, err
		}
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return false, nil
}

// UpdateAccountStatus updates account status and status_reason (case-insensitive email match).
// Clears validation_url automatically when status transitions away from validation_required.
func UpdateAccountStatus(email, status, reason string) error {
	return UpdateAccountStatusWithURL(email, status, reason, "")
}

// UpdateAccountStatusWithURL updates account status, reason, and validation_url (case-insensitive email match).
func UpdateAccountStatusWithURL(email, status, reason, validationURL string) error {
	conn, _, err := openDB()
	if err != nil {
		return err
	}
	defer conn.Close()
	st := strings.TrimSpace(status)
	valURL := strings.TrimSpace(validationURL)
	if st != "validation_required" {
		valURL = ""
	}
	res, err := conn.Exec(
		`UPDATE accounts SET status = ?, status_reason = ?, validation_url = ? WHERE LOWER(email) = LOWER(?)`,
		st, strings.TrimSpace(reason), valURL, strings.TrimSpace(email),
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("account %s not found", email)
	}
	return nil
}

// SetAccountCooldown persists a rate-limit cooldown timestamp (Unix seconds; 0 clears).
func SetAccountCooldown(email string, untilUnix int64) error {
	conn, _, err := openDB()
	if err != nil {
		return err
	}
	defer conn.Close()
	if untilUnix < 0 {
		untilUnix = 0
	}
	res, err := conn.Exec(
		`UPDATE accounts SET cooldown_until = ? WHERE LOWER(email) = LOWER(?)`,
		untilUnix, strings.TrimSpace(email),
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("account %s not found", email)
	}
	return nil
}

// SetActive marks one account active and clears others.
func SetActive(email string) error {
	conn, _, err := openDB()
	if err != nil {
		return err
	}
	defer conn.Close()
	tx, err := conn.Begin()
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE accounts SET is_active = 0`); err != nil {
		_ = tx.Rollback()
		return err
	}
	res, err := tx.Exec(`UPDATE accounts SET is_active = 1, last_used = ? WHERE email = ?`, time.Now().Unix(), email)
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	if n == 0 {
		_ = tx.Rollback()
		return fmt.Errorf("account %s not found", email)
	}
	return tx.Commit()
}

// UpdateTokenJSON writes encrypted token for email.
func UpdateTokenJSON(email string, token *Token) error {
	key, err := crypto.EnsureMasterKey()
	if err != nil {
		return err
	}
	raw, err := json.Marshal(token)
	if err != nil {
		return err
	}
	enc, err := crypto.EncryptValue(key, string(raw))
	if err != nil {
		return err
	}
	return updateColumn(email, "token_json", enc)
}

// UpdateQuotaJSON writes encrypted quota for email.
func UpdateQuotaJSON(email string, quota *Quota) error {
	key, err := crypto.EnsureMasterKey()
	if err != nil {
		return err
	}
	raw, err := json.Marshal(quota)
	if err != nil {
		return err
	}
	enc, err := crypto.EncryptValue(key, string(raw))
	if err != nil {
		return err
	}
	return updateColumn(email, "quota_json", enc)
}

// UpdateAccountTier sets or clears the plan tier tag for an account.
func UpdateAccountTier(email, tier string) error {
	norm, err := NormalizeTier(tier)
	if err != nil {
		return err
	}
	conn, _, err := openDB()
	if err != nil {
		return err
	}
	defer conn.Close()
	res, err := conn.Exec(`UPDATE accounts SET tier = ? WHERE email = ?`, norm, email)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("account %s not found", email)
	}
	return nil
}

// SetAccountTierIfEmpty sets tier only if the account does not already have one assigned.
func SetAccountTierIfEmpty(email, tier string) error {
	norm, err := NormalizeTier(tier)
	if err != nil || norm == "" {
		return err
	}
	conn, _, err := openDB()
	if err != nil {
		return err
	}
	defer conn.Close()
	_, err = conn.Exec(`UPDATE accounts SET tier = ? WHERE email = ? AND COALESCE(tier, '') = ''`, norm, email)
	return err
}

func updateColumn(email, column, value string) error {
	if column != "token_json" && column != "quota_json" {
		return fmt.Errorf("invalid column")
	}
	conn, _, err := openDB()
	if err != nil {
		return err
	}
	defer conn.Close()
	res, err := conn.Exec(fmt.Sprintf("UPDATE accounts SET %s = ? WHERE email = ?", column), value, email)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("account %s not found", email)
	}
	return nil
}

// RemoveAccount deletes a row by email.
func RemoveAccount(email string) error {
	conn, _, err := openDB()
	if err != nil {
		return err
	}
	defer conn.Close()
	res, err := conn.Exec(`DELETE FROM accounts WHERE email = ?`, email)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("account not found")
	}
	return nil
}

// ExportRawAccounts dumps rows as JSON (token fields stay encrypted).
func ExportRawAccounts(outputPath string) error {
	conn, _, err := openDB()
	if err != nil {
		return err
	}
	defer conn.Close()

	rows, err := conn.Query(`SELECT id, provider, email, token_json, quota_json, name, avatar_url, last_used, created_at, is_active FROM accounts`)
	if err != nil {
		return err
	}
	defer rows.Close()

	type row struct {
		ID        string `json:"id"`
		Provider  string `json:"provider"`
		Email     string `json:"email"`
		TokenJSON string `json:"token_json"`
		QuotaJSON string `json:"quota_json"`
		Name      string `json:"name"`
		AvatarURL string `json:"avatar_url"`
		LastUsed  int64  `json:"last_used"`
		CreatedAt int64  `json:"created_at"`
		IsActive  int    `json:"is_active"`
	}
	out := []row{}
	for rows.Next() {
		var r row
		var quota, name, avatar sql.NullString
		if err := rows.Scan(&r.ID, &r.Provider, &r.Email, &r.TokenJSON, &quota, &name, &avatar, &r.LastUsed, &r.CreatedAt, &r.IsActive); err != nil {
			return err
		}
		r.QuotaJSON = quota.String
		r.Name = name.String
		r.AvatarURL = avatar.String
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(outputPath, data, 0o600)
}

// ImportRawAccounts inserts missing accounts from a backup file.
func ImportRawAccounts(inputPath string) (int, error) {
	raw, err := os.ReadFile(inputPath)
	if err != nil {
		return 0, err
	}
	var items []map[string]any
	if err := json.Unmarshal(raw, &items); err != nil {
		return 0, err
	}
	if err := EnsureStore(); err != nil {
		return 0, err
	}
	conn, _, err := openDB()
	if err != nil {
		return 0, err
	}
	defer conn.Close()

	tx, err := conn.Begin()
	if err != nil {
		return 0, err
	}
	imported := 0
	now := time.Now().Unix()
	for _, acc := range items {
		email, _ := acc["email"].(string)
		email = strings.TrimSpace(email)
		if email == "" || !strings.Contains(email, "@") {
			continue
		}
		var exists string
		err := tx.QueryRow(`SELECT email FROM accounts WHERE email = ?`, email).Scan(&exists)
		if err == nil {
			continue
		}
		if err != sql.ErrNoRows {
			_ = tx.Rollback()
			return imported, err
		}
		tokenJSON, _ := acc["token_json"].(string)
		if tokenJSON == "" {
			continue
		}
		// Re-encrypt plaintext JSON tokens on import so DB never stores unencrypted OAuth credentials.
		trimmedTok := strings.TrimSpace(tokenJSON)
		if strings.HasPrefix(trimmedTok, "{") || strings.HasPrefix(trimmedTok, "[") {
			if key, kErr := crypto.EnsureMasterKey(); kErr == nil {
				if enc, eErr := crypto.EncryptValue(key, trimmedTok); eErr == nil {
					tokenJSON = enc
				}
			}
		}
		quotaJSON, _ := acc["quota_json"].(string)
		name, _ := acc["name"].(string)
		avatar, _ := acc["avatar_url"].(string)
		id, _ := acc["id"].(string)
		if id == "" {
			id = newID()
		}
		lastUsed := now
		if v, ok := acc["last_used"].(float64); ok {
			lastUsed = int64(v)
		}
		createdAt := now
		if v, ok := acc["created_at"].(float64); ok {
			createdAt = int64(v)
		}
		provider, _ := acc["provider"].(string)
		if provider == "" {
			provider = "google"
		}
		_, err = tx.Exec(
			`INSERT INTO accounts (id, provider, email, token_json, quota_json, name, avatar_url, last_used, created_at, is_active)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 0)`,
			id, provider, email, tokenJSON, nullIfEmpty(quotaJSON), name, avatar, lastUsed, createdAt,
		)
		if err != nil {
			_ = tx.Rollback()
			return imported, err
		}
		imported++
	}
	if err := tx.Commit(); err != nil {
		return imported, err
	}
	return imported, nil
}

// InjectTokenIntoStateDB writes unified OAuth into state.vscdb for product "ide".
func InjectTokenIntoStateDB(account *Account, product string) error {
	if account == nil || account.Token == nil {
		email := ""
		if account != nil {
			email = account.Email
		}
		return fmt.Errorf("no decrypted token for %s", email)
	}
	dbPath := paths.FindStateDB(product)
	if dbPath == "" {
		dbPath = paths.FindIDEStateDB()
	}
	if dbPath == "" {
		return fmt.Errorf("Antigravity state.vscdb not found for %s (install/run the app once)", product)
	}
	return injectTokenAtPath(account, dbPath)
}

// InjectTokenIntoIDE writes unified OAuth token into the IDE state.vscdb.
func InjectTokenIntoIDE(account *Account) error {
	return InjectTokenIntoStateDB(account, "ide")
}

func injectTokenAtPath(account *Account, dbPath string) error {
	if account == nil || account.Token == nil {
		email := ""
		if account != nil {
			email = account.Email
		}
		return fmt.Errorf("no decrypted token for %s", email)
	}

	access := account.Token.AccessToken
	refresh := account.Token.RefreshToken
	expiry := account.Token.ExpiryTimestamp
	if access == "" || refresh == "" {
		return fmt.Errorf("missing access or refresh token")
	}

	valueB64 := proto.CreateUnifiedOAuthToken(access, refresh, expiry)
	authStatus, err := json.Marshal(map[string]string{
		"name":   firstNonEmpty(account.Name, account.Email),
		"email":  account.Email,
		"apiKey": access,
	})
	if err != nil {
		return err
	}

	backupPath := dbPath + ".backup"
	_, statErr := os.Stat(dbPath)
	hasExisting := statErr == nil
	if hasExisting {
		if err := copyFile(dbPath, backupPath); err != nil {
			return fmt.Errorf("backup state db: %w", err)
		}
		_ = crypto.RestrictOwnerOnly(backupPath)
	}

	conn, err := openSQLite(dbPath, false)
	if err != nil {
		return err
	}
	closed := false
	closeConn := func() {
		if !closed {
			_ = conn.Close()
			closed = true
		}
	}
	defer closeConn()

	tx, err := conn.Begin()
	if err != nil {
		return err
	}
	rollback := func(cause error) error {
		_ = tx.Rollback()
		return cause
	}
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS ItemTable (key TEXT PRIMARY KEY, value TEXT)`); err != nil {
		return rollback(err)
	}
	upsert := func(k, v string) error {
		_, err := tx.Exec(`INSERT INTO ItemTable (key, value) VALUES (?, ?)
			ON CONFLICT(key) DO UPDATE SET value = excluded.value`, k, v)
		return err
	}
	if err := upsert("antigravityUnifiedStateSync.oauthToken", valueB64); err != nil {
		return rollback(err)
	}
	if err := upsert("antigravityAuthStatus", string(authStatus)); err != nil {
		return rollback(err)
	}
	if err := upsert("antigravityOnboarding", "true"); err != nil {
		return rollback(err)
	}
	if _, err := tx.Exec(`DELETE FROM ItemTable WHERE key = ?`, "google.antigravity"); err != nil {
		return rollback(err)
	}
	if err := tx.Commit(); err != nil {
		_ = tx.Rollback()
		closeConn()
		if hasExisting {
			if restoreErr := copyFile(backupPath, dbPath); restoreErr != nil {
				return fmt.Errorf("commit state db: %w (backup restore failed: %v)", err, restoreErr)
			}
		}
		return err
	}
	var quickCheck string
	if chkErr := conn.QueryRow(`PRAGMA quick_check`).Scan(&quickCheck); chkErr != nil || strings.ToLower(strings.TrimSpace(quickCheck)) != "ok" {
		closeConn()
		if hasExisting {
			if restoreErr := copyFile(backupPath, dbPath); restoreErr != nil {
				return fmt.Errorf("state db integrity check failed (%v / %q) and restore failed: %v", chkErr, quickCheck, restoreErr)
			}
		}
		return fmt.Errorf("state db integrity check failed (%v / %q); restored from backup", chkErr, quickCheck)
	}
	return nil
}

// GetSetting / SetSetting store JSON values in the settings table.
func GetSetting(key string) (string, bool) {
	conn, _, err := openDB()
	if err != nil {
		return "", false
	}
	defer conn.Close()
	var value string
	err = conn.QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&value)
	if err != nil {
		return "", false
	}
	return value, true
}

// SetSetting upserts a settings row.
func SetSetting(key, value string) error {
	conn, _, err := openDB()
	if err != nil {
		return err
	}
	defer conn.Close()
	_, err = conn.Exec(`INSERT INTO settings (key, value) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

// SetActiveForTarget records which account id is active on a product surface.
func SetActiveForTarget(targetKey, accountID string) error {
	return SetSetting("active_cloud_account."+targetKey, strconvQuote(accountID))
}

// GetActiveForTarget returns the active account id for a target.
func GetActiveForTarget(targetKey string) string {
	v, ok := GetSetting("active_cloud_account." + targetKey)
	if !ok {
		return ""
	}
	return unquoteJSONString(v)
}

func strconvQuote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func unquoteJSONString(s string) string {
	var out string
	if json.Unmarshal([]byte(s), &out) == nil {
		return out
	}
	return strings.Trim(s, `"`)
}

// GetIDEActiveEmail reads antigravityAuthStatus from the IDE DB.
func GetIDEActiveEmail() (string, error) {
	dbPath := paths.FindIDEStateDB()
	if dbPath == "" {
		return "", fmt.Errorf("IDE database not found")
	}
	conn, err := openSQLite(dbPath, false)
	if err != nil {
		return "", err
	}
	defer conn.Close()
	var value string
	err = conn.QueryRow(`SELECT value FROM ItemTable WHERE key = ?`, "antigravityAuthStatus").Scan(&value)
	if err != nil {
		return "", err
	}
	var auth struct {
		Email string `json:"email"`
	}
	if err := json.Unmarshal([]byte(value), &auth); err != nil {
		return "", err
	}
	if strings.TrimSpace(auth.Email) == "" {
		return "", fmt.Errorf("empty email in IDE auth status")
	}
	return auth.Email, nil
}

// ReadIDEOAuthToken extracts access/refresh/expiry from the IDE unified OAuth blob.
func ReadIDEOAuthToken() (access, refresh string, expiry int64, err error) {
	dbPath := paths.FindIDEStateDB()
	if dbPath == "" {
		return "", "", 0, fmt.Errorf("IDE database not found")
	}
	conn, err := openSQLite(dbPath, false)
	if err != nil {
		return "", "", 0, err
	}
	defer conn.Close()
	var value string
	err = conn.QueryRow(`SELECT value FROM ItemTable WHERE key = ?`, "antigravityUnifiedStateSync.oauthToken").Scan(&value)
	if err != nil {
		return "", "", 0, fmt.Errorf("no unified OAuth token in IDE: %w", err)
	}
	return proto.ExtractOAuthFromUnified(value)
}

// IsTokenExpired reports whether the access token is past expiry (seconds).
func IsTokenExpired(t *Token) bool {
	if t == nil || t.ExpiryTimestamp == 0 {
		return true
	}
	return time.Now().Unix() >= t.ExpiryTimestamp-60
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	dir := filepath.Dir(dst)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, filepath.Base(dst)+".tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := io.Copy(tmp, in); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, dst); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func newID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	// UUID-ish hex
	return hex.EncodeToString(b[:4]) + "-" + hex.EncodeToString(b[4:6]) + "-" +
		hex.EncodeToString(b[6:8]) + "-" + hex.EncodeToString(b[8:10]) + "-" + hex.EncodeToString(b[10:])
}
