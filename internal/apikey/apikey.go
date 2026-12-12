package apikey

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/ala2524/anti/internal/db"
)

const KeyPrefixString = "anti_sk_"

// PolicyError describes an authentication, authorization, or rate-limit rejection for a local API key.
type PolicyError struct {
	StatusCode int
	Code       string
	Message    string
	RetryAfter time.Duration
}

func (e *PolicyError) Error() string {
	return fmt.Sprintf("%s (%d): %s", e.Code, e.StatusCode, e.Message)
}

// GenerateKey creates a cryptographically random `anti_sk_...` key, its display prefix, and SHA-256 hex digest.
func GenerateKey() (plaintext, prefix, hash string, err error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", "", "", err
	}
	plaintext = KeyPrefixString + base64.RawURLEncoding.EncodeToString(raw)
	if len(plaintext) >= 14 {
		prefix = plaintext[:14]
	} else {
		prefix = plaintext
	}
	hash = HashKey(plaintext)
	return plaintext, prefix, hash, nil
}

// HashKey returns the SHA-256 hex digest of a plaintext local API key.
func HashKey(plaintext string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(plaintext)))
	return hex.EncodeToString(sum[:])
}

// Manager enforces authentication, allowlists, sliding-window RPM, and daily request caps.
type Manager struct {
	mu            sync.Mutex
	windows       map[string][]time.Time
	inFlightDaily map[string]dailyInFlight
	nowFn         func() time.Time
}

type dailyInFlight struct {
	day   string
	count int
}

// NewManager initializes a local API key policy manager.
func NewManager() *Manager {
	return &Manager{
		windows:       map[string][]time.Time{},
		inFlightDaily: map[string]dailyInFlight{},
		nowFn:         time.Now,
	}
}

func (m *Manager) now() time.Time {
	if m != nil && m.nowFn != nil {
		return m.nowFn()
	}
	return time.Now()
}

// Authenticate validates a Bearer token against SHA-256 hashes in SQLite, checking enabled & expiration status.
func (m *Manager) Authenticate(bearerToken string) (*db.APIKeyRecord, error) {
	tok := strings.TrimSpace(bearerToken)
	tok = strings.TrimPrefix(tok, "Bearer ")
	tok = strings.TrimPrefix(tok, "bearer ")
	tok = strings.TrimSpace(tok)
	if tok == "" {
		return nil, &PolicyError{
			StatusCode: http.StatusUnauthorized,
			Code:       "missing_api_key",
			Message:    "Authorization Bearer API anahtarı eksik",
		}
	}

	rec, err := db.FindAPIKeyByHash(HashKey(tok))
	if err != nil {
		return nil, &PolicyError{
			StatusCode: http.StatusUnauthorized,
			Code:       "invalid_api_key",
			Message:    "Geçersiz yerel API anahtarı",
		}
	}
	if !rec.Enabled {
		return nil, &PolicyError{
			StatusCode: http.StatusForbidden,
			Code:       "api_key_disabled",
			Message:    fmt.Sprintf("API anahtarı (%s) duraklatılmış", rec.Name),
		}
	}
	if rec.ExpiresAt > 0 && m.now().Unix() >= rec.ExpiresAt {
		return nil, &PolicyError{
			StatusCode: http.StatusForbidden,
			Code:       "api_key_expired",
			Message:    fmt.Sprintf("API anahtarı (%s) süresi dolmuş", rec.Name),
		}
	}
	return rec, nil
}

// AuthorizeRequest enforces provider/model allowlists, sliding-window RPM, and daily request limits.
// It consumes one RPM slot on success.
func (m *Manager) AuthorizeRequest(rec *db.APIKeyRecord, providerID, model string) error {
	if rec == nil {
		return &PolicyError{StatusCode: http.StatusUnauthorized, Code: "invalid_api_key", Message: "API anahtarı yok"}
	}
	if providerID != "" && len(rec.AllowedProviders) > 0 && !containsFold(rec.AllowedProviders, providerID) {
		return &PolicyError{
			StatusCode: http.StatusForbidden,
			Code:       "provider_not_allowed",
			Message:    fmt.Sprintf("Bu API anahtarı %q sağlayıcısına erişemez", providerID),
		}
	}
	if model != "" && len(rec.AllowedModels) > 0 && !ModelMatchesAllowlist(rec.AllowedModels, providerID, model) {
		return &PolicyError{
			StatusCode: http.StatusForbidden,
			Code:       "model_not_allowed",
			Message:    fmt.Sprintf("Bu API anahtarı %q modeline erişemez", model),
		}
	}

	// Daily request cap (UTC day boundary), fail-closed on DB errors and atomic in-flight reservation.
	if rec.DailyReqLimit > 0 {
		now := m.now().UTC()
		dayKey := now.Format("2006-01-02")
		dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC).Unix()
		cnt, err := db.CountAPIKeyDailyRequests(rec.ID, dayStart)
		if err != nil {
			return &PolicyError{
				StatusCode: http.StatusServiceUnavailable,
				Code:       "daily_limit_check_failed",
				Message:    "Günlük istek limiti doğrulanamadı",
			}
		}
		m.mu.Lock()
		if m.inFlightDaily == nil {
			m.inFlightDaily = map[string]dailyInFlight{}
		}
		cur := m.inFlightDaily[rec.ID]
		if cur.day != dayKey {
			cur = dailyInFlight{day: dayKey, count: 0}
		}
		if cnt+cur.count >= rec.DailyReqLimit {
			m.mu.Unlock()
			return &PolicyError{
				StatusCode: http.StatusTooManyRequests,
				Code:       "daily_limit_exceeded",
				Message:    fmt.Sprintf("Günlük istek limiti (%d) doldu", rec.DailyReqLimit),
				RetryAfter: time.Until(time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, time.UTC)),
			}
		}
		cur.count++
		m.inFlightDaily[rec.ID] = cur
		m.mu.Unlock()
	}

	// Sliding-window 60-second RPM cap.
	if rec.RPMLimit > 0 {
		now := m.now()
		cutoff := now.Add(-time.Minute)

		m.mu.Lock()
		prev := m.windows[rec.ID]
		kept := prev[:0]
		for _, ts := range prev {
			if ts.After(cutoff) {
				kept = append(kept, ts)
			}
		}
		if len(kept) >= rec.RPMLimit {
			retryAfter := kept[0].Add(time.Minute).Sub(now)
			if retryAfter < time.Second {
				retryAfter = time.Second
			}
			m.windows[rec.ID] = kept
			if cur, ok := m.inFlightDaily[rec.ID]; ok && cur.count > 0 {
				cur.count--
				m.inFlightDaily[rec.ID] = cur
			}
			m.mu.Unlock()
			return &PolicyError{
				StatusCode: http.StatusTooManyRequests,
				Code:       "rpm_limit_exceeded",
				Message:    fmt.Sprintf("Dakikalık istek limiti (%d RPM) aşıldı", rec.RPMLimit),
				RetryAfter: retryAfter,
			}
		}
		kept = append(kept, now)
		m.windows[rec.ID] = kept
		m.mu.Unlock()
	}

	return nil
}

// ReleaseDailySlot decrements an in-flight daily reservation once a request has been persisted/finished.
func (m *Manager) ReleaseDailySlot(keyID string) {
	if m == nil || keyID == "" {
		return
	}
	m.mu.Lock()
	if cur, ok := m.inFlightDaily[keyID]; ok && cur.count > 0 {
		cur.count--
		m.inFlightDaily[keyID] = cur
	}
	m.mu.Unlock()
}

// ModelMatchesAllowlist reports whether `model` (bare or `provider/model`) matches an allowlist entry.
func ModelMatchesAllowlist(allow []string, providerID, model string) bool {
	if len(allow) == 0 {
		return true
	}
	m := strings.TrimSpace(model)
	bare := m
	withPrefix := m
	if providerID != "" {
		pfx := strings.ToLower(providerID) + "/"
		if strings.HasPrefix(strings.ToLower(m), pfx) {
			bare = m[len(pfx):]
		} else {
			withPrefix = providerID + "/" + m
		}
	}
	for _, item := range allow {
		cand := strings.TrimSpace(item)
		if cand == "" {
			continue
		}
		if cand == "*" || strings.EqualFold(cand, m) || strings.EqualFold(cand, bare) || strings.EqualFold(cand, withPrefix) {
			return true
		}
		if strings.HasSuffix(cand, "*") {
			pfx := strings.TrimSuffix(cand, "*")
			lowPfx := strings.ToLower(pfx)
			if strings.HasPrefix(strings.ToLower(m), lowPfx) ||
				strings.HasPrefix(strings.ToLower(bare), lowPfx) ||
				strings.HasPrefix(strings.ToLower(withPrefix), lowPfx) {
				return true
			}
		}
	}
	return false
}

func containsFold(items []string, target string) bool {
	for _, it := range items {
		if strings.EqualFold(strings.TrimSpace(it), strings.TrimSpace(target)) {
			return true
		}
	}
	return false
}
