package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/ala2524/anti/internal/paths"
)

const versionPrefix = "anti_enc_v1:"

var legacyPrefixes = []string{
	"agyred_enc_v1:",
	"agm_enc_v1:",
}

// MasterKey is a 32-byte AES-256 key.
type MasterKey []byte

var mkMu sync.Mutex

// EnsureMasterKey loads an existing key or creates a new standalone key in the agent dir.
// Standalone keys are plain 64-char hex files at ~/.antigravity-agent/.mk (mode 0600).
func EnsureMasterKey() (MasterKey, error) {
	mkMu.Lock()
	defer mkMu.Unlock()

	if key, err := LoadMasterKey(); err == nil {
		return key, nil
	}

	path := paths.MasterKeyPath()
	if st, err := os.Stat(path); err == nil && !st.IsDir() && st.Size() > 0 {
		return nil, fmt.Errorf("master key exists at %s but could not be loaded", path)
	}

	if _, err := paths.EnsureAgentDir(); err != nil {
		return nil, err
	}

	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return nil, err
	}
	hexKey := hex.EncodeToString(buf)
	if err := writeFileAtomic(path, []byte(hexKey+"\n"), 0o600); err != nil {
		return nil, fmt.Errorf("write master key: %w", err)
	}
	_ = RestrictOwnerOnly(path)
	return MasterKey(buf), nil
}

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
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

// LoadMasterKey resolves the master key (local .mk, keychain, or OSCrypt-encrypted .mk).
func LoadMasterKey() (MasterKey, error) {
	// 1. Plain hex .mk (agent dir preferred via FindMasterKeyPath)
	if mkPath := paths.FindMasterKeyPath(); mkPath != "" {
		raw, err := os.ReadFile(mkPath)
		if err == nil {
			if key, err := parseHexKey(strings.TrimSpace(string(raw))); err == nil {
				return key, nil
			}
			// Chromium OSCrypt / DPAPI blob
			if key, err := decryptSafeStorageKeyFile(raw); err == nil {
				return key, nil
			}
		}
	}

	// 2. System keychain (optional legacy source, disabled in isolated/portable modes)
	if !paths.ShouldIsolateDataDir() {
		if key, err := loadKeychainMasterKey(); err == nil && len(key) == 32 {
			return key, nil
		}
	}

	return nil, errors.New("master key not found")
}

func parseHexKey(s string) (MasterKey, error) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "\ufeff")
	if len(s) != 64 || !isHex(s) {
		return nil, errors.New("invalid hex key")
	}
	b, err := hex.DecodeString(s)
	if err != nil {
		return nil, err
	}
	if len(b) != 32 {
		return nil, errors.New("key must be 32 bytes")
	}
	return MasterKey(b), nil
}

func isHex(s string) bool {
	for _, c := range s {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

// DecryptValue decrypts an AES-256-GCM DB field (versioned or legacy).
func DecryptValue(key MasterKey, value string) (string, error) {
	if value == "" {
		return "", nil
	}
	if strings.HasPrefix(value, "{") || strings.HasPrefix(value, "[") {
		return value, nil
	}

	hasPrefix := false
	payload := value
	if strings.HasPrefix(value, versionPrefix) {
		payload = value[len(versionPrefix):]
		hasPrefix = true
	} else {
		for _, prefix := range legacyPrefixes {
			if strings.HasPrefix(value, prefix) {
				payload = value[len(prefix):]
				hasPrefix = true
				break
			}
		}
	}

	parts := strings.Split(payload, ":")
	if len(parts) != 3 {
		if hasPrefix {
			return "", errors.New("invalid encrypted value format")
		}
		return value, nil
	}

	if len(key) != 32 {
		return "", errors.New("master key must be 32 bytes")
	}

	iv, err := hex.DecodeString(parts[0])
	if err != nil {
		return "", fmt.Errorf("iv: %w", err)
	}
	if len(iv) == 0 {
		return "", errors.New("iv: empty nonce")
	}
	tag, err := hex.DecodeString(parts[1])
	if err != nil {
		return "", fmt.Errorf("tag: %w", err)
	}
	ct, err := hex.DecodeString(parts[2])
	if err != nil {
		return "", fmt.Errorf("ciphertext: %w", err)
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCMWithNonceSize(block, len(iv))
	if err != nil {
		return "", err
	}
	if len(tag) != gcm.Overhead() {
		return "", fmt.Errorf("tag: invalid length %d (want %d)", len(tag), gcm.Overhead())
	}

	combined := make([]byte, 0, len(ct)+len(tag))
	combined = append(combined, ct...)
	combined = append(combined, tag...)
	plain, err := gcm.Open(nil, iv, combined, nil)
	if err != nil {
		return "", fmt.Errorf("decrypt: %w", err)
	}
	return string(plain), nil
}

// EncryptValue encrypts plaintext to the versioned AES-GCM format.
func EncryptValue(key MasterKey, text string) (string, error) {
	if len(key) != 32 {
		return "", errors.New("master key must be 32 bytes")
	}
	iv := make([]byte, 16)
	if _, err := rand.Read(iv); err != nil {
		return "", err
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCMWithNonceSize(block, len(iv))
	if err != nil {
		return "", err
	}

	sealed := gcm.Seal(nil, iv, []byte(text), nil)
	if len(sealed) < gcm.Overhead() {
		return "", errors.New("seal produced short output")
	}
	ct := sealed[:len(sealed)-gcm.Overhead()]
	tag := sealed[len(sealed)-gcm.Overhead():]

	return fmt.Sprintf("%s%s:%s:%s",
		versionPrefix,
		hex.EncodeToString(iv),
		hex.EncodeToString(tag),
		hex.EncodeToString(ct),
	), nil
}

func decryptSafeStorageKeyFile(blob []byte) (MasterKey, error) {
	if key, err := dpapiUnprotect(blob); err == nil {
		if mk, err := parseHexKey(strings.TrimSpace(string(key))); err == nil {
			return mk, nil
		}
	}

	if len(blob) > 15 && string(blob[:3]) == "v10" {
		osKey, err := loadOSCryptKey()
		if err != nil {
			return nil, err
		}
		nonce := blob[3:15]
		ciphertext := blob[15:]
		block, err := aes.NewCipher(osKey)
		if err != nil {
			return nil, err
		}
		gcm, err := cipher.NewGCM(block)
		if err != nil {
			return nil, err
		}
		plain, err := gcm.Open(nil, nonce, ciphertext, nil)
		if err != nil {
			return nil, err
		}
		return parseHexKey(strings.TrimSpace(string(plain)))
	}

	return nil, errors.New("unsupported .mk format")
}

func loadOSCryptKey() ([]byte, error) {
	lsPath := paths.FindLocalStatePath()
	if lsPath == "" {
		return nil, errors.New("Local State not found")
	}
	raw, err := os.ReadFile(lsPath)
	if err != nil {
		return nil, err
	}
	var ls struct {
		OSCrypt struct {
			EncryptedKey string `json:"encrypted_key"`
		} `json:"os_crypt"`
	}
	if err := json.Unmarshal(raw, &ls); err != nil {
		return nil, err
	}
	if ls.OSCrypt.EncryptedKey == "" {
		return nil, errors.New("os_crypt.encrypted_key missing")
	}

	decoded, err := base64.StdEncoding.DecodeString(ls.OSCrypt.EncryptedKey)
	if err != nil {
		return nil, err
	}
	if len(decoded) > 5 && string(decoded[:5]) == "DPAPI" {
		decoded = decoded[5:]
	}
	return dpapiUnprotect(decoded)
}

// KeySource describes where the key was loaded from (for doctor).
func KeySource() string {
	if p := paths.FindMasterKeyPath(); p != "" {
		return p
	}
	if _, err := loadKeychainMasterKey(); err == nil {
		return "keychain:AntigravityManager/MasterKey"
	}
	return ""
}

// EnsureParentDir is a small helper for tests / callers.
func EnsureParentDir(path string) error {
	return os.MkdirAll(filepath.Dir(path), 0o700)
}
