package crypto

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEnsureAndLoadMasterKey(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("ANTI_DATA_DIR", dir)
	t.Setenv("AGYRED_DATA_DIR", "")
	t.Setenv("AGM_DATA_DIR", "")
	t.Setenv("ANTIGRAVITY_AGENT_DIR", "")

	k1, err := EnsureMasterKey()
	if err != nil {
		t.Fatalf("EnsureMasterKey failed: %v", err)
	}
	if len(k1) != 32 {
		t.Fatalf("expected 32-byte key, got %d", len(k1))
	}

	mkPath := filepath.Join(dir, ".mk")
	raw, err := os.ReadFile(mkPath)
	if err != nil {
		t.Fatalf("read .mk: %v", err)
	}
	if len(strings.TrimSpace(string(raw))) != 64 {
		t.Fatalf("expected 64-char hex in .mk, got %q", string(raw))
	}

	k2, err := LoadMasterKey()
	if err != nil {
		t.Fatalf("LoadMasterKey failed: %v", err)
	}
	if string(k1) != string(k2) {
		t.Fatal("loaded key differs from ensured key")
	}

	k3, err := EnsureMasterKey()
	if err != nil {
		t.Fatalf("second EnsureMasterKey failed: %v", err)
	}
	if string(k1) != string(k3) {
		t.Fatal("second EnsureMasterKey generated a different key")
	}
}

func TestEnsureMasterKeyDoesNotOverwriteCorruptFile(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("ANTI_DATA_DIR", dir)
	t.Setenv("AGYRED_DATA_DIR", "")
	t.Setenv("AGM_DATA_DIR", "")
	t.Setenv("ANTIGRAVITY_AGENT_DIR", "")

	mkPath := filepath.Join(dir, ".mk")
	corrupt := "not-a-valid-key-do-not-overwrite\n"
	if err := os.WriteFile(mkPath, []byte(corrupt), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := EnsureMasterKey(); err == nil {
		t.Fatal("expected error when existing non-empty .mk cannot be loaded")
	}

	got, err := os.ReadFile(mkPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != corrupt {
		t.Fatalf("corrupt .mk was overwritten: got %q", string(got))
	}
}

func TestEncryptDecryptRoundTripAndLegacy(t *testing.T) {
	key := MasterKey(make([]byte, 32))
	for i := range key {
		key[i] = byte(i + 1)
	}

	plaintext := `{"access_token":"abc","refresh_token":"xyz"}`
	enc, err := EncryptValue(key, plaintext)
	if err != nil {
		t.Fatalf("EncryptValue: %v", err)
	}
	if !strings.HasPrefix(enc, versionPrefix) {
		t.Fatalf("expected prefix %q, got %q", versionPrefix, enc)
	}

	dec, err := DecryptValue(key, enc)
	if err != nil {
		t.Fatalf("DecryptValue(versioned): %v", err)
	}
	if dec != plaintext {
		t.Fatalf("got %q, want %q", dec, plaintext)
	}

	// Legacy prefixes (agyred_enc_v1:, agm_enc_v1:)
	rawCipher := strings.TrimPrefix(enc, versionPrefix)
	for _, prefix := range legacyPrefixes {
		legacy := prefix + rawCipher
		decLegacy, err := DecryptValue(key, legacy)
		if err != nil {
			t.Fatalf("DecryptValue(%s): %v", prefix, err)
		}
		if decLegacy != plaintext {
			t.Fatalf("%s: got %q, want %q", prefix, decLegacy, plaintext)
		}
	}

	// Unprefixed iv:tag:ct
	unprefixed := strings.TrimPrefix(enc, versionPrefix)
	decUnprefixed, err := DecryptValue(key, unprefixed)
	if err != nil {
		t.Fatalf("DecryptValue(unprefixed): %v", err)
	}
	if decUnprefixed != plaintext {
		t.Fatalf("got %q, want %q", decUnprefixed, plaintext)
	}

	// JSON and empty passthrough
	if got, err := DecryptValue(key, ""); err != nil || got != "" {
		t.Fatalf("empty passthrough failed: %q, %v", got, err)
	}
	if got, err := DecryptValue(key, `{"a":1}`); err != nil || got != `{"a":1}` {
		t.Fatalf("json object passthrough failed: %q, %v", got, err)
	}
	if got, err := DecryptValue(key, `[1,2]`); err != nil || got != `[1,2]` {
		t.Fatalf("json array passthrough failed: %q, %v", got, err)
	}
}

func TestDecryptValueRejectsMalformedAndZeroIV(t *testing.T) {
	key := MasterKey(make([]byte, 32))
	for i := range key {
		key[i] = byte(i + 1)
	}

	// Empty IV previously panicked in cipher.NewGCMWithNonceSize(block, 0).
	if _, err := DecryptValue(key, versionPrefix+":00112233445566778899aabbccddeeff:aabb"); err == nil {
		t.Fatal("expected error for empty IV")
	}

	// Corrupted prefixed format with != 3 parts must error, not return raw ciphertext.
	if _, err := DecryptValue(key, versionPrefix+"corrupt"); err == nil {
		t.Fatal("expected error for malformed prefixed ciphertext")
	}
	for _, prefix := range legacyPrefixes {
		if _, err := DecryptValue(key, prefix+"corrupt"); err == nil {
			t.Fatalf("expected error for malformed legacy prefixed ciphertext (%s)", prefix)
		}
	}

	// Invalid tag length
	if _, err := DecryptValue(key, versionPrefix+"00112233445566778899aabb:0011:aabb"); err == nil {
		t.Fatal("expected error for invalid GCM tag length")
	}

	// Wrong key length
	shortKey := MasterKey(make([]byte, 16))
	if _, err := EncryptValue(shortKey, "hello"); err == nil {
		t.Fatal("expected error for non-32-byte key in EncryptValue")
	}
	if _, err := DecryptValue(shortKey, versionPrefix+"00112233445566778899aabb:00112233445566778899aabbccddeeff:aabb"); err == nil {
		t.Fatal("expected error for non-32-byte key in DecryptValue")
	}
}

func TestSafeStorageAndDPAPIEdgeCases(t *testing.T) {
	if _, err := dpapiUnprotect(nil); err == nil {
		t.Fatal("expected error for empty DPAPI blob")
	}
	if _, err := decryptSafeStorageKeyFile([]byte("unsupported")); err == nil {
		t.Fatal("expected error for unsupported .mk blob")
	}
	if _, err := parseHexKey("\ufeff" + strings.Repeat("ab", 32)); err != nil {
		t.Fatalf("expected BOM-prefixed hex key to parse, got: %v", err)
	}
}
