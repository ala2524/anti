package credstore

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/ala2524/anti/internal/db"
)

const (
	serviceName        = "gemini"
	accountName        = "antigravity"
	macPrefix          = "go-keyring-base64:"
	nativeTarget       = "gemini:antigravity" // @napi-rs/keyring target on Linux/Windows
	legacyNativeTarget = "gemini/antigravity" // legacy keytar target on Windows
)

// WriteToken writes the Antigravity credential-store payload used by the agy CLI.
func WriteToken(token *db.Token) error {
	if token == nil {
		return fmt.Errorf("nil token")
	}
	payload, err := buildPayload(token)
	if err != nil {
		return err
	}

	switch runtime.GOOS {
	case "darwin":
		return writeMacOSKeychain(payload)
	case "linux":
		return writeLinuxSecretTool(payload)
	case "windows":
		return writeWindowsCredential(payload)
	default:
		return fmt.Errorf("credential store not supported on %s", runtime.GOOS)
	}
}

// ReadToken reads the current Antigravity credential-store token (if any).
func ReadToken() (*db.Token, error) {
	raw, err := readRawPayload()
	if err != nil {
		return nil, err
	}
	return parsePayload(raw)
}

// Status describes whether a credential exists.
func Status() (present bool, detail string) {
	raw, err := readRawPayload()
	if err != nil {
		return false, err.Error()
	}
	tok, err := parsePayload(raw)
	if err != nil {
		return true, "present (parse error: " + err.Error() + ")"
	}
	if tok.Email != "" {
		return true, tok.Email
	}
	return true, "present (no email in payload)"
}

func buildPayload(token *db.Token) (string, error) {
	if token.AccessToken == "" || token.RefreshToken == "" {
		return "", fmt.Errorf("credential payload missing tokens")
	}
	// Match antigravityCredentialStore.ts:
	// new Date(ts*1000).toISOString().replace(/\.(\d{3})Z$/, '.$1000Z')
	expiry := time.Unix(token.ExpiryTimestamp, 0).UTC().Format("2006-01-02T15:04:05.000") + "000Z"
	body := map[string]any{
		"token": map[string]any{
			"access_token":  token.AccessToken,
			"token_type":    firstNonEmpty(token.TokenType, "Bearer"),
			"refresh_token": token.RefreshToken,
			"expiry":        expiry,
		},
		"auth_method": "consumer",
	}
	// Optional: some clients ignore extra fields; keep payload minimal like the app.
	raw, err := json.Marshal(body)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func parsePayload(raw string) (*db.Token, error) {
	cleaned := strings.TrimSpace(strings.TrimPrefix(raw, "\uFEFF"))
	var body struct {
		Token struct {
			AccessToken  string `json:"access_token"`
			RefreshToken string `json:"refresh_token"`
			TokenType    string `json:"token_type"`
			Expiry       string `json:"expiry"`
			Email        string `json:"email"`
		} `json:"token"`
		AuthMethod string `json:"auth_method"`
		Email      string `json:"email"`
	}
	if err := json.Unmarshal([]byte(cleaned), &body); err != nil {
		return nil, fmt.Errorf("parse credential payload: %w", err)
	}
	if body.Token.AccessToken == "" || body.Token.RefreshToken == "" {
		return nil, fmt.Errorf("credential payload missing tokens")
	}
	var expiry int64
	hasExpiry := false
	if body.Token.Expiry != "" {
		// Accept both ...000Z and standard RFC3339
		for _, layout := range []string{
			"2006-01-02T15:04:05.000000Z",
			time.RFC3339Nano,
			time.RFC3339,
		} {
			if t, err := time.Parse(layout, body.Token.Expiry); err == nil {
				expiry = t.Unix()
				hasExpiry = true
				break
			}
		}
	}
	if !hasExpiry {
		expiry = time.Now().Unix() + 3600
	}
	return &db.Token{
		AccessToken:     body.Token.AccessToken,
		RefreshToken:    body.Token.RefreshToken,
		TokenType:       firstNonEmpty(body.Token.TokenType, "Bearer"),
		ExpiryTimestamp: expiry,
		Email:           firstNonEmpty(body.Email, body.Token.Email),
	}, nil
}

// decodeCredentialBlob normalizes raw credential bytes (handling UTF-8 BOM,
// UTF-16LE with or without BOM, trailing NULs, go-keyring-base64, raw base64, and hex JSON).
func decodeCredentialBlob(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}
	var text string
	switch {
	case len(raw) >= 2 && raw[0] == 0xFF && raw[1] == 0xFE:
		text = decodeUTF16LE(raw[2:])
	case len(raw) >= 4 && len(raw)%2 == 0 && raw[0] != 0 && raw[1] == 0 && raw[3] == 0:
		text = decodeUTF16LE(raw)
	default:
		text = string(bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF}))
	}
	text = strings.TrimRight(strings.TrimSpace(text), "\x00")
	return decodeCredentialText(text)
}

func decodeUTF16LE(b []byte) string {
	n := len(b) / 2
	u16 := make([]uint16, n)
	for i := 0; i < n; i++ {
		u16[i] = uint16(b[2*i]) | uint16(b[2*i+1])<<8
	}
	return string(utf16.Decode(u16))
}

func decodeCredentialText(raw string) string {
	value := strings.TrimSpace(strings.TrimPrefix(strings.Trim(raw, "\x00"), "\uFEFF"))
	if value == "" {
		return ""
	}
	if strings.HasPrefix(value, macPrefix) {
		if decoded, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(value, macPrefix)); err == nil {
			return strings.TrimSpace(strings.TrimPrefix(string(decoded), "\uFEFF"))
		}
		return value
	}
	if strings.HasPrefix(value, "{") {
		return value
	}
	if decoded, err := base64.StdEncoding.DecodeString(value); err == nil {
		s := strings.TrimSpace(strings.TrimPrefix(string(decoded), "\uFEFF"))
		if strings.HasPrefix(s, "{") {
			return s
		}
	}
	if len(value)%2 == 0 {
		if decoded, err := hex.DecodeString(value); err == nil {
			s := strings.TrimSpace(strings.TrimPrefix(string(decoded), "\uFEFF"))
			if strings.HasPrefix(s, "{") {
				return s
			}
		}
	}
	return value
}

func readRawPayload() (string, error) {
	switch runtime.GOOS {
	case "darwin":
		return readMacOSKeychain()
	case "linux":
		return readLinuxSecretTool()
	case "windows":
		return readWindowsCredential()
	default:
		return "", fmt.Errorf("unsupported OS %s", runtime.GOOS)
	}
}

func writeMacOSKeychain(payload string) error {
	value := macPrefix + base64.StdEncoding.EncodeToString([]byte(payload))
	// Pipe commands to `security -i` over stdin so OAuth tokens never appear in process argv (`ps aux`).
	var script strings.Builder
	for i := 0; i < 10; i++ {
		if err := exec.Command("security", "delete-generic-password", "-s", serviceName, "-a", accountName).Run(); err != nil {
			break
		}
	}
	fmt.Fprintf(&script, "add-generic-password -U -s %q -a %q -w %q -A\n", serviceName, accountName, value)
	cmd := exec.Command("security", "-i")
	cmd.Stdin = strings.NewReader(script.String())
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("keychain write: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	// Verify round-trip
	got, err := readMacOSKeychain()
	if err != nil {
		return fmt.Errorf("keychain write verify read: %w", err)
	}
	if _, err := parsePayload(got); err != nil {
		return fmt.Errorf("keychain write verify: %w", err)
	}
	return nil
}

func readMacOSKeychain() (string, error) {
	cmd := exec.Command("security", "find-generic-password",
		"-s", serviceName,
		"-a", accountName,
		"-w",
	)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg != "" {
			return "", fmt.Errorf("keychain read: %w (%s)", err, msg)
		}
		return "", fmt.Errorf("keychain read: %w", err)
	}
	decoded := decodeCredentialBlob(stdout.Bytes())
	if decoded == "" {
		return "", fmt.Errorf("keychain read: empty credential payload")
	}
	return decoded, nil
}

func writeLinuxSecretTool(payload string) error {
	if _, err := exec.LookPath("secret-tool"); err != nil {
		return fmt.Errorf("install secret-tool (libsecret) to write Antigravity CLI credentials: %w", err)
	}
	cmd := exec.Command("secret-tool", "store", "--label=gemini", "service", serviceName, "username", accountName)
	cmd.Stdin = strings.NewReader(payload)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("secret-tool store: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func readLinuxSecretTool() (string, error) {
	if _, err := exec.LookPath("secret-tool"); err != nil {
		return "", fmt.Errorf("install secret-tool (libsecret) to read Antigravity CLI credentials: %w", err)
	}
	cmd := exec.Command("secret-tool", "lookup", "service", serviceName, "username", accountName)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg != "" {
			return "", fmt.Errorf("secret-tool lookup: %w (%s)", err, msg)
		}
		return "", fmt.Errorf("no gemini/antigravity secret in secret-tool: %w", err)
	}
	decoded := decodeCredentialBlob(stdout.Bytes())
	if decoded == "" {
		return "", fmt.Errorf("empty gemini/antigravity secret in secret-tool")
	}
	return decoded, nil
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
