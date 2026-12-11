package apikey

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ala2524/anti/internal/db"
)

func setupKeyTestDB(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("ANTI_DATA_DIR", dir)
	t.Setenv("ANTI_DB_PATH", filepath.Join(dir, "cloud_accounts.db"))
	t.Setenv("AGM_DATA_DIR", "")
	t.Setenv("AGM_DB_PATH", "")
	t.Setenv("ANTIGRAVITY_AGENT_DIR", "")
	if err := db.EnsureStore(); err != nil {
		t.Fatalf("EnsureStore: %v", err)
	}
}

func TestGenerateAuthenticateAndEnforcePolicies(t *testing.T) {
	setupKeyTestDB(t)

	plain, prefix, hash, err := GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(plain, KeyPrefixString) || len(prefix) != 14 || len(hash) != 64 {
		t.Fatalf("unexpected generated key metadata: prefix=%q hashLen=%d", prefix, len(hash))
	}

	rec, err := db.CreateAPIKey(&db.APIKeyRecord{
		Name:             "test-cursor",
		KeyPrefix:        prefix,
		KeyHash:          hash,
		RoutingMode:      "pinned",
		AllowedProviders: []string{"codex"},
		AllowedModels:    []string{"gpt-5.6-*"},
		RPMLimit:         2,
		DailyReqLimit:    3,
		Enabled:          true,
	})
	if err != nil {
		t.Fatal(err)
	}

	now := time.Unix(1750000000, 0).UTC()
	mgr := NewManager()
	mgr.nowFn = func() time.Time { return now }

	// Authenticate valid key
	authed, err := mgr.Authenticate("Bearer " + plain)
	if err != nil || authed.ID != rec.ID {
		t.Fatalf("expected valid auth, got authed=%#v err=%v", authed, err)
	}

	// Reject wrong key
	if _, err := mgr.Authenticate("Bearer wrong-val"); err == nil {
		t.Fatalf("expected invalid key rejection")
	}

	// Reject disallowed provider / model
	if err := mgr.AuthorizeRequest(authed, "openai", "gpt-5.6-sol"); err == nil {
		t.Fatalf("expected provider_not_allowed error")
	}
	if err := mgr.AuthorizeRequest(authed, "codex", "other-model"); err == nil {
		t.Fatalf("expected model_not_allowed error")
	}

	// Sliding window RPM=2 allows 2 requests, rejects 3rd
	if err := mgr.AuthorizeRequest(authed, "codex", "gpt-5.6-sol"); err != nil {
		t.Fatalf("req 1 failed: %v", err)
	}
	if err := mgr.AuthorizeRequest(authed, "codex", "codex/gpt-5.6-terra"); err != nil {
		t.Fatalf("req 2 failed: %v", err)
	}
	if err := mgr.AuthorizeRequest(authed, "codex", "gpt-5.6-sol"); err == nil {
		t.Fatalf("req 3 should fail with 429 RPM limit")
	} else if pe, ok := err.(*PolicyError); !ok || pe.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("expected 429 PolicyError, got %#v", err)
	}

	// Advance clock > 60s -> RPM resets, then daily limit (3) blocks after 3 logged requests
	now = now.Add(65 * time.Second)
	for i := 0; i < 3; i++ {
		_ = db.RecordProxyUsage(&db.ProxyUsageLog{
			Timestamp:  now.Unix(),
			APIKeyID:   rec.ID,
			ProviderID: "codex",
			Model:      "gpt-5.6-sol",
			StatusCode: 200,
		})
	}
	if err := mgr.AuthorizeRequest(authed, "codex", "gpt-5.6-sol"); err == nil {
		t.Fatalf("expected daily limit error")
	} else if pe, ok := err.(*PolicyError); !ok || pe.Code != "daily_limit_exceeded" {
		t.Fatalf("expected daily_limit_exceeded, got %#v", err)
	}

	// Disabled & expired key checks
	_ = db.SetAPIKeyEnabled(rec.ID, false)
	if _, err := mgr.Authenticate(plain); err == nil {
		t.Fatalf("expected disabled key rejection")
	}
}
