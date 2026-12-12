package cmd

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"
	"github.com/ala2524/anti/internal/aliases"
	"github.com/ala2524/anti/internal/api"
	"github.com/ala2524/anti/internal/credstore"
	"github.com/ala2524/anti/internal/db"
	"github.com/ala2524/anti/internal/paths"
	"github.com/ala2524/anti/internal/process"
	"github.com/ala2524/anti/internal/provider"
	"github.com/ala2524/anti/internal/target"
)

var (
	switchTarget          string
	switchNoSync          bool
	switchSkipDeviceCheck bool
	switchRestartIDE      bool
	removeYes             bool
	listJSON              bool
	listLive              bool
	registerTier                 string
	registerName                 string
	validateForce                bool
	refreshAllSpacing            = 1500 * time.Millisecond
	validateSpacing              = 1500 * time.Millisecond
	validateEligibilityFn        func(*db.Account) (string, string, error)
	validateEligibilityWithURLFn = api.CheckAccountEligibilityWithURL
	switchOneFn                  = switchOne
	getIDEStatusFn        = process.GetIDEStatus
	killIDEFn             = func() error { return process.KillForTarget(target.IDE) }
	startIDEFn            = func() error { return process.StartForTarget(target.IDE) }
)

func init() {
	listCmd.Flags().BoolVar(&listJSON, "json", false, "Output accounts and quota details as JSON")
	listCmd.Flags().BoolVar(&listLive, "live", false, "Sync live 5-hour and weekly usage limits for active CLI account before listing")
	RootCmd.AddCommand(listCmd)
	RootCmd.AddCommand(infoCmd)
	RootCmd.AddCommand(statusCmd)

	switchCmd.Flags().StringVarP(&switchTarget, "target", "t", "all", "Apply account to target product(s) (agy|ide|all)")
	switchCmd.Flags().BoolVar(&switchNoSync, "no-sync", false, "Skip live usage sync after switching CLI for instant response")
	switchCmd.Flags().BoolVar(&switchSkipDeviceCheck, "skip-device-check", false, "Skip pre-switch Antigravity CLI device verification check")
	switchCmd.Flags().BoolVar(&switchRestartIDE, "restart-ide", false, "If Antigravity is running during a CLI switch, close it before switching and reopen it afterward")
	_ = switchCmd.RegisterFlagCompletionFunc("target", func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		return []string{"all", "ide", "agy"}, cobra.ShellCompDirectiveNoFileComp
	})
	RootCmd.AddCommand(switchCmd)

	RootCmd.AddCommand(refreshCmd)
	RootCmd.AddCommand(refreshAllCmd)
	validateCmd.Flags().BoolVar(&validateForce, "force", false, "Re-validate accounts already marked blocked, reauth_required, or in cooldown")
	RootCmd.AddCommand(validateCmd)
	RootCmd.AddCommand(syncCmd)
	removeCmd.Flags().BoolVarP(&removeYes, "yes", "y", false, "Skip confirmation prompt")
	RootCmd.AddCommand(removeCmd)
	RootCmd.AddCommand(tierCmd)

	registerCmd.Flags().StringVar(&registerTier, "tier", "", "Assign plan tier (ultra|pro|student|plus|free)")
	registerCmd.Flags().StringVar(&registerName, "name", "", "Optional account label")
	RootCmd.AddCommand(registerCmd)

	blockCmd.Flags().StringVar(&blockReason, "reason", "", "Optional suspension/block reason")
	RootCmd.AddCommand(blockCmd)
	RootCmd.AddCommand(unblockCmd)
}

type listModelJSON struct {
	Provider     string `json:"provider"`
	Name         string `json:"name"`
	RemainingPct int    `json:"remaining_pct"`
	UsedPct      int    `json:"used_pct"`
	ResetTime    string `json:"reset_time,omitempty"`
}

type listAccountJSON struct {
	ID                    string          `json:"id"`
	Email                 string          `json:"email"`
	Name                  string          `json:"name,omitempty"`
	Tier                  string          `json:"tier,omitempty"`
	LoggedIn              bool            `json:"logged_in"`
	AuthState             string          `json:"auth_state"`
	HealthStatus          string          `json:"health_status"`
	StatusReason          string          `json:"status_reason,omitempty"`
	ValidationURL         string          `json:"validation_url,omitempty"`
	CooldownUntil         string          `json:"cooldown_until,omitempty"`
	Status                string          `json:"status,omitempty"`
	ActiveCLI             bool            `json:"active_cli"`
	ActiveIDE             bool            `json:"active_ide"`
	TokenExpired          bool            `json:"token_expired"`
	TokenExpiry           string          `json:"token_expiry,omitempty"`
	GemPro                string          `json:"gem_pro,omitempty"`
	GemFlash              string          `json:"gem_flash,omitempty"`
	Claude                string          `json:"claude,omitempty"`
	GemProPct             *int            `json:"gem_pro_pct,omitempty"`
	GemFlashPct           *int            `json:"gem_flash_pct,omitempty"`
	ClaudePct             *int            `json:"claude_pct,omitempty"`
	AvgRemainingPct       *int            `json:"avg_remaining_pct,omitempty"`
	AvgUsedPct            *int            `json:"avg_used_pct,omitempty"`
	FiveHourRemainingPct  *int            `json:"five_hour_remaining_pct,omitempty"`
	FiveHourUsedPct       *int            `json:"five_hour_used_pct,omitempty"`
	WeeklyRemainingPct    *int            `json:"weekly_remaining_pct,omitempty"`
	WeeklyUsedPct         *int            `json:"weekly_used_pct,omitempty"`
	GeminiUsablePct       *int            `json:"gemini_usable_pct,omitempty"`
	ClaudeUsablePct       *int            `json:"claude_usable_pct,omitempty"`
	EfficiencyScore       float64         `json:"efficiency_score"`
	FiveHourResetTime     string          `json:"five_hour_reset_time,omitempty"`
	WeeklyResetTime       string          `json:"weekly_reset_time,omitempty"`
	GeminiWeeklyResetTime string          `json:"gemini_weekly_reset_time,omitempty"`
	ClaudeWeeklyResetTime string          `json:"claude_weekly_reset_time,omitempty"`
	WeeklyStarted         bool            `json:"weekly_started"`
	HasLiveUsage          bool            `json:"has_live_usage"`
	UsageGroups           []db.QuotaGroup `json:"usage_groups,omitempty"`
	QuotaUpdatedAt        string          `json:"quota_updated_at,omitempty"`
	Models                []listModelJSON `json:"models,omitempty"`
}

func groupUsableBottleneckPct(usageGroups []db.QuotaGroup, groupKey string) *int {
	if len(usageGroups) == 0 {
		return nil
	}
	var vals []int
	for _, g := range usageGroups {
		low := strings.ToLower(g.Name)
		match := false
		switch groupKey {
		case "gemini":
			match = strings.Contains(low, "gemini")
		case "claude":
			match = strings.Contains(low, "claude") || strings.Contains(low, "gpt")
		case "all", "":
			match = true
		}
		if !match {
			continue
		}
		for _, b := range g.Buckets {
			vals = append(vals, clampPct(b.RemainingPct))
		}
	}
	if len(vals) == 0 {
		return nil
	}
	m := slices.Min(vals)
	return &m
}

// computeOptimalAccountScore implements the 6-band optimal portfolio ranking:
//   Band 1: Ready now (weekly >= 4% and 5h >= 15%) -> scored by min(wk,5h) bottleneck + weekly burn urgency + tier + active stickiness
//   Band 2: 5h resting (weekly >= 4%, 5h < 15%)
//   Band 3: Weekly nearly exhausted (1..3% weekly remaining, even if 5h is 100%)
//   Band 4: Weekly exhausted (0%)
//   Band 5: Pending login or 429 cooldown
//   Band 6: Blocked (-1000), paid_disabled (-900), or reauth_required (-900)
func computeOptimalAccountScore(a *db.Account, groupFilter string, activeCLIID string, now time.Time) (band int, usable int, score float64) {
	if a == nil {
		return 6, 0, -1000
	}
	if a.Status == "blocked" {
		return 6, 0, -1000
	}
	if a.Status == "paid_disabled" || a.Status == "reauth_required" {
		return 6, 0, -900
	}
	if a.Status == "validation_required" || a.IsPending() || a.IsInCooldown() {
		return 5, 0, -800
	}

	var wkPct, h5Pct, avgPct *int
	var wkResetISO, h5ResetISO string
	if a.Quota != nil {
		var wkVals, h5Vals, modelVals []int
		for _, g := range a.Quota.UsageGroups {
			gLow := strings.ToLower(g.Name)
			if groupFilter == "gemini" && !strings.Contains(gLow, "gemini") {
				continue
			}
			if groupFilter == "claude" && !strings.Contains(gLow, "claude") && !strings.Contains(gLow, "gpt") {
				continue
			}
			for _, b := range g.Buckets {
				rem := clampPct(b.RemainingPct)
				switch strings.ToLower(b.Window) {
				case "weekly":
					wkVals = append(wkVals, rem)
					wkResetISO = pickEarlierFutureISO(wkResetISO, b.ResetTime, now)
				case "5h":
					h5Vals = append(h5Vals, rem)
					h5ResetISO = pickEarlierFutureISO(h5ResetISO, b.ResetTime, now)
				}
			}
		}
		if len(wkVals) > 0 {
			m := slices.Min(wkVals)
			wkPct = &m
		}
		if len(h5Vals) > 0 {
			m := slices.Min(h5Vals)
			h5Pct = &m
		}
		for name, m := range a.Quota.Models {
			ln := strings.ToLower(name)
			if groupFilter == "gemini" && !strings.Contains(ln, "gemini") {
				continue
			}
			if groupFilter == "claude" && !strings.Contains(ln, "claude") && !strings.Contains(ln, "gpt") {
				continue
			}
			modelVals = append(modelVals, clampPct(m.Percentage))
		}
		if len(modelVals) > 0 {
			sum := 0
			for _, v := range modelVals {
				sum += v
			}
			avg := sum / len(modelVals)
			avgPct = &avg
		}
	}

	if wkPct != nil && *wkPct <= 0 {
		return 4, 0, 0
	}
	if wkPct != nil && *wkPct <= 3 {
		return 3, *wkPct, float64(*wkPct)
	}
	if h5Pct != nil && *h5Pct < 15 {
		usableNow := *h5Pct
		if wkPct != nil && *wkPct < usableNow {
			usableNow = *wkPct
		}
		// Earlier 5h reset ranks higher inside Band 2.
		tie := float64(usableNow)
		if t, err := time.Parse(time.RFC3339, h5ResetISO); err == nil && t.After(now) {
			hrs := math.Max(0.1, t.Sub(now).Hours())
			tie += math.Max(0, 10-hrs)
		}
		return 2, usableNow, tie
	}

	usableNow := -1
	weeklyVal := -1
	switch {
	case wkPct != nil && h5Pct != nil:
		usableNow = *wkPct
		if *h5Pct < usableNow {
			usableNow = *h5Pct
		}
		weeklyVal = *wkPct
	case wkPct != nil:
		usableNow = *wkPct
		weeklyVal = *wkPct
	case h5Pct != nil:
		usableNow = *h5Pct
		weeklyVal = *h5Pct
	case avgPct != nil:
		usableNow = *avgPct
		weeklyVal = *avgPct
	}
	if usableNow < 0 {
		// Healthy account with no quota snapshot yet.
		return 1, 0, float64(50 - accountTierRank(a.Tier))
	}

	burnUrgency := 0.0
	if wkResetISO != "" {
		if t, err := time.Parse(time.RFC3339, wkResetISO); err == nil && t.After(now) {
			daysLeft := math.Max(0.35, t.Sub(now).Hours()/24.0)
			burnUrgency = math.Min(25.0, (float64(weeklyVal)/daysLeft)*0.35)
		}
	}

	tierBonus := 0.0
	switch strings.ToLower(strings.TrimSpace(a.Tier)) {
	case "ultra":
		tierBonus = 10
	case "pro":
		tierBonus = 7
	case "student":
		tierBonus = 5
	case "plus":
		tierBonus = 3
	}

	activeBonus := 0.0
	if (activeCLIID != "" && a.ID == activeCLIID) || (activeCLIID == "" && a.IsActive) {
		activeBonus = 4
	}

	eff := float64(usableNow)*0.65 + float64(weeklyVal)*0.20 + burnUrgency + tierBonus + activeBonus
	return 1, usableNow, math.Round(eff*10) / 10
}

func pickEarlierFutureISO(curISO, candISO string, now time.Time) string {
	trimmed := strings.TrimSpace(candISO)
	if trimmed == "" {
		return curISO
	}
	candT, err := time.Parse(time.RFC3339, trimmed)
	if err != nil || !candT.After(now) {
		return curISO
	}
	if curISO == "" {
		return trimmed
	}
	curT, err := time.Parse(time.RFC3339, curISO)
	if err != nil || candT.Before(curT) {
		return trimmed
	}
	return curISO
}

func clampPct(v int) int {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}

func modelProvider(name string) string {
	ln := strings.ToLower(name)
	if strings.Contains(ln, "gemini") {
		return "GOOGLE"
	}
	if strings.Contains(ln, "claude") {
		return "ANTHROPIC"
	}
	return "OTHER"
}

func quotaGroupValues(q *db.Quota) (gpVal, gfVal, clVal *int) {
	if q == nil || len(q.Models) == 0 {
		return nil, nil, nil
	}
	var gpV, gfV, clV []int
	for name, m := range q.Models {
		pct := clampPct(m.Percentage)
		n := strings.ToLower(name)
		if strings.Contains(n, "gemini") && strings.Contains(n, "pro") {
			gpV = append(gpV, pct)
		}
		if strings.Contains(n, "gemini") && strings.Contains(n, "flash") {
			gfV = append(gfV, pct)
		}
		if strings.Contains(n, "claude") {
			clV = append(clV, pct)
		}
	}
	minPtr := func(vals []int) *int {
		if len(vals) == 0 {
			return nil
		}
		m := vals[0]
		for _, v := range vals[1:] {
			if v < m {
				m = v
			}
		}
		return &m
	}
	return minPtr(gpV), minPtr(gfV), minPtr(clV)
}

func runList() error {
	return runListWithWriter(os.Stdout, false, false)
}

func runListWithWriter(w io.Writer, asJSON bool, live bool) error {
	if live {
		_ = api.SyncActiveCLIUsage(context.Background())
	}
	accounts, err := db.ListAccounts()
	if err != nil {
		return err
	}

	activeAgy := db.GetActiveForTarget(string(target.Agy))
	activeIDE := db.GetActiveForTarget(string(target.IDE))

	if asJSON {
		out := make([]listAccountJSON, 0, len(accounts))
		for _, a := range accounts {
			var tags []string
			activeCLI := a.ID != "" && a.ID == activeAgy
			activeIDEFlag := a.ID != "" && a.ID == activeIDE
			if activeCLI {
				tags = append(tags, "cli")
			}
			if activeIDEFlag {
				tags = append(tags, "ide")
			}
			if a.IsActive && len(tags) == 0 {
				tags = append(tags, "active")
			}
			loggedIn := !a.IsPending()
			authState := "logged_in"
			healthStatus := "healthy"
			var tokExpired bool
			if !loggedIn {
				authState = "pending_login"
				healthStatus = "pending"
				tags = append(tags, "pending")
			} else {
				switch a.Status {
				case "validation_required":
					authState = "validation_required"
					healthStatus = "validation_required"
					tags = append(tags, "verify")
				case "blocked":
					authState = "blocked"
					healthStatus = "blocked"
					tags = append(tags, "blocked")
				case "paid_disabled":
					authState = "paid_disabled"
					healthStatus = "paid_disabled"
					tags = append(tags, "paid-off")
				case "reauth_required":
					authState = "reauth_required"
					healthStatus = "reauth_required"
					tags = append(tags, "reauth")
				}
				tokExpired = db.IsTokenExpired(a.Token)
				if tokExpired {
					tags = append(tags, "token-exp")
				}
			}
			cooldownISO := ""
			if a.IsInCooldown() {
				cooldownISO = time.Unix(a.CooldownUntil, 0).UTC().Format(time.RFC3339)
				tags = append(tags, "cooldown")
				if healthStatus == "healthy" {
					healthStatus = "cooldown"
				}
			}
			tokExpiry := ""
			if a.Token != nil && a.Token.ExpiryTimestamp > 0 {
				tokExpiry = time.Unix(a.Token.ExpiryTimestamp, 0).UTC().Format(time.RFC3339)
			}
			gp, gf, cl := quotaGroups(a.Quota)
			gpVal, gfVal, clVal := quotaGroupValues(a.Quota)

			var models []listModelJSON
			var avgRem, avgUsed *int
			var h5Rem, h5Used, wkRem, wkUsed *int
			var h5Reset, wkReset, gemWkReset, claudeWkReset string
			var hasLiveUsage, weeklyStarted bool
			var usageGroups []db.QuotaGroup
			quotaUpdatedAt := ""
			now := time.Now()

			if a.Quota != nil {
				usageGroups = a.Quota.UsageGroups
				quotaUpdatedAt = a.Quota.UpdatedAt

				if len(a.Quota.Models) > 0 {
					models = make([]listModelJSON, 0, len(a.Quota.Models))
					sumRem := 0
					for name, m := range a.Quota.Models {
						rem := clampPct(m.Percentage)
						sumRem += rem
						models = append(models, listModelJSON{
							Provider:     modelProvider(name),
							Name:         name,
							RemainingPct: rem,
							UsedPct:      100 - rem,
							ResetTime:    m.ResetTime,
						})
					}
					slices.SortFunc(models, func(x, y listModelJSON) int {
						if c := cmp.Compare(y.RemainingPct, x.RemainingPct); c != 0 {
							return c
						}
						return cmp.Compare(x.Name, y.Name)
					})
					avgR := sumRem / len(models)
					avgU := 100 - avgR
					avgRem = &avgR
					avgUsed = &avgU
				}

				if len(usageGroups) > 0 {
					hasLiveUsage = true
					var h5Vals, wkVals, allVals []int
					for _, g := range usageGroups {
						gLow := strings.ToLower(g.Name)
						isGem := strings.Contains(gLow, "gemini")
						isClaude := strings.Contains(gLow, "claude") || strings.Contains(gLow, "gpt")
						for _, b := range g.Buckets {
							rem := clampPct(b.RemainingPct)
							allVals = append(allVals, rem)
							switch strings.ToLower(b.Window) {
							case "5h":
								h5Vals = append(h5Vals, rem)
								h5Reset = pickEarlierFutureISO(h5Reset, b.ResetTime, now)
							case "weekly":
								wkVals = append(wkVals, rem)
								wkReset = pickEarlierFutureISO(wkReset, b.ResetTime, now)
								if isGem {
									gemWkReset = pickEarlierFutureISO(gemWkReset, b.ResetTime, now)
								}
								if isClaude {
									claudeWkReset = pickEarlierFutureISO(claudeWkReset, b.ResetTime, now)
								}
							}
						}
					}
					weeklyStarted = wkReset != ""
					if len(h5Vals) > 0 {
						m := slices.Min(h5Vals)
						u := 100 - m
						h5Rem = &m
						h5Used = &u
					}
					if len(wkVals) > 0 {
						m := slices.Min(wkVals)
						u := 100 - m
						wkRem = &m
						wkUsed = &u
					}
					if len(allVals) > 0 {
						sum := 0
						for _, v := range allVals {
							sum += v
						}
						avgR := sum / len(allVals)
						avgU := 100 - avgR
						avgRem = &avgR
						avgUsed = &avgU
					}
				}
			}

			gemUsable := groupUsableBottleneckPct(usageGroups, "gemini")
			claudeUsable := groupUsableBottleneckPct(usageGroups, "claude")
			if healthStatus == "healthy" && wkRem != nil && *wkRem <= 0 {
				healthStatus = "exhausted"
			}
			_, _, effScore := computeOptimalAccountScore(&a, "all", activeAgy, now)

			out = append(out, listAccountJSON{
				ID:                    a.ID,
				Email:                 a.Email,
				Name:                  a.Name,
				Tier:                  a.Tier,
				LoggedIn:              loggedIn,
				AuthState:             authState,
				HealthStatus:          healthStatus,
				StatusReason:          a.StatusReason,
				ValidationURL:         a.ValidationURL,
				CooldownUntil:         cooldownISO,
				Status:                strings.Join(tags, ","),
				ActiveCLI:             activeCLI,
				ActiveIDE:             activeIDEFlag,
				TokenExpired:          tokExpired,
				TokenExpiry:           tokExpiry,
				GemPro:                gp,
				GemFlash:              gf,
				Claude:                cl,
				GemProPct:             gpVal,
				GemFlashPct:           gfVal,
				ClaudePct:             clVal,
				AvgRemainingPct:       avgRem,
				AvgUsedPct:            avgUsed,
				FiveHourRemainingPct:  h5Rem,
				FiveHourUsedPct:       h5Used,
				WeeklyRemainingPct:    wkRem,
				WeeklyUsedPct:         wkUsed,
				GeminiUsablePct:       gemUsable,
				ClaudeUsablePct:       claudeUsable,
				EfficiencyScore:       effScore,
				FiveHourResetTime:     h5Reset,
				WeeklyResetTime:       wkReset,
				GeminiWeeklyResetTime: gemWkReset,
				ClaudeWeeklyResetTime: claudeWkReset,
				WeeklyStarted:         weeklyStarted,
				HasLiveUsage:          hasLiveUsage,
				UsageGroups:           usageGroups,
				QuotaUpdatedAt:        quotaUpdatedAt,
				Models:                models,
			})
		}
		enc, err := json.MarshalIndent(out, "", "  ")
		if err != nil {
			return err
		}
		fmt.Fprintln(w, string(enc))
		return nil
	}

	if len(accounts) == 0 {
		fmt.Fprintln(w, "No accounts yet.")
		fmt.Fprintln(w, "  anti login        — browser OAuth")
		fmt.Fprintln(w, "  anti import-ide   — pull from signed-in Antigravity IDE")
		return nil
	}

	fmt.Fprintf(w, "%-36s %-14s %10s %10s %10s\n", "EMAIL", "STATUS", "GEM-PRO", "GEM-FLASH", "CLAUDE")
	fmt.Fprintln(w, strings.Repeat("-", 84))
	for _, a := range accounts {
		var tags []string
		if a.ID != "" && a.ID == activeAgy {
			tags = append(tags, "cli")
		}
		if a.ID != "" && a.ID == activeIDE {
			tags = append(tags, "ide")
		}
		if a.IsActive && len(tags) == 0 {
			tags = append(tags, "active")
		}
		if a.IsPending() {
			tags = append(tags, "pending")
		} else {
			switch a.Status {
			case "validation_required":
				tags = append(tags, "verify")
			case "blocked":
				tags = append(tags, "blocked")
			case "paid_disabled":
				tags = append(tags, "paid-off")
			case "reauth_required":
				tags = append(tags, "reauth")
			}
			if db.IsTokenExpired(a.Token) {
				tags = append(tags, "token-exp")
			}
		}
		status := strings.Join(tags, ",")
		gp, gf, cl := quotaGroups(a.Quota)
		fmt.Fprintf(w, "%-36s %-14s %10s %10s %10s\n", a.Email, status, gp, gf, cl)
	}
	return nil
}

var listCmd = &cobra.Command{
	Use:     "list",
	Aliases: []string{"ls"},
	Short:   "List accounts with quota summary",
	Args:    cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return runListWithWriter(cmd.OutOrStdout(), listJSON, listLive)
	},
}

func quotaGroups(q *db.Quota) (gp, gf, cl string) {
	if q == nil || len(q.Models) == 0 {
		return "-", "-", "-"
	}
	var gpV, gfV, clV []int
	for name, m := range q.Models {
		n := strings.ToLower(name)
		if strings.Contains(n, "gemini") && strings.Contains(n, "pro") {
			gpV = append(gpV, m.Percentage)
		}
		if strings.Contains(n, "gemini") && strings.Contains(n, "flash") {
			gfV = append(gfV, m.Percentage)
		}
		if strings.Contains(n, "claude") {
			clV = append(clV, m.Percentage)
		}
	}
	return minPct(gpV), minPct(gfV), minPct(clV)
}

func minPct(vals []int) string {
	if len(vals) == 0 {
		return "-"
	}
	m := vals[0]
	for _, v := range vals[1:] {
		if v < m {
			m = v
		}
	}
	return fmt.Sprintf("%d%%", m)
}

var infoCmd = &cobra.Command{
	Use:               "info <email|alias>",
	Short:             "Detailed quotas for one account",
	Args:              cobra.ExactArgs(1),
	ValidArgsFunction: completeAccountsAndAliases,
	RunE: func(cmd *cobra.Command, args []string) error {
		acc, err := findAccount(args[0])
		if err != nil {
			return err
		}
		fmt.Printf("Account: %s\n", acc.Email)
		if acc.Tier != "" {
			fmt.Printf("Tier: %s\n", acc.Tier)
		}
		if acc.Token != nil {
			exp := "unknown"
			if acc.Token.ExpiryTimestamp > 0 {
				exp = time.Unix(acc.Token.ExpiryTimestamp, 0).Local().Format(time.RFC3339)
			}
			fmt.Printf("Token expiry: %s", exp)
			if db.IsTokenExpired(acc.Token) {
				fmt.Print(" (expired)")
			}
			fmt.Println()
		}
		if acc.Quota != nil && len(acc.Quota.UsageGroups) > 0 {
			fmt.Println("\n5-Hour & Weekly Limits:")
			for _, g := range acc.Quota.UsageGroups {
				fmt.Printf("  %s\n", g.Name)
				for _, b := range g.Buckets {
					fmt.Printf("    - %-26s Remaining: %3d%%  Used: %3d%%  Reset: %s\n", b.Name, b.RemainingPct, b.UsedPct, b.ResetTime)
				}
			}
		}
		if acc.Quota == nil || len(acc.Quota.Models) == 0 {
			fmt.Println("No quota data. Run: anti refresh " + acc.Email)
			return nil
		}
		fmt.Printf("\n%-12s %-48s %6s  %s\n", "PROVIDER", "MODEL", "SCORE", "RESET")
		fmt.Println(strings.Repeat("-", 90))
		type row struct {
			name string
			pct  int
			rst  string
		}
		var rows []row
		for name, m := range acc.Quota.Models {
			rows = append(rows, row{name, m.Percentage, m.ResetTime})
		}
		slices.SortFunc(rows, func(a, b row) int {
			if c := cmp.Compare(b.pct, a.pct); c != 0 {
				return c
			}
			return cmp.Compare(a.name, b.name)
		})
		for _, r := range rows {
			provider := "OTHER"
			ln := strings.ToLower(r.name)
			if strings.Contains(ln, "gemini") {
				provider = "GOOGLE"
			} else if strings.Contains(ln, "claude") {
				provider = "ANTHROPIC"
			}
			display := strings.TrimPrefix(r.name, "cloudaicompanion.googleapis.com/")
			fmt.Printf("%-12s %-48s %5d%%  %s\n", provider, display, r.pct, r.rst)
		}
		return nil
	},
}

var statusCmd = &cobra.Command{
	Use:   "status",
	Short: "Active account quick view",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		accounts, err := db.ListAccounts()
		if err != nil {
			return err
		}
		var active *db.Account
		for i := range accounts {
			if accounts[i].IsActive {
				active = &accounts[i]
				break
			}
		}
		if active == nil && len(accounts) > 0 {
			active = &accounts[0]
		}
		cmd.Printf("Mode:           %s\n", dataModeLabel())
		if active == nil {
			cmd.Println("No accounts. Run: anti login")
			return nil
		}
		cmd.Printf("Active Account: %s\n", active.Email)
		gp, _, cl := quotaGroups(active.Quota)
		cmd.Printf("Gemini Pro:     %s\n", gp)
		cmd.Printf("Claude:         %s\n", cl)
		return nil
	},
}

var switchCmd = &cobra.Command{
	Use:               "switch <email|alias>",
	Short:             "Apply account to target product(s)",
	Args:              cobra.ExactArgs(1),
	ValidArgsFunction: completeAccountsAndAliases,
	RunE: func(cmd *cobra.Command, args []string) error {
		targetFlag := switchTarget
		if v, err := cmd.Flags().GetString("target"); err == nil {
			targetFlag = v
		}
		tgt, err := target.Parse(targetFlag)
		if err != nil {
			return err
		}
		acc, err := findAccount(args[0])
		if err != nil {
			return err
		}
		noSync := switchNoSync
		if v, err := cmd.Flags().GetBool("no-sync"); err == nil {
			noSync = v
		}
		skipDeviceCheck := switchSkipDeviceCheck
		if v, err := cmd.Flags().GetBool("skip-device-check"); err == nil {
			skipDeviceCheck = v
		}
		restartIDE := switchRestartIDE
		if v, err := cmd.Flags().GetBool("restart-ide"); err == nil {
			restartIDE = v
		}
		return switchAccountToTargetEx(cmd.Context(), cmd.OutOrStdout(), cmd.ErrOrStderr(), cmd.InOrStdin(), acc, tgt, noSync, skipDeviceCheck, restartIDE)
	},
}

func switchAccountToTarget(acc *db.Account, tgt target.Target) error {
	return switchAccountToTargetWithOptions(acc, tgt, false)
}

func switchAccountToTargetWithOptions(acc *db.Account, tgt target.Target, noSync bool) error {
	return switchAccountToTargetFull(context.Background(), os.Stdout, os.Stderr, os.Stdin, acc, tgt, noSync, false)
}

func switchAccountToTargetFull(ctx context.Context, out, errOut io.Writer, in io.Reader, acc *db.Account, tgt target.Target, noSync bool, skipDeviceCheck bool) error {
	return switchAccountToTargetEx(ctx, out, errOut, in, acc, tgt, noSync, skipDeviceCheck, false)
}

func switchAccountToTargetEx(ctx context.Context, out, errOut io.Writer, in io.Reader, acc *db.Account, tgt target.Target, noSync bool, skipDeviceCheck bool, restartIDE bool) error {
	if out == nil {
		out = os.Stdout
	}
	if errOut == nil {
		errOut = os.Stderr
	}
	if acc == nil {
		return fmt.Errorf("account is nil")
	}
	if acc.IsPending() {
		return fmt.Errorf("account %s is not logged in yet — run: anti login %s", acc.Email, acc.Email)
	}
	if acc.Status == "validation_required" {
		reason := strings.TrimSpace(acc.StatusReason)
		if reason == "" {
			reason = "Google / Antigravity tarayıcı doğrulaması gerekiyor"
		}
		fmt.Fprintf(out, "⚠ Warning: %s requires account verification (%s)\n  Run: anti verify-account %s\n", acc.Email, reason, acc.Email)
	} else if acc.Status == "blocked" {
		reason := strings.TrimSpace(acc.StatusReason)
		if reason == "" {
			reason = "account blocked/restricted by Antigravity"
		}
		fmt.Fprintf(out, "⚠ Warning: %s is marked BLOCKED (%s)\n", acc.Email, reason)
	} else if acc.Status == "paid_disabled" {
		fmt.Fprintf(out, "⚠ Warning: %s has paid features disabled (Free tier)\n", acc.Email)
	}
	if acc.Token == nil {
		return fmt.Errorf("could not decrypt token for %s (run anti doctor)", acc.Email)
	}
	if db.IsTokenExpired(acc.Token) {
		fmt.Fprintln(out, "Token expired; refreshing…")
		if _, _, err := api.ValidateAccount(acc); err != nil {
			return fmt.Errorf("refresh before switch: %w", err)
		}
		if acc.Token == nil {
			return fmt.Errorf("refreshed token for %s is nil", acc.Email)
		}
	}

	// Safety guard: Antigravity 2.0 Desktop shares the OS credential store with agy CLI.
	// Check/stop running IDE before any browser agy login or credstore write when --restart-ide is set,
	// or emit a warning without breaking existing scripts.
	restartedIDEForCLI := false
	if tgt == target.Agy {
		ideSt := getIDEStatusFn()
		if ideSt.Running {
			if restartIDE {
				fmt.Fprintln(out, "Antigravity is running; closing before CLI switch to prevent credential conflicts…")
				if err := killIDEFn(); err != nil {
					return fmt.Errorf("stop Antigravity before CLI switch: %w", err)
				}
				restartedIDEForCLI = true
			} else {
				fmt.Fprintln(out, "⚠ Warning: Antigravity is currently running and shares the CLI credential store; close/reopen Antigravity or pass --restart-ide for a conflict-free switch.")
			}
		}
	}

	usesV2DesktopFallback := tgt == target.IDE && paths.FindIDEStateDB() == "" && process.FindExecutable(target.IDE) != ""
	if !skipDeviceCheck && (target.UsesCredentialStore(tgt) || usesV2DesktopFallback) {
		importedEmail, err := ensureDeviceVerifiedForCLI(ctx, out, errOut, in)
		if err != nil {
			if restartedIDEForCLI {
				_ = startIDEFn()
			}
			return err
		}
		if importedEmail != "" && strings.EqualFold(importedEmail, acc.Email) {
			if reloaded, rErr := db.FindAccount(acc.Email); rErr == nil && reloaded != nil && reloaded.Token != nil {
				acc = reloaded
			}
		}
	}

	fmt.Fprintf(out, "Switching %s → %s\n", acc.Email, target.Label(tgt))
	targets := target.Expand(tgt)
	var errs []string
	succeeded := 0
	for _, t := range targets {
		usedV2DesktopFallback := t == target.IDE && paths.FindIDEStateDB() == "" && process.FindExecutable(target.IDE) != ""
		if err := switchOneFn(acc, t); err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", target.Label(t), err))
			fmt.Fprintf(out, "  ✗ %s: %v\n", target.Label(t), err)
			continue
		}
		fmt.Fprintf(out, "  ✓ %s\n", target.Label(t))
		succeeded++
		if acc.ID != "" {
			_ = db.SetActiveForTarget(string(t), acc.ID)
			if usedV2DesktopFallback {
				_ = db.SetActiveForTarget(string(target.Agy), acc.ID)
			}
		}
	}
	if restartedIDEForCLI {
		if err := startIDEFn(); err != nil {
			fmt.Fprintf(errOut, "Warning: switched CLI token, but failed to reopen Antigravity: %v\n", err)
		} else {
			fmt.Fprintln(out, "  ✓ Reopened Antigravity with updated credentials")
			if succeeded > 0 && acc.ID != "" && paths.FindIDEStateDB() == "" {
				_ = db.SetActiveForTarget(string(target.IDE), acc.ID)
			}
		}
	}
	if succeeded > 0 {
		_ = db.SetActive(acc.Email)
		if !noSync && target.UsesCredentialStore(tgt) {
			_ = api.SyncActiveCLIUsage(context.Background())
		}
	}
	if len(errs) > 0 && succeeded == 0 {
		return fmt.Errorf("switch failed: %s", strings.Join(errs, "; "))
	}
	if len(errs) > 0 {
		return fmt.Errorf("partial switch failure: %s", strings.Join(errs, "; "))
	}
	return nil
}

// findAccount resolves an alias or pattern, preferring exact case-insensitive
// email matches before substring fallback, and rejects empty patterns.
func findAccount(pattern string) (*db.Account, error) {
	p := strings.TrimSpace(pattern)
	if p == "" {
		return nil, fmt.Errorf("account pattern cannot be empty")
	}
	resolved := strings.TrimSpace(resolve(p))
	if resolved == "" {
		return nil, fmt.Errorf("account pattern cannot be empty")
	}
	accounts, err := db.ListAccounts()
	if err != nil {
		return nil, err
	}
	for i := range accounts {
		if strings.EqualFold(accounts[i].Email, resolved) {
			return &accounts[i], nil
		}
	}
	for i := range accounts {
		if paths.MatchEmail(accounts[i].Email, resolved) {
			return &accounts[i], nil
		}
	}
	return nil, fmt.Errorf("account matching %q not found", resolved)
}

func confirmPrompt(in io.Reader, prompt string) bool {
	fmt.Print(prompt)
	line, _ := bufio.NewReader(in).ReadString('\n')
	ans := strings.ToLower(strings.TrimSpace(line))
	return ans == "y" || ans == "yes"
}

func switchOne(acc *db.Account, t target.Target) error {
	if target.UsesCredentialStore(t) {
		if lockDir, dErr := paths.EnsureAgentDir(); dErr == nil {
			if rel, ok, lErr := paths.AcquireFileLock(filepath.Join(lockDir, "credstore.lock"), true); lErr == nil && ok {
				defer rel()
			}
		}
	}
	return process.SwitchFlow(process.SwitchOptions{
		Target: t,
		Inject: func() error {
			if target.UsesCredentialStore(t) {
				if err := credstore.WriteToken(acc.Token); err != nil {
					return fmt.Errorf("credential store: %w", err)
				}
				provider.DefaultACPPool().CloseAll()
			}
			if target.UsesSQLiteInject(t) {
				if paths.FindIDEStateDB() == "" && process.FindExecutable(target.IDE) != "" {
					if err := credstore.WriteToken(acc.Token); err != nil {
						return fmt.Errorf("credential store (Antigravity 2.0): %w", err)
					}
					fmt.Println("  ℹ Antigravity 2.0 detected (uses agy credential store); updated credentials and restarted desktop app.")
					return nil
				}
				if err := db.InjectTokenIntoStateDB(acc, "ide"); err != nil {
					return err
				}
			}
			return nil
		},
	})
}

var refreshCmd = &cobra.Command{
	Use:               "refresh <email|alias>",
	Short:             "Refresh live quotas for one account",
	Args:              cobra.ExactArgs(1),
	ValidArgsFunction: completeAccountsAndAliases,
	RunE: func(cmd *cobra.Command, args []string) error {
		acc, err := findAccount(args[0])
		if err != nil {
			return err
		}
		fmt.Printf("Refreshing quota for %s...\n", acc.Email)
		if err := api.RefreshAccountQuota(acc); err != nil {
			return err
		}
		fmt.Println("Quota updated successfully.")
		return nil
	},
}

var refreshAllCmd = &cobra.Command{
	Use:   "refresh-all",
	Short: "Refresh quotas for all accounts",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		accounts, err := db.ListAccounts()
		if err != nil {
			return err
		}
		if len(accounts) == 0 {
			fmt.Println("No accounts. Run: anti login")
			return nil
		}
		fmt.Printf("Starting bulk refresh for %d accounts...\n\n", len(accounts))
		ok, fail, skipped := 0, 0, 0
		processed := 0
		for i := range accounts {
			fmt.Printf("→ %s\n", accounts[i].Email)
			if accounts[i].IsPending() {
				fmt.Println("  ○ skipped (not logged in yet)")
				skipped++
				continue
			}
			if accounts[i].Status == "blocked" || accounts[i].Status == "reauth_required" || accounts[i].Status == "validation_required" {
				fmt.Printf("  ○ skipped (status: %s)\n", accounts[i].Status)
				skipped++
				continue
			}
			if accounts[i].IsInCooldown() {
				fmt.Printf("  ○ skipped (cooldown until %s)\n", time.Unix(accounts[i].CooldownUntil, 0).Local().Format(time.RFC3339))
				skipped++
				continue
			}
			if processed > 0 && refreshAllSpacing > 0 && !testing.Testing() {
				jitter := time.Duration(rand.Int63n(int64(refreshAllSpacing/2 + 1)))
				time.Sleep(refreshAllSpacing + jitter)
			}
			processed++
			if err := api.RefreshAccountQuota(&accounts[i]); err != nil {
				fmt.Printf("  ✗ %v\n", err)
				fail++
				var apiErr *api.APIError
				if errors.As(err, &apiErr) && apiErr.IsRateLimited() {
					fmt.Println("  ⚠ Rate limit (429) algılandı; havuzu korumak için toplu yenileme durduruldu.")
					break
				}
				continue
			}
			fmt.Println("  ✓ ok")
			ok++
		}
		fmt.Printf("\nCompleted: %d successful", ok)
		if skipped > 0 {
			fmt.Printf(", %d pending", skipped)
		}
		if fail > 0 {
			fmt.Printf(", %d failed", fail)
		}
		fmt.Println()
		if fail > 0 {
			return fmt.Errorf("%d account(s) failed to refresh", fail)
		}
		return nil
	},
}

var validateCmd = &cobra.Command{
	Use:   "validate",
	Short: "Refresh expired tokens and check missing/reauth accounts",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		accounts, err := db.ListAccounts()
		if err != nil {
			return err
		}
		if len(accounts) == 0 {
			cmd.Println("No accounts. Run: anti login")
			return nil
		}
		cmd.Println("Validating all account tokens...")
		valid, refreshed, pending, skipped, errCount := 0, 0, 0, 0, 0
		processed := 0
		for i := range accounts {
			if accounts[i].IsPending() {
				cmd.Printf("○ %s: pending login (run: anti login --email %s)\n", accounts[i].Email, accounts[i].Email)
				pending++
				continue
			}
			if !validateForce {
				if accounts[i].IsInCooldown() {
					cmd.Printf("○ %s: skipped (cooldown until %s)\n", accounts[i].Email, time.Unix(accounts[i].CooldownUntil, 0).Local().Format(time.RFC3339))
					skipped++
					continue
				}
				if accounts[i].Status == "reauth_required" || (accounts[i].Status == "blocked" && api.IsStickyBlocked(&accounts[i])) {
					cmd.Printf("○ %s: skipped (status: %s)\n", accounts[i].Email, accounts[i].Status)
					skipped++
					continue
				}
			}
			if processed > 0 && validateSpacing > 0 && !testing.Testing() {
				jitter := time.Duration(rand.Int63n(int64(validateSpacing/2 + 1)))
				time.Sleep(validateSpacing + jitter)
			}
			processed++

			v, r, err := api.ValidateAccount(&accounts[i])
			if err != nil {
				cmd.Printf("✗ %s: %v\n", accounts[i].Email, err)
				var apiErr *api.APIError
				if errors.As(err, &apiErr) {
					if apiErr.IsRateLimited() {
						errCount++
						cmd.Println("⚠ Rate limit (429) algılandı; havuzu korumak için doğrulama durduruldu.")
						break
					}
					if apiErr.IsAuthRevoked() {
						_ = db.UpdateAccountStatus(accounts[i].Email, "reauth_required", err.Error())
					}
				}
				errCount++
				continue
			}
			eligSt, eligReason, eligValURL, eligErr := checkEligibilityForValidate(&accounts[i])
			if eligErr != nil {
				var apiErr *api.APIError
				if errors.As(eligErr, &apiErr) && apiErr.IsRateLimited() {
					cmd.Printf("✗ %s: rate limit (429) — %v\n", accounts[i].Email, eligErr)
					errCount++
					break
				}
			}
			switch eligSt {
			case "cooldown":
				cmd.Printf("⚠ %s: COOLDOWN — %s\n", accounts[i].Email, eligReason)
				skipped++
				continue
			case "validation_required":
				_ = db.UpdateAccountStatusWithURL(accounts[i].Email, "validation_required", eligReason, eligValURL)
				cmd.Printf("⚠ %s: VALIDATION REQUIRED — %s\n", accounts[i].Email, eligReason)
				if eligValURL != "" {
					cmd.Printf("  → Verify in browser: anti verify-account %s\n", accounts[i].Email)
				}
				valid++
				continue
			case "blocked":
				_ = db.UpdateAccountStatus(accounts[i].Email, "blocked", eligReason)
				cmd.Printf("✗ %s: BLOCKED — %s\n", accounts[i].Email, eligReason)
				errCount++
				continue
			case "paid_disabled":
				_ = db.UpdateAccountStatus(accounts[i].Email, "paid_disabled", eligReason)
				cmd.Printf("⚠ %s: PAID DISABLED — %s\n", accounts[i].Email, eligReason)
				valid++
				continue
			case "active":
				if accounts[i].Status != "" && accounts[i].Status != "active" && !api.IsStickyBlocked(&accounts[i]) {
					_ = db.UpdateAccountStatus(accounts[i].Email, "active", "")
				}
			}
			if r {
				cmd.Printf("✓ %s: Token refreshed\n", accounts[i].Email)
				refreshed++
			} else if v {
				cmd.Printf("✓ %s: Token valid\n", accounts[i].Email)
				valid++
			}
		}
		cmd.Printf("\nSummary:\n  Valid: %d\n  Refreshed: %d\n", valid, refreshed)
		if skipped > 0 {
			cmd.Printf("  Skipped (cooldown/status): %d\n", skipped)
		}
		if pending > 0 {
			cmd.Printf("  Pending login: %d\n", pending)
		}
		if errCount > 0 {
			cmd.Printf("  Errors: %d\n", errCount)
			return fmt.Errorf("%d account(s) failed validation", errCount)
		}
		return nil
	},
}

var syncCmd = &cobra.Command{
	Use:   "sync",
	Short: "Compare local DB vs IDE / CLI credential store",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		fmt.Println("Account Sync Status")
		fmt.Printf("  Local DB: %s\n", paths.CloudAccountsDBPath())
		if ide := paths.FindStateDB("ide"); ide != "" {
			fmt.Printf("  IDE DB:   %s\n", ide)
		} else {
			fmt.Println("  IDE DB:   (not found)")
		}
		if exe := process.FindAgyExecutable(); exe != "" {
			fmt.Printf("  agy CLI:  %s\n", exe)
		} else {
			fmt.Println("  agy CLI:  (not found on PATH)")
		}
		fmt.Println()

		accounts, err := db.ListAccounts()
		if err != nil {
			return err
		}
		activeAgy := db.GetActiveForTarget(string(target.Agy))
		activeIDE := db.GetActiveForTarget(string(target.IDE))
		cliSet := map[string]*db.Account{}
		if len(accounts) == 0 {
			fmt.Println("Local accounts: (none) — anti login")
		} else {
			fmt.Println("Local accounts:")
			for i := range accounts {
				a := &accounts[i]
				cliSet[a.Email] = a
				var marks []string
				if a.ID != "" && a.ID == activeAgy {
					marks = append(marks, "cli")
				}
				if a.ID != "" && a.ID == activeIDE {
					marks = append(marks, "ide")
				}
				extra := ""
				if len(marks) > 0 {
					extra = " [" + strings.Join(marks, ",") + "]"
				}
				fmt.Printf("  • %s%s\n", a.Email, extra)
			}
		}

		// IDE
		if ideEmail, ideErr := db.GetIDEActiveEmail(); ideErr != nil {
			fmt.Printf("\nIDE active: unavailable (%v)\n", ideErr)
		} else if ideEmail == "" {
			fmt.Println("\nIDE active: (none)")
		} else {
			fmt.Printf("\nIDE active: %s\n", ideEmail)
			if _, ok := cliSet[ideEmail]; ok {
				fmt.Println("  Present in local DB.")
			} else {
				fmt.Println("  Not in local DB — run: anti import-ide")
			}
		}

		// CLI credential store
		if tok, err := credstore.ReadToken(); err != nil {
			fmt.Printf("\nCLI (agy) credential store: unavailable (%v)\n", err)
		} else if tok == nil {
			fmt.Println("\nCLI (agy) credential store: (empty)")
		} else {
			email := ""
			if tok.AccessToken != "" {
				if ui, err := api.FetchUserInfo(tok.AccessToken); err == nil && ui != nil {
					email = ui.Email
				}
			}
			if email == "" && tok.RefreshToken != "" {
				// match local by non-empty refresh token
				for _, a := range accounts {
					if a.Token != nil && a.Token.RefreshToken == tok.RefreshToken {
						email = a.Email
						break
					}
				}
			}
			if email == "" {
				fmt.Println("\nCLI (agy) credential store: present (email unknown)")
				fmt.Println("  Run: anti import-cli")
			} else {
				fmt.Printf("\nCLI (agy) credential store: %s\n", email)
				if _, ok := cliSet[email]; ok {
					fmt.Println("  Present in local DB.")
				} else {
					fmt.Println("  Not in local DB — run: anti import-cli")
				}
			}
		}
		return nil
	},
}

var removeCmd = &cobra.Command{
	Use:               "remove <email|alias>",
	Aliases:           []string{"rm"},
	Short:             "Delete account from local DB",
	Args:              cobra.ExactArgs(1),
	ValidArgsFunction: completeAccountsAndAliases,
	RunE: func(cmd *cobra.Command, args []string) error {
		acc, err := findAccount(args[0])
		if err != nil {
			return err
		}
		yes := removeYes
		if v, err := cmd.Flags().GetBool("yes"); err == nil {
			yes = v
		}
		if !yes && !confirmPrompt(cmd.InOrStdin(), fmt.Sprintf("Remove %s from local database? [y/N]: ", acc.Email)) {
			cmd.Println("Cancelled.")
			return nil
		}
		if err := db.RemoveAccount(acc.Email); err != nil {
			return err
		}
		cmd.Printf("Removed %s\n", acc.Email)
		return nil
	},
}

var tierCmd = &cobra.Command{
	Use:   "tier <email|alias> <ultra|pro|student|plus|free|clear>",
	Short: "Set or clear account plan tier (ultra|pro|student|plus|free|clear)",
	Args:  cobra.ExactArgs(2),
	ValidArgsFunction: func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		if len(args) == 0 {
			return completeAccountsAndAliases(cmd, args, toComplete)
		}
		if len(args) == 1 {
			return []string{"ultra", "pro", "student", "plus", "free", "clear"}, cobra.ShellCompDirectiveNoFileComp
		}
		return nil, cobra.ShellCompDirectiveNoFileComp
	},
	RunE: func(cmd *cobra.Command, args []string) error {
		acc, err := findAccount(args[0])
		if err != nil {
			return err
		}
		norm, err := db.NormalizeTier(args[1])
		if err != nil {
			return err
		}
		if err := db.UpdateAccountTier(acc.Email, norm); err != nil {
			return err
		}
		if norm == "" {
			cmd.Printf("Cleared tier for %s\n", acc.Email)
		} else {
			cmd.Printf("Set tier for %s -> %s\n", acc.Email, norm)
		}
		return nil
	},
}

var registerCmd = &cobra.Command{
	Use:     "register <email> [email...]",
	Aliases: []string{"roster"},
	Short:   "Pre-register account email(s) without password for OAuth tracking",
	Args:    cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		tierVal := registerTier
		if v, err := cmd.Flags().GetString("tier"); err == nil {
			tierVal = v
		}
		nameVal := registerName
		if v, err := cmd.Flags().GetString("name"); err == nil {
			nameVal = v
		}
		if _, err := db.NormalizeTier(tierVal); err != nil {
			return err
		}
		for _, raw := range args {
			email := strings.TrimSpace(raw)
			if email == "" {
				continue
			}
			created, err := db.AddPendingAccount(email, tierVal, nameVal)
			if err != nil {
				return err
			}
			if created {
				cmd.Printf("Added %s (pending login)\n", email)
			} else {
				cmd.Printf("Updated %s\n", email)
			}
		}
		return nil
	},
}

var blockReason string

var blockCmd = &cobra.Command{
	Use:               "block <email|alias>",
	Short:             "Mark an account as suspended/blocked by Antigravity",
	Args:              cobra.ExactArgs(1),
	ValidArgsFunction: completeAccountsAndAliases,
	RunE: func(cmd *cobra.Command, args []string) error {
		acc, err := findAccount(args[0])
		if err != nil {
			return err
		}
		reason := strings.TrimSpace(blockReason)
		if reason == "" {
			reason = "[manual] Hesap Antigravity tarafından askıya alındı / erişim durduruldu"
		} else if !strings.HasPrefix(reason, "[") {
			reason = "[manual] " + reason
		}
		if err := db.UpdateAccountStatus(acc.Email, "blocked", reason); err != nil {
			return err
		}
		cmd.Printf("✓ %s marked as blocked (%s)\n", acc.Email, reason)
		return nil
	},
}

var unblockCmd = &cobra.Command{
	Use:               "unblock <email|alias>",
	Short:             "Clear blocked/suspended status on an account",
	Args:              cobra.ExactArgs(1),
	ValidArgsFunction: completeAccountsAndAliases,
	RunE: func(cmd *cobra.Command, args []string) error {
		acc, err := findAccount(args[0])
		if err != nil {
			return err
		}
		if err := db.UpdateAccountStatus(acc.Email, "active", ""); err != nil {
			return err
		}
		cmd.Printf("✓ %s cleared back to active\n", acc.Email)
		return nil
	},
}

func completeAccountsAndAliases(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	if len(args) > 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	var completions []string
	accounts, err := db.ListAccounts()
	if err == nil {
		for _, acc := range accounts {
			desc := "Account"
			if acc.Name != "" {
				desc = acc.Name
			}
			completions = append(completions, acc.Email+"\t"+desc)
		}
	}
	for alias, email := range aliases.Load() {
		completions = append(completions, alias+"\t"+"Alias for "+email)
	}
	return completions, cobra.ShellCompDirectiveNoFileComp
}
