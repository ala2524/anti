package credstore

import (
	"encoding/base64"
	"encoding/hex"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/ala2524/agyred/internal/db"
)

func TestBuildAndParsePayloadRoundTrip(t *testing.T) {
	in := &db.Token{
		AccessToken:     "ya29.a'b\"c$d\\n\u00e9",
		RefreshToken:    "1//0g'refresh$token",
		TokenType:       "Bearer",
		ExpiryTimestamp: 1700000123,
	}
	raw, err := buildPayload(in)
	if err != nil {
		t.Fatalf("buildPayload failed: %v", err)
	}
	if !strings.Contains(raw, ".000000Z") {
		t.Fatalf("expected antigravity expiry suffix in %s", raw)
	}

	got, err := parsePayload(raw)
	if err != nil {
		t.Fatalf("parsePayload failed: %v", err)
	}
	if got.AccessToken != in.AccessToken {
		t.Errorf("AccessToken = %q, want %q", got.AccessToken, in.AccessToken)
	}
	if got.RefreshToken != in.RefreshToken {
		t.Errorf("RefreshToken = %q, want %q", got.RefreshToken, in.RefreshToken)
	}
	if got.TokenType != "Bearer" {
		t.Errorf("TokenType = %q, want Bearer", got.TokenType)
	}
	if got.ExpiryTimestamp != in.ExpiryTimestamp {
		t.Errorf("ExpiryTimestamp = %d, want %d", got.ExpiryTimestamp, in.ExpiryTimestamp)
	}
}

func TestBuildPayloadValidation(t *testing.T) {
	if err := WriteToken(nil); err == nil {
		t.Fatal("expected error for nil token")
	}
	if _, err := buildPayload(&db.Token{AccessToken: "", RefreshToken: "r"}); err == nil {
		t.Fatal("expected error for empty access token")
	}
	if _, err := buildPayload(&db.Token{AccessToken: "a", RefreshToken: ""}); err == nil {
		t.Fatal("expected error for empty refresh token")
	}
}

func TestParsePayloadEdgeCases(t *testing.T) {
	// UTF-8 BOM + RFC3339 + epoch 0 + optional email
	withBOM := "\uFEFF" + `{"token":{"access_token":"acc","refresh_token":"ref","expiry":"1970-01-01T00:00:00Z"},"email":"user@example.com"}`
	tok, err := parsePayload(withBOM)
	if err != nil {
		t.Fatalf("parsePayload BOM failed: %v", err)
	}
	if tok.ExpiryTimestamp != 0 {
		t.Errorf("ExpiryTimestamp = %d, want 0", tok.ExpiryTimestamp)
	}
	if tok.TokenType != "Bearer" {
		t.Errorf("TokenType = %q, want Bearer default", tok.TokenType)
	}
	if tok.Email != "user@example.com" {
		t.Errorf("Email = %q, want user@example.com", tok.Email)
	}

	// Missing expiry defaults to ~now + 3600
	before := time.Now().Unix() + 3500
	noExp, err := parsePayload(`{"token":{"access_token":"acc","refresh_token":"ref"}}`)
	if err != nil {
		t.Fatalf("parsePayload no expiry failed: %v", err)
	}
	if noExp.ExpiryTimestamp < before {
		t.Errorf("expected default future expiry, got %d", noExp.ExpiryTimestamp)
	}

	// Missing tokens error
	if _, err := parsePayload(`{"token":{"access_token":"acc"}}`); err == nil {
		t.Fatal("expected error when refresh_token is missing")
	}
	if _, err := parsePayload(`not-json`); err == nil {
		t.Fatal("expected error for invalid json")
	}
}

func TestDecodeCredentialBlob(t *testing.T) {
	sample := `{"token":{"access_token":"a'b","refresh_token":"r$1"}}`

	// Plain UTF-8 with BOM and trailing NULs + whitespace
	utf8BOM := append([]byte{0xEF, 0xBB, 0xBF}, []byte(sample+"\x00\x00\n")...)
	if got := decodeCredentialBlob(utf8BOM); got != sample {
		t.Errorf("UTF-8 BOM decode = %q, want %q", got, sample)
	}

	// UTF-16LE with BOM
	u16 := utf16.Encode([]rune(sample))
	utf16BOM := make([]byte, 2+2*len(u16))
	utf16BOM[0], utf16BOM[1] = 0xFF, 0xFE
	for i, c := range u16 {
		utf16BOM[2+2*i] = byte(c)
		utf16BOM[2+2*i+1] = byte(c >> 8)
	}
	if got := decodeCredentialBlob(utf16BOM); got != sample {
		t.Errorf("UTF-16LE BOM decode = %q, want %q", got, sample)
	}

	// UTF-16LE without BOM
	if got := decodeCredentialBlob(utf16BOM[2:]); got != sample {
		t.Errorf("UTF-16LE no-BOM decode = %q, want %q", got, sample)
	}

	// go-keyring-base64: prefix
	keyringVal := macPrefix + base64.StdEncoding.EncodeToString([]byte(sample))
	if got := decodeCredentialBlob([]byte(keyringVal + "\n")); got != sample {
		t.Errorf("go-keyring-base64 decode = %q, want %q", got, sample)
	}

	// Raw base64 JSON
	rawB64 := base64.StdEncoding.EncodeToString([]byte(sample))
	if got := decodeCredentialBlob([]byte(rawB64)); got != sample {
		t.Errorf("raw base64 decode = %q, want %q", got, sample)
	}

	// Hex-encoded JSON (macOS security -w behavior on special chars)
	hexJSON := hex.EncodeToString([]byte(sample))
	if got := decodeCredentialBlob([]byte(hexJSON)); got != sample {
		t.Errorf("hex JSON decode = %q, want %q", got, sample)
	}

	// Empty blob
	if got := decodeCredentialBlob(nil); got != "" {
		t.Errorf("empty decode = %q, want empty", got)
	}
}
