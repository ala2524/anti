package proto

import (
	"encoding/base64"
	"testing"
)

func TestCreateUnifiedOAuthTokenRoundTripShape(t *testing.T) {
	b64 := CreateUnifiedOAuthToken("access-token-abc", "refresh-token-def", 1700001234)
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) < 20 {
		t.Fatalf("unexpected short payload: %d", len(raw))
	}
	// Outer should be field 1 length-delimited: tag = (1<<3)|2 = 10
	if raw[0] != 10 {
		t.Fatalf("expected outer field1 tag 0x0a, got 0x%02x", raw[0])
	}
}

func TestCreateUnifiedStateEntry(t *testing.T) {
	entry := CreateUnifiedStateEntry("userStatusSentinelKey", []byte{1, 2, 3, 4, 5})
	raw, err := base64.StdEncoding.DecodeString(entry)
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) == 0 {
		t.Fatal("empty entry")
	}
}

func TestExtractOAuthFromUnified(t *testing.T) {
	b64 := CreateUnifiedOAuthToken("access-token-abc", "refresh-token-def", 1700001234)
	access, refresh, expiry, err := ExtractOAuthFromUnified(b64)
	if err != nil {
		t.Fatal(err)
	}
	if access != "access-token-abc" || refresh != "refresh-token-def" {
		t.Fatalf("got access=%q refresh=%q", access, refresh)
	}
	if expiry != 1700001234 {
		t.Fatalf("expiry=%d", expiry)
	}
}

func TestExtractOAuthFromUnifiedEdgeCases(t *testing.T) {
	// Malformed inputs must error cleanly
	for _, bad := range []string{"", "!!!not-base64!!!", base64.StdEncoding.EncodeToString([]byte{0x00})} {
		if _, _, _, err := ExtractOAuthFromUnified(bad); err == nil {
			t.Fatalf("expected error for %q", bad)
		}
	}

	// Overflowing length varint must not panic (previously caused negative slice bounds panic)
	overflowMsg := []byte{
		(1 << 3) | 2,                         // field 1, wire 2
		0xff, 0xff, 0xff, 0xff, 0xff, 0x7f,   // huge length
		0x01, 0x02,
	}
	if _, _, _, err := ExtractOAuthFromUnified(base64.StdEncoding.EncodeToString(overflowMsg)); err == nil {
		t.Fatal("expected error for overflowing length varint")
	}
	if _, ok := getVarintField(overflowMsg, 1); ok {
		t.Fatal("expected getVarintField to reject overflowing length")
	}

	// Wire types 1 (64-bit) and 5 (32-bit) before valid fields should be skipped safely.
	oauthWithUnknownFixed := append([]byte{}, encodeVarintField(9, 1)...)
	oauthWithUnknownFixed = append(oauthWithUnknownFixed, (10<<3)|1, 1, 2, 3, 4, 5, 6, 7, 8) // 64-bit
	oauthWithUnknownFixed = append(oauthWithUnknownFixed, (11<<3)|5, 1, 2, 3, 4)             // 32-bit
	oauthWithUnknownFixed = append(oauthWithUnknownFixed, createOAuthInfo("acc-1", "ref-1", 1700009999)...)

	// Multiple outer field 1 entries: userStatusSentinelKey first, oauthTokenInfoSentinelKey second.
	topic1 := createUnifiedTopicEntry("userStatusSentinelKey", []byte("ignored"))
	topic2 := createUnifiedTopicEntry("oauthTokenInfoSentinelKey", oauthWithUnknownFixed)
	combined := append(topic1, topic2...)

	// Also test unpadded RawStdEncoding
	unpadded := base64.RawStdEncoding.EncodeToString(combined)
	access, refresh, expiry, err := ExtractOAuthFromUnified(unpadded)
	if err != nil {
		t.Fatalf("ExtractOAuthFromUnified failed: %v", err)
	}
	if access != "acc-1" || refresh != "ref-1" || expiry != 1700009999 {
		t.Fatalf("unexpected extracted values: access=%q refresh=%q expiry=%d", access, refresh, expiry)
	}
}
