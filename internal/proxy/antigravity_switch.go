package proxy

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ala2524/anti/internal/api"
	"github.com/ala2524/anti/internal/credstore"
	"github.com/ala2524/anti/internal/db"
	"github.com/ala2524/anti/internal/paths"
	"github.com/ala2524/anti/internal/provider"
)

const (
	// AntigravityAutoSwitchSettingKey persists opt-in automatic Antigravity CLI account switching on 429/low quota.
	AntigravityAutoSwitchSettingKey   = "antigravity_auto_switch"
	antigravityMaxAutoSwitchesPerHour = 3
	antigravitySwitchWindow           = time.Hour
)

var (
	antigravitySwitchMu    sync.Mutex
	antigravitySwitchTimes []time.Time

	antigravityNowFn          = time.Now
	antigravityWriteCredFn    = credstore.WriteToken
	antigravityCloseACPFn     = func() { provider.DefaultACPPool().CloseAll() }
	antigravityRefreshTokenFn = api.RefreshAccessToken
)

// AntigravityAutoSwitchEnabled reports whether opt-in automatic Antigravity CLI switching is enabled.
func AntigravityAutoSwitchEnabled() bool {
	if raw := strings.TrimSpace(os.Getenv("ANTI_ANTIGRAVITY_AUTO_SWITCH")); raw != "" {
		switch strings.ToLower(raw) {
		case "1", "true", "yes", "on":
			return true
		case "0", "false", "no", "off":
			return false
		}
	}
	v, ok := db.GetSetting(AntigravityAutoSwitchSettingKey)
	return ok && strings.EqualFold(strings.TrimSpace(v), "true")
}

// SetAntigravityAutoSwitchEnabled persists the opt-in Antigravity automatic account switching preference.
func SetAntigravityAutoSwitchEnabled(enabled bool) error {
	val := "false"
	if enabled {
		val = "true"
	}
	return db.SetSetting(AntigravityAutoSwitchSettingKey, val)
}

func selectBestAntigravityAccount(accounts []db.Account, activeID, bareModel string, minQuotaPct int, now time.Time) (*db.Account, int) {
	var best *db.Account
	bestScore := -1

	for i := range accounts {
		acc := accounts[i]
		if activeID != "" && acc.ID == activeID {
			continue
		}
		if !acc.HasAuthToken() || acc.Token == nil || strings.TrimSpace(acc.Token.RefreshToken) == "" {
			continue
		}
		if acc.CooldownUntil > now.Unix() {
			continue
		}
		status := strings.ToLower(strings.TrimSpace(acc.Status))
		if status == "blocked" || status == "validation_required" || status == "reauth_required" || status == "paid_disabled" {
			continue
		}

		pct, known := minRemainingQuotaPctForModel(acc.Quota, "antigravity", bareModel, now)
		if known && minQuotaPct > 0 && pct < minQuotaPct {
			continue
		}

		score := 50
		if known {
			score = pct
		}
		if best == nil ||
			score > bestScore ||
			(score == bestScore && acc.LastUsed < best.LastUsed) ||
			(score == bestScore && acc.LastUsed == best.LastUsed && strings.ToLower(acc.Email) < strings.ToLower(best.Email)) {
			picked := acc
			best = &picked
			bestScore = score
		}
	}
	return best, bestScore
}

// TryAutoSwitchAntigravityAccount safely switches the active agy CLI credential to the healthiest alternate account.
func TryAutoSwitchAntigravityAccount(connID, bareModel string, minQuotaPct int) (*db.Account, error) {
	antigravitySwitchMu.Lock()
	defer antigravitySwitchMu.Unlock()

	now := antigravityNowFn()
	kept := antigravitySwitchTimes[:0]
	for _, ts := range antigravitySwitchTimes {
		if now.Sub(ts) < antigravitySwitchWindow {
			kept = append(kept, ts)
		}
	}
	antigravitySwitchTimes = kept
	if len(antigravitySwitchTimes) >= antigravityMaxAutoSwitchesPerHour {
		return nil, fmt.Errorf("Antigravity otomatik hesap geçiş limiti (saatte %d) doldu", antigravityMaxAutoSwitchesPerHour)
	}

	activeID := db.GetActiveForTarget("agy")
	accounts, err := db.ListAccounts()
	if err != nil {
		return nil, err
	}

	best, _ := selectBestAntigravityAccount(accounts, activeID, bareModel, minQuotaPct, now)
	if best == nil {
		return nil, fmt.Errorf("uygun yedek Antigravity hesabı bulunamadı")
	}

	tokCopy := *best.Token
	if db.IsTokenExpired(&tokCopy) || strings.TrimSpace(tokCopy.AccessToken) == "" {
		tr, rErr := antigravityRefreshTokenFn(tokCopy.RefreshToken)
		if rErr != nil {
			var apiErr *api.APIError
			if errors.As(rErr, &apiErr) && apiErr.IsAuthRevoked() {
				_ = db.UpdateAccountStatus(best.Email, "reauth_required", apiErr.Error())
			}
			return nil, fmt.Errorf("OAuth yenileme (%s): %w", best.Email, rErr)
		}
		tokCopy.AccessToken = tr.AccessToken
		if tr.ExpiresIn > 0 {
			tokCopy.ExpiryTimestamp = now.Unix() + tr.ExpiresIn
			tokCopy.ExpiresIn = tr.ExpiresIn
		}
		if tr.RefreshToken != "" {
			tokCopy.RefreshToken = tr.RefreshToken
		}
		if tr.IDToken != "" {
			tokCopy.IDToken = tr.IDToken
		}
		if uErr := db.UpdateTokenJSON(best.Email, &tokCopy); uErr != nil {
			return nil, fmt.Errorf("token kaydetme (%s): %w", best.Email, uErr)
		}
	}
	best.Token = &tokCopy

	if lockDir, dErr := paths.EnsureAgentDir(); dErr == nil {
		if rel, ok, lErr := paths.AcquireFileLock(filepath.Join(lockDir, "credstore.lock"), true); lErr == nil && ok {
			defer rel()
		}
	}

	if err := antigravityWriteCredFn(best.Token); err != nil {
		return nil, fmt.Errorf("credential store yazımı (%s): %w", best.Email, err)
	}
	antigravityCloseACPFn()

	if err := db.SetActiveForTarget("agy", best.ID); err != nil {
		return nil, fmt.Errorf("aktif CLI hesabı güncellenemedi: %w", err)
	}
	antigravitySwitchTimes = append(antigravitySwitchTimes, now)

	_ = db.RecordAccountActivity(best.Email, "auto_switch", "agy", "ok", fmt.Sprintf("Gateway auto-switch (%s)", strings.TrimSpace(bareModel)))

	if strings.TrimSpace(connID) != "" {
		_ = db.SetConnectionCooldown(connID, 0, "")
		if best.Quota != nil {
			_ = db.UpdateConnectionQuota(connID, best.Quota, best.Tier)
		}
	}
	return best, nil
}
