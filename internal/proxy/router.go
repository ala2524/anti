package proxy

import (
	"fmt"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ala2524/anti/internal/apikey"
	"github.com/ala2524/anti/internal/db"
	"github.com/ala2524/anti/internal/provider"
)

const defaultPreExhaustionFloorPct = 5

// PreExhaustionFloorPct returns the global pre-exhaustion protection reserve percentage
// (0..50, default 5) for official subscription providers before switching to backup capacity.
func PreExhaustionFloorPct() int {
	if raw := strings.TrimSpace(os.Getenv("ANTI_QUOTA_SHIELD_PCT")); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v >= 0 && v <= 50 {
			return v
		}
	}
	if raw, ok := db.GetSetting("quota_shield_pct"); ok {
		if v, err := strconv.Atoi(strings.TrimSpace(raw)); err == nil && v >= 0 && v <= 50 {
			return v
		}
	}
	return defaultPreExhaustionFloorPct
}

// EffectiveMinQuotaPct returns the minimum remaining quota percentage required to admit a candidate.
// Explicit per-key MinQuotaPct takes precedence; otherwise official subscription providers
// ("codex", "antigravity") enforce the PreExhaustionFloorPct so accounts avoid send lockouts.
func EffectiveMinQuotaPct(key *db.APIKeyRecord, providerID string) int {
	if key != nil && key.MinQuotaPct > 0 {
		return key.MinQuotaPct
	}
	switch strings.ToLower(strings.TrimSpace(providerID)) {
	case "codex", "antigravity":
		return PreExhaustionFloorPct()
	default:
		return 0
	}
}

// RouterError describes a routing or candidate-availability failure.
type RouterError struct {
	StatusCode int
	Code       string
	Message    string
}

func (e *RouterError) Error() string {
	return fmt.Sprintf("%s (%d): %s", e.Code, e.StatusCode, e.Message)
}

var rrCounter atomic.Uint64

type stickyTarget struct {
	ConnID      string
	WorkspaceID string
}

var (
	stickyMu    sync.RWMutex
	stickyLocks = map[string]stickyTarget{}
)

func stickyMapKey(keyID, providerID string) string {
	return strings.TrimSpace(keyID) + "|" + strings.ToLower(strings.TrimSpace(providerID))
}

// RecordStickyChoice locks a key+provider pair onto the active connection/workspace for sticky_drain mode.
func RecordStickyChoice(keyID, providerID, connID, wsID string) {
	if strings.TrimSpace(connID) == "" {
		return
	}
	stickyMu.Lock()
	stickyLocks[stickyMapKey(keyID, providerID)] = stickyTarget{
		ConnID:      strings.TrimSpace(connID),
		WorkspaceID: strings.TrimSpace(wsID),
	}
	stickyMu.Unlock()
}

// GetStickyChoice returns the currently locked connection/workspace for a key+provider pair.
func GetStickyChoice(keyID, providerID string) (string, string) {
	stickyMu.RLock()
	t, ok := stickyLocks[stickyMapKey(keyID, providerID)]
	stickyMu.RUnlock()
	if !ok {
		return "", ""
	}
	return t.ConnID, t.WorkspaceID
}

// ClearStickyChoices clears all in-memory sticky locks (used in tests or manual resets).
func ClearStickyChoices() {
	stickyMu.Lock()
	stickyLocks = map[string]stickyTarget{}
	stickyMu.Unlock()
}

// SnapshotStickyWorkspaces returns a map of connection_id -> active sticky workspace_id.
func SnapshotStickyWorkspaces() map[string]string {
	stickyMu.RLock()
	defer stickyMu.RUnlock()
	out := make(map[string]string, len(stickyLocks))
	for _, t := range stickyLocks {
		if t.ConnID != "" && t.WorkspaceID != "" {
			out[t.ConnID] = t.WorkspaceID
		}
	}
	return out
}

// ResolveTargetModel splits an optional `provider/model` prefix and infers the target provider
// from the API key's pinning/allowlist or configured connections.
func ResolveTargetModel(key *db.APIKeyRecord, rawModel string, conns []db.ProviderConnection) (providerID, bareModel string) {
	m := strings.TrimSpace(rawModel)
	if m == "" {
		return inferDefaultProvider(key, conns), ""
	}

	if slash := strings.Index(m, "/"); slash > 0 {
		prefix := strings.ToLower(strings.TrimSpace(m[:slash]))
		if isKnownProvider(prefix, conns) {
			return prefix, strings.TrimSpace(m[slash+1:])
		}
	}

	if key != nil && key.PinnedConnectionID != "" {
		for _, c := range conns {
			if c.ID == key.PinnedConnectionID {
				return c.ProviderID, m
			}
		}
	}
	if key != nil && len(key.AllowedProviders) == 1 {
		return strings.ToLower(strings.TrimSpace(key.AllowedProviders[0])), m
	}

	// Match bare model against connections' discovered models or preset defaults.
	for _, c := range conns {
		if !c.Enabled {
			continue
		}
		for _, cm := range c.Models {
			if strings.EqualFold(cm, m) {
				return c.ProviderID, m
			}
		}
	}
	for _, p := range provider.ListPresets() {
		for _, dm := range p.DefaultModels {
			if strings.EqualFold(dm, m) {
				return p.ID, m
			}
		}
	}

	return inferDefaultProvider(key, conns), m
}

func inferDefaultProvider(key *db.APIKeyRecord, conns []db.ProviderConnection) string {
	if key != nil && key.PinnedConnectionID != "" {
		for _, c := range conns {
			if c.ID == key.PinnedConnectionID {
				return c.ProviderID
			}
		}
	}
	if key != nil && len(key.AllowedProviders) == 1 {
		return strings.ToLower(strings.TrimSpace(key.AllowedProviders[0]))
	}
	seen := map[string]bool{}
	var first string
	for _, c := range conns {
		if !c.Enabled {
			continue
		}
		if first == "" {
			first = c.ProviderID
		}
		seen[c.ProviderID] = true
	}
	if len(seen) == 1 {
		return first
	}
	return ""
}

func isKnownProvider(id string, conns []db.ProviderConnection) bool {
	if _, ok := provider.GetPreset(id); ok {
		return true
	}
	for _, c := range conns {
		if strings.EqualFold(c.ProviderID, id) {
			return true
		}
	}
	return false
}

// SelectCandidates returns eligible provider connections ordered according to key.RoutingMode.
func SelectCandidates(key *db.APIKeyRecord, providerID, bareModel string, conns []db.ProviderConnection) ([]db.ProviderConnection, error) {
	return selectCandidatesInternal(key, providerID, bareModel, conns, true)
}

func selectCandidatesNoRecord(key *db.APIKeyRecord, providerID, bareModel string, conns []db.ProviderConnection) ([]db.ProviderConnection, error) {
	return selectCandidatesInternal(key, providerID, bareModel, conns, false)
}

func selectCandidatesInternal(key *db.APIKeyRecord, providerID, bareModel string, conns []db.ProviderConnection, recordSticky bool) ([]db.ProviderConnection, error) {
	if key == nil {
		return nil, &RouterError{StatusCode: http.StatusUnauthorized, Code: "invalid_api_key", Message: "API anahtarı bulunamadı"}
	}
	mode := strings.ToLower(strings.TrimSpace(key.RoutingMode))
	if mode == "" {
		mode = "pinned"
	}

	var candidates []db.ProviderConnection
	var skipReasons []string

	for _, c := range conns {
		if !c.Enabled {
			continue
		}
		if strings.EqualFold(c.Status, "reauth_required") {
			skipReasons = append(skipReasons, c.Label+": tekrar giriş gerekli")
			continue
		}
		if strings.EqualFold(c.Status, "blocked") || strings.EqualFold(c.Status, "validation_required") {
			skipReasons = append(skipReasons, c.Label+": "+c.Status)
			continue
		}
		if mode == "pinned" {
			if key.PinnedConnectionID != "" && c.ID != key.PinnedConnectionID {
				continue
			}
			if key.PinnedConnectionID == "" && len(key.AllowedConnections) > 0 && !containsStrFold(key.AllowedConnections, c.ID) {
				continue
			}
		} else {
			if len(key.AllowedConnections) > 0 && !containsStrFold(key.AllowedConnections, c.ID) {
				continue
			}
		}

		if len(key.AllowedProviders) > 0 && !containsStrFold(key.AllowedProviders, c.ProviderID) {
			continue
		}
		// In non-fallback modes, honor explicit provider prefix if resolved.
		if providerID != "" && mode != "fallback" && !strings.EqualFold(c.ProviderID, providerID) {
			continue
		}

		if c.IsInCooldown() {
			skipReasons = append(skipReasons, c.Label+": cooldown")
			continue
		}

		effMinQuota := EffectiveMinQuotaPct(key, c.ProviderID)
		if c.ProviderID == "codex" && len(c.Workspaces) > 0 {
			pinnedWS := ""
			if key.PinnedWorkspaceID != "" && (mode == "pinned" || c.ID == key.PinnedConnectionID) {
				pinnedWS = key.PinnedWorkspaceID
			}
			expanded := expandCodexWorkspaceCandidates(c, pinnedWS, effMinQuota, &skipReasons)
			candidates = append(candidates, expanded...)
			continue
		}

		if effMinQuota > 0 {
			if rem, hasQuota := minRemainingQuotaPctForModel(c.Quota, c.ProviderID, bareModel, time.Now()); hasQuota && rem < effMinQuota {
				skipReasons = append(skipReasons, fmt.Sprintf("%s: kalan kota %%%d < min %%%d", c.Label, rem, effMinQuota))
				continue
			}
		}

		copyConn := c
		if key.PinnedWorkspaceID != "" && (mode == "pinned" || c.ID == key.PinnedConnectionID) {
			copyConn.WorkspaceID = key.PinnedWorkspaceID
		}
		candidates = append(candidates, copyConn)
	}

	if len(candidates) == 0 {
		detail := "uygun etkin sağlayıcı bağlantısı yok"
		if len(skipReasons) > 0 {
			detail = strings.Join(skipReasons, "; ")
		}
		return nil, &RouterError{
			StatusCode: http.StatusServiceUnavailable,
			Code:       "no_eligible_connection",
			Message:    detail,
		}
	}

	now := time.Now()
	switch mode {
	case "pinned":
		if key.PinnedWorkspaceID != "" && len(candidates) > 1 {
			candidates = candidates[:1]
		} else if len(candidates) > 1 {
			sort.SliceStable(candidates, func(i, j int) bool {
				qi, hasI := minRemainingQuotaPctForModel(candidates[i].Quota, candidates[i].ProviderID, bareModel, now)
				qj, hasJ := minRemainingQuotaPctForModel(candidates[j].Quota, candidates[j].ProviderID, bareModel, now)
				if hasI && hasJ && qi != qj {
					return qi > qj
				}
				return false
			})
		}
	case "sticky_drain":
		// Sort eligible candidates by highest remaining quota first (tie-break by priority),
		// then pin the currently locked sticky workspace to index 0 if it is still eligible.
		sort.SliceStable(candidates, func(i, j int) bool {
			qi, hasI := minRemainingQuotaPctForModel(candidates[i].Quota, candidates[i].ProviderID, bareModel, now)
			qj, hasJ := minRemainingQuotaPctForModel(candidates[j].Quota, candidates[j].ProviderID, bareModel, now)
			if hasI != hasJ {
				return hasI
			}
			if hasI && qi != qj {
				return qi > qj
			}
			return candidates[i].Priority < candidates[j].Priority
		})
		lockProv := providerID
		if lockProv == "" && len(candidates) > 0 {
			lockProv = candidates[0].ProviderID
		}
		lockedConn, lockedWS := GetStickyChoice(key.ID, lockProv)
		if lockedConn != "" {
			for idx, cand := range candidates {
				if cand.ID == lockedConn && cand.WorkspaceID == lockedWS {
					if idx > 0 {
						picked := candidates[idx]
						copy(candidates[1:idx+1], candidates[0:idx])
						candidates[0] = picked
					}
					break
				}
			}
		}
		if recordSticky && len(candidates) > 0 {
			RecordStickyChoice(key.ID, lockProv, candidates[0].ID, candidates[0].WorkspaceID)
		}
	case "quota_aware":
		sort.SliceStable(candidates, func(i, j int) bool {
			qi, hasI := minRemainingQuotaPctForModel(candidates[i].Quota, candidates[i].ProviderID, bareModel, now)
			qj, hasJ := minRemainingQuotaPctForModel(candidates[j].Quota, candidates[j].ProviderID, bareModel, now)
			if hasI != hasJ {
				return hasI
			}
			if hasI && qi != qj {
				return qi > qj
			}
			return candidates[i].Priority < candidates[j].Priority
		})
	case "round_robin":
		if len(candidates) > 1 {
			offset := int(rrCounter.Add(1)-1) % len(candidates)
			rotated := make([]db.ProviderConnection, 0, len(candidates))
			rotated = append(rotated, candidates[offset:]...)
			rotated = append(rotated, candidates[:offset]...)
			candidates = rotated
		}
	case "fallback":
		// Keep explicit provider match first if specified, then fallback by priority ascending.
		sort.SliceStable(candidates, func(i, j int) bool {
			if providerID != "" {
				mi := strings.EqualFold(candidates[i].ProviderID, providerID)
				mj := strings.EqualFold(candidates[j].ProviderID, providerID)
				if mi != mj {
					return mi
				}
			}
			if candidates[i].Priority != candidates[j].Priority {
				return candidates[i].Priority < candidates[j].Priority
			}
			return candidates[i].CreatedAt < candidates[j].CreatedAt
		})
	}

	return candidates, nil
}

func expandCodexWorkspaceCandidates(c db.ProviderConnection, pinnedWS string, minQuotaPct int, skipReasons *[]string) []db.ProviderConnection {
	hasAnyEnabled := false
	for _, ws := range c.Workspaces {
		if !ws.Hidden && ws.Enabled {
			hasAnyEnabled = true
			break
		}
	}

	var out []db.ProviderConnection
	matchedPinned := false
	for _, ws := range c.Workspaces {
		if pinnedWS != "" {
			if ws.ID != pinnedWS {
				continue
			}
			matchedPinned = true
		} else if ws.Hidden {
			continue
		} else if hasAnyEnabled && !ws.Enabled {
			continue
		} else if !hasAnyEnabled && c.WorkspaceID != "" && ws.ID != c.WorkspaceID {
			continue
		}

		if ws.IsInCooldown() {
			*skipReasons = append(*skipReasons, fmt.Sprintf("%s (%s): cooldown", c.Label, firstNonEmptyStr(ws.Name, ws.ID)))
			continue
		}
		q := ws.Quota
		if q == nil {
			q = c.Quota
		}
		if minQuotaPct > 0 {
			if rem, hasQuota := minRemainingQuotaPct(q); hasQuota && rem < minQuotaPct {
				*skipReasons = append(*skipReasons, fmt.Sprintf("%s (%s): kalan kota %%%d < min %%%d", c.Label, firstNonEmptyStr(ws.Name, ws.ID), rem, minQuotaPct))
				continue
			}
		}

		copyConn := c
		copyConn.WorkspaceID = ws.ID
		copyConn.WorkspaceName = ws.Name
		if ws.Quota != nil {
			copyConn.Quota = ws.Quota
		}
		if ws.PlanType != "" {
			copyConn.PlanType = ws.PlanType
		}
		out = append(out, copyConn)
	}

	// If a specific pinnedWS wasn't in c.Workspaces list yet, allow explicit override on the base connection,
	// but NEVER re-add a known pinned workspace that was rejected for cooldown or low quota.
	if len(out) == 0 && pinnedWS != "" && !matchedPinned {
		copyConn := c
		copyConn.WorkspaceID = pinnedWS
		out = append(out, copyConn)
	}
	return out
}

func firstNonEmptyStr(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

func quotaGroupMatchesModel(groupName, bareModel string) bool {
	g := strings.ToLower(strings.TrimSpace(groupName))
	m := strings.ToLower(strings.TrimSpace(bareModel))
	if m == "" {
		return true
	}
	if strings.Contains(m, "gemini") {
		return strings.Contains(g, "gemini")
	}
	if strings.Contains(m, "claude") || strings.Contains(m, "gpt") || strings.Contains(m, "opus") || strings.Contains(m, "sonnet") || strings.Contains(m, "haiku") {
		return strings.Contains(g, "claude") || strings.Contains(g, "gpt")
	}
	return true
}

func minRemainingQuotaPctForModel(q *db.Quota, providerID, bareModel string, now time.Time) (int, bool) {
	if q == nil {
		return 0, false
	}
	if strings.EqualFold(strings.TrimSpace(providerID), "antigravity") && len(q.UsageGroups) > 0 && strings.TrimSpace(bareModel) != "" {
		found := false
		minPct := 100
		for _, g := range q.UsageGroups {
			if !quotaGroupMatchesModel(g.Name, bareModel) {
				continue
			}
			for _, b := range g.Buckets {
				found = true
				rem := b.RemainingPct
				if b.ResetTime != "" {
					if rt, err := time.Parse(time.RFC3339, strings.TrimSpace(b.ResetTime)); err == nil && !rt.After(now) {
						rem = 100
					}
				}
				if rem < minPct {
					minPct = rem
				}
			}
		}
		if found {
			return minPct, true
		}
	}
	return minRemainingQuotaPctAt(q, now)
}

func minRemainingQuotaPct(q *db.Quota) (int, bool) {
	return minRemainingQuotaPctAt(q, time.Now())
}

func minRemainingQuotaPctAt(q *db.Quota, now time.Time) (int, bool) {
	if q == nil {
		return 0, false
	}
	found := false
	minPct := 100
	for _, g := range q.UsageGroups {
		for _, b := range g.Buckets {
			found = true
			rem := b.RemainingPct
			if b.ResetTime != "" {
				if rt, err := time.Parse(time.RFC3339, strings.TrimSpace(b.ResetTime)); err == nil && !rt.After(now) {
					rem = 100
				}
			}
			if rem < minPct {
				minPct = rem
			}
		}
	}
	if !found && len(q.Models) > 0 {
		for _, m := range q.Models {
			found = true
			rem := m.Percentage
			if m.ResetTime != "" {
				if rt, err := time.Parse(time.RFC3339, strings.TrimSpace(m.ResetTime)); err == nil && !rt.After(now) {
					rem = 100
				}
			}
			if rem < minPct {
				minPct = rem
			}
		}
	}
	if !found {
		return 0, false
	}
	return minPct, true
}

func containsStrFold(items []string, target string) bool {
	for _, it := range items {
		if strings.EqualFold(strings.TrimSpace(it), strings.TrimSpace(target)) {
			return true
		}
	}
	return false
}

// EffectiveModelForConnection picks the upstream model name for a connection (handling fallback models if needed).
func EffectiveModelForConnection(key *db.APIKeyRecord, requestedProvider, bareModel string, conn db.ProviderConnection) string {
	m := strings.TrimSpace(bareModel)
	if m == "" {
		if len(conn.Models) > 0 {
			return conn.Models[0]
		}
		if p, ok := provider.GetPreset(conn.ProviderID); ok && len(p.DefaultModels) > 0 {
			return p.DefaultModels[0]
		}
		return "gpt-5.6-sol"
	}
	if requestedProvider == "" || strings.EqualFold(requestedProvider, conn.ProviderID) {
		return m
	}
	// When falling back to a different provider, keep m if allowed/listed on target, else use target's first configured model.
	for _, cm := range conn.Models {
		if strings.EqualFold(cm, m) {
			return cm
		}
	}
	if len(conn.Models) > 0 && apikey.ModelMatchesAllowlist(key.AllowedModels, conn.ProviderID, conn.Models[0]) {
		return conn.Models[0]
	}
	return m
}
