package proxy

import (
	"encoding/json"
	"sort"
	"strings"

	"github.com/ala2524/anti/internal/db"
	"github.com/ala2524/anti/internal/provider"
)

const (
	tierLight    = 0
	tierBalanced = 1
	tierHeavy    = 2
)

var heavyKeywords = []string{
	"architect", "architecture", "mimari", "refactor", "security", "güvenlik",
	"audit", "concurrency", "deadlock", "race condition", "migration", "optimize",
	"performance", "root cause", "kök neden", "system design", "redesign", "plan",
	"distributed", "transaction", "cryptography", "debug",
}

var lightKeywords = []string{
	"translate", "çevir", "summarize", "özet", "rename", "typo", "format",
	"commit message", "what is", "nedir", "kısaca", "explain briefly", "hello", "merhaba",
}

var planRoleKeywords = []string{
	"plan", "mimari", "architect", "architecture", "tasarla", "design", "strateji",
	"roadmap", "analiz", "nasıl yapmalı", "karşılaştır", "trade-off", "system design",
	"düşün", "think through", "specification", "spec",
}

var debugRoleKeywords = []string{
	"error", "hata", "bug", "exception", "stack trace", "traceback", "panic",
	"fail", "fix", "düzelt", "debug", "neden çalışmıyor", "review", "audit",
	"security", "güvenlik", "root cause", "kök neden", "crash",
}

var codeRoleKeywords = []string{
	"implement", "kod yaz", "code", "create", "ekle", "refactor", "function",
	"component", "endpoint", "test yaz", "write a ", "build ", "script", "class ",
	"fonksiyon", "uygula", "değiştir",
}

// DetectRequestIntent classifies an OpenAI Chat/Responses request into a semantic task role:
// "plan" (architecture/planning/deep thinking), "debug" (errors/fixes/review),
// "code" (implementation/refactoring/tools), or "fast" (short/simple Q&A, summary, translation).
func DetectRequestIntent(rawBody []byte) string {
	var payload struct {
		Messages []struct {
			Role    string `json:"role"`
			Content any    `json:"content"`
		} `json:"messages"`
		Input           any    `json:"input"`
		Tools           []any  `json:"tools"`
		Functions       []any  `json:"functions"`
		ReasoningEffort string `json:"reasoning_effort"`
		Reasoning       *struct {
			Effort string `json:"effort"`
		} `json:"reasoning"`
	}
	if err := json.Unmarshal(rawBody, &payload); err != nil {
		return "code"
	}

	var allText strings.Builder
	var lastUserText string
	for _, m := range payload.Messages {
		txt := extractTextAny(m.Content)
		allText.WriteString(txt)
		allText.WriteByte('\n')
		if strings.EqualFold(m.Role, "user") && strings.TrimSpace(txt) != "" {
			lastUserText = txt
		}
	}
	if payload.Input != nil {
		txt := extractTextAny(payload.Input)
		allText.WriteString(txt)
		if lastUserText == "" {
			lastUserText = txt
		}
	}

	lowPrompt := strings.ToLower(strings.TrimSpace(lastUserText))
	fullStr := allText.String()
	hasCodeBlocks := strings.Contains(fullStr, "```")
	hasTools := len(payload.Tools) > 0 || len(payload.Functions) > 0

	planScore := 0
	debugScore := 0
	codeScore := 0
	fastScore := 0

	for _, kw := range planRoleKeywords {
		if strings.Contains(lowPrompt, kw) {
			planScore += 2
		}
	}
	for _, kw := range debugRoleKeywords {
		if strings.Contains(lowPrompt, kw) {
			debugScore += 2
		}
	}
	for _, kw := range codeRoleKeywords {
		if strings.Contains(lowPrompt, kw) {
			codeScore += 2
		}
	}
	for _, kw := range lightKeywords {
		if strings.Contains(lowPrompt, kw) {
			fastScore += 2
		}
	}

	effort := strings.ToLower(strings.TrimSpace(payload.ReasoningEffort))
	if effort == "" && payload.Reasoning != nil {
		effort = strings.ToLower(strings.TrimSpace(payload.Reasoning.Effort))
	}
	if effort == "high" || effort == "xhigh" || effort == "max" || effort == "ultra" {
		planScore += 2
	} else if effort == "low" || effort == "minimal" {
		fastScore += 2
	}

	if hasTools || hasCodeBlocks {
		codeScore += 2
	}
	userLen := len(strings.TrimSpace(lastUserText))
	if userLen == 0 {
		userLen = len(strings.TrimSpace(fullStr))
	}
	if userLen < 300 && !hasTools && !hasCodeBlocks && planScore == 0 && debugScore == 0 && codeScore == 0 {
		fastScore += 3
	}

	bestRole := "code"
	bestScore := codeScore
	if planScore > bestScore {
		bestRole = "plan"
		bestScore = planScore
	}
	if debugScore > bestScore {
		bestRole = "debug"
		bestScore = debugScore
	}
	if fastScore > bestScore {
		bestRole = "fast"
		bestScore = fastScore
	}
	return bestRole
}

// ScoreRequestComplexity inspects an OpenAI Chat/Responses JSON payload offline (zero latency,
// zero extra API calls) and classifies it into tierLight (0), tierBalanced (1), or tierHeavy (2).
func ScoreRequestComplexity(rawBody []byte) int {
	var payload struct {
		Messages []struct {
			Role    string `json:"role"`
			Content any    `json:"content"`
		} `json:"messages"`
		Input           any    `json:"input"`
		Tools           []any  `json:"tools"`
		Functions       []any  `json:"functions"`
		ReasoningEffort string `json:"reasoning_effort"`
		Reasoning       *struct {
			Effort string `json:"effort"`
		} `json:"reasoning"`
	}
	if err := json.Unmarshal(rawBody, &payload); err != nil {
		return tierBalanced
	}

	var allText strings.Builder
	var lastUserText string
	msgCount := len(payload.Messages)

	for _, m := range payload.Messages {
		txt := extractTextAny(m.Content)
		allText.WriteString(txt)
		allText.WriteByte('\n')
		if strings.EqualFold(m.Role, "user") && strings.TrimSpace(txt) != "" {
			lastUserText = txt
		}
	}
	if payload.Input != nil {
		txt := extractTextAny(payload.Input)
		allText.WriteString(txt)
		if lastUserText == "" {
			lastUserText = txt
		}
		if msgCount == 0 {
			msgCount = 1
		}
	}

	fullStr := allText.String()
	totalChars := len(fullStr)
	codeBlocks := strings.Count(fullStr, "```") / 2
	hasTools := len(payload.Tools) > 0 || len(payload.Functions) > 0

	score := 40
	switch {
	case totalChars < 350 && msgCount <= 2 && codeBlocks == 0 && !hasTools:
		score = 20
	case totalChars > 10000 || msgCount >= 10 || codeBlocks >= 3:
		score = 78
	case totalChars > 3500 || msgCount >= 5 || codeBlocks >= 1:
		score = 55
	}

	if hasTools && msgCount >= 4 {
		score += 20
	} else if hasTools {
		score += 10
	}

	effort := strings.ToLower(strings.TrimSpace(payload.ReasoningEffort))
	if effort == "" && payload.Reasoning != nil {
		effort = strings.ToLower(strings.TrimSpace(payload.Reasoning.Effort))
	}
	switch effort {
	case "high", "max", "xhigh", "ultra":
		score += 25
	case "low", "minimal":
		score -= 20
	}

	lowPrompt := strings.ToLower(lastUserText)
	heavyHits := 0
	for _, kw := range heavyKeywords {
		if strings.Contains(lowPrompt, kw) {
			heavyHits++
			if heavyHits >= 2 {
				break
			}
		}
	}
	if heavyHits == 1 {
		score += 22
	} else if heavyHits >= 2 {
		score += 36
	}
	if totalChars < 800 {
		for _, kw := range lightKeywords {
			if strings.Contains(lowPrompt, kw) {
				score -= 22
				break
			}
		}
	}

	if score < 35 {
		return tierLight
	}
	if score >= 70 {
		return tierHeavy
	}
	return tierBalanced
}

func extractTextAny(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case []any:
		var sb strings.Builder
		for _, item := range t {
			if m, ok := item.(map[string]any); ok {
				if txt, ok := m["text"].(string); ok {
					sb.WriteString(txt)
					sb.WriteByte(' ')
				} else if content, ok := m["content"]; ok {
					sb.WriteString(extractTextAny(content))
					sb.WriteByte(' ')
				}
			} else if s, ok := item.(string); ok {
				sb.WriteString(s)
				sb.WriteByte(' ')
			}
		}
		return sb.String()
	default:
		return ""
	}
}

// OrderComboStepsForSmartOrchestration reorders combo steps for `smart_orchestrate` mode:
// 1. Ranks primary-provider steps automatically by official model price tier (light -> balanced -> flagship).
// 2. Scores incoming request complexity and applies quota-aware downshift when active workspace quota is low (<40% / <25%).
// 3. Places the ideal tier step first, followed by remaining primary-provider steps and cross-provider fallbacks.
type scoredComboStep struct {
	step  db.ComboStep
	price float64
	orig  int
}

func OrderComboStepsForSmartOrchestration(steps []db.ComboStep, rawBody []byte, conns []db.ProviderConnection, key *db.APIKeyRecord) []db.ComboStep {
	if len(steps) <= 1 {
		return steps
	}

	primaryProv := strings.ToLower(strings.TrimSpace(steps[0].ProviderID))

	var all []scoredComboStep
	var primary []scoredComboStep
	var fallbacks []db.ComboStep
	for idx, st := range steps {
		p := provider.LookupModelPricing(st.ProviderID, st.Model)
		sc := scoredComboStep{
			step:  st,
			price: p.OutputPerMillion*1000 + p.InputPerMillion,
			orig:  idx,
		}
		all = append(all, sc)
		if strings.EqualFold(st.ProviderID, primaryProv) {
			primary = append(primary, sc)
		} else {
			fallbacks = append(fallbacks, st)
		}
	}

	// Single-primary-step combos represent multi-provider pools (e.g. antigravity + codex):
	// orchestrate across the full pool rather than pinning blindly to steps[0].
	multiProviderPool := len(primary) <= 1
	pool := primary
	if multiProviderPool {
		pool = all
	}

	// Sort candidate pool ascending by cost tier: index 0 = lightest, index len-1 = flagship.
	sort.SliceStable(pool, func(i, j int) bool {
		if pool[i].price != pool[j].price {
			return pool[i].price < pool[j].price
		}
		return pool[i].orig < pool[j].orig
	})

	detectedRole := DetectRequestIntent(rawBody)
	remQuota, hasQuota := bestRemainingQuotaForProvider(primaryProv, conns, key)
	if !hasQuota && multiProviderPool {
		for _, st := range steps {
			if q, ok := bestRemainingQuotaForProvider(st.ProviderID, conns, key); ok {
				if !hasQuota || q > remQuota {
					remQuota = q
					hasQuota = true
				}
			}
		}
	}

	// 1. Check explicit user-configured step roles (prefer primary provider pool first, then cross-provider steps).
	effectiveRole := detectedRole
	if hasQuota && remQuota < 25 {
		effectiveRole = "fast"
	}

	if chosenStep, ok := matchRoleInSteps(pool, effectiveRole, detectedRole); ok {
		return reorderWithChosen(steps, chosenStep)
	}
	if !multiProviderPool {
		if chosenStep, ok := matchRoleInAllSteps(steps, effectiveRole, detectedRole); ok {
			return reorderWithChosen(steps, chosenStep)
		}
	}

	// 2. Fallback to automatic complexity + quota-aware tiering when no explicit role matched.
	targetTier := ScoreRequestComplexity(rawBody)
	if hasQuota {
		if remQuota < 25 {
			targetTier = tierLight
		} else if remQuota < 40 && targetTier == tierHeavy {
			targetTier = tierBalanced
		}
	}
	var chosenIdx int
	switch targetTier {
	case tierLight:
		chosenIdx = 0
	case tierHeavy:
		chosenIdx = len(pool) - 1
	default:
		chosenIdx = len(pool) / 2
	}

	if multiProviderPool {
		return reorderWithChosen(steps, pool[chosenIdx].step)
	}

	out := make([]db.ComboStep, 0, len(steps))
	out = append(out, primary[chosenIdx].step)
	for offset := 1; offset < len(primary); offset++ {
		if chosenIdx-offset >= 0 {
			out = append(out, primary[chosenIdx-offset].step)
		}
		if chosenIdx+offset < len(primary) {
			out = append(out, primary[chosenIdx+offset].step)
		}
	}
	out = append(out, fallbacks...)
	return out
}

func matchRoleInSteps(pool []scoredComboStep, effectiveRole, detectedRole string) (db.ComboStep, bool) {
	for _, ps := range pool {
		if strings.EqualFold(ps.step.Role, effectiveRole) {
			return ps.step, true
		}
	}
	if effectiveRole != detectedRole {
		for _, ps := range pool {
			if strings.EqualFold(ps.step.Role, detectedRole) {
				return ps.step, true
			}
		}
	}
	return db.ComboStep{}, false
}

func matchRoleInAllSteps(steps []db.ComboStep, effectiveRole, detectedRole string) (db.ComboStep, bool) {
	for _, st := range steps {
		if strings.EqualFold(st.Role, effectiveRole) {
			return st, true
		}
	}
	if effectiveRole != detectedRole {
		for _, st := range steps {
			if strings.EqualFold(st.Role, detectedRole) {
				return st, true
			}
		}
	}
	return db.ComboStep{}, false
}

func reorderWithChosen(origSteps []db.ComboStep, chosen db.ComboStep) []db.ComboStep {
	out := make([]db.ComboStep, 0, len(origSteps))
	out = append(out, chosen)
	for _, st := range origSteps {
		if st.ProviderID == chosen.ProviderID && st.Model == chosen.Model && st.ConnectionID == chosen.ConnectionID && st.Role == chosen.Role {
			// Skip only the first matching occurrence of chosen.
			chosen.Model = "\x00__used__"
			continue
		}
		out = append(out, st)
	}
	return out
}

func bestRemainingQuotaForProvider(providerID string, conns []db.ProviderConnection, key *db.APIKeyRecord) (int, bool) {
	// If sticky_drain has an active workspace locked for this key+provider, inspect its remaining quota first.
	if key != nil {
		lockedConn, lockedWS := GetStickyChoice(key.ID, providerID)
		if lockedConn != "" {
			for _, c := range conns {
				if c.ID != lockedConn || !c.Enabled || c.IsInCooldown() {
					continue
				}
				if lockedWS != "" {
					for _, ws := range c.Workspaces {
						if ws.ID == lockedWS && ws.Enabled && !ws.Hidden && !ws.IsInCooldown() {
							if rem, ok := minRemainingQuotaPct(ws.Quota); ok {
								return rem, true
							}
						}
					}
				}
				if rem, ok := minRemainingQuotaPct(c.Quota); ok {
					return rem, true
				}
			}
		}
	}

	best := -1
	for _, c := range conns {
		if !c.Enabled || c.IsInCooldown() || !strings.EqualFold(c.ProviderID, providerID) {
			continue
		}
		if len(c.Workspaces) > 0 {
			for _, ws := range c.Workspaces {
				if !ws.Enabled || ws.Hidden || ws.IsInCooldown() {
					continue
				}
				if rem, ok := minRemainingQuotaPct(ws.Quota); ok && rem > best {
					best = rem
				}
			}
		}
		if rem, ok := minRemainingQuotaPct(c.Quota); ok && rem > best {
			best = rem
		}
	}
	if best < 0 {
		return 0, false
	}
	return best, true
}
