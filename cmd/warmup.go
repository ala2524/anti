package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"
	"github.com/ala2524/anti/internal/api"
	"github.com/ala2524/anti/internal/credstore"
	"github.com/ala2524/anti/internal/db"
	"github.com/ala2524/anti/internal/paths"
	"github.com/ala2524/anti/internal/target"
)

var (
	warmupAccounts string
	warmupGroup    string
	warmupDelay    int
	warmupMax      int
	warmupDryRun   bool
	warmupYes      bool

	// Testable package hooks for safe offline unit tests.
	warmupReadCredFn   = credstore.ReadToken
	warmupWriteCredFn  = credstore.WriteToken
	warmupValidateFn   = api.ValidateAccount
	warmupFetchUsageFn = api.FetchCLIUsage
	warmupPickModelFn  = api.PickLightestCLIModel
	warmupPromptFn     = api.RunCLIWarmupPrompt
	warmupSleepFn      = func(ctx context.Context, d time.Duration) error {
		t := time.NewTimer(d)
		defer t.Stop()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-t.C:
			return nil
		}
	}
)

func init() {
	warmupCmd.Flags().StringVar(&warmupAccounts, "accounts", "", "Comma-separated account emails or aliases to include (default: all eligible unstarted accounts)")
	warmupCmd.Flags().StringVar(&warmupGroup, "group", "gemini", "Model group to initialize weekly cycle for (gemini|claude|both)")
	warmupCmd.Flags().IntVar(&warmupDelay, "delay", 60, "Cooldown seconds to wait between prompted accounts (min 30)")
	warmupCmd.Flags().IntVar(&warmupMax, "max", 3, "Maximum accounts to process in a single run (1-50)")
	warmupCmd.Flags().BoolVar(&warmupDryRun, "dry-run", false, "Preview eligible accounts without changing credentials or sending prompts")
	warmupCmd.Flags().BoolVarP(&warmupYes, "yes", "y", false, "Skip confirmation prompt")
	_ = warmupCmd.RegisterFlagCompletionFunc("group", func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		return []string{"gemini", "claude", "both"}, cobra.ShellCompDirectiveNoFileComp
	})
	RootCmd.AddCommand(warmupCmd)

	probeCmd.Flags().StringVar(&probeModel, "model", "", "Optional model override for live suspension probe")
	RootCmd.AddCommand(probeCmd)
}

var probeModel string

var probeCmd = &cobra.Command{
	Use:               "probe <email|alias>",
	Short:             "Send a single lightweight prompt via agy CLI to detect prompt-level account suspension/block",
	Args:              cobra.ExactArgs(1),
	ValidArgsFunction: completeAccountsAndAliases,
	RunE:              runProbe,
}

func runProbe(cmd *cobra.Command, args []string) error {
	acc, err := findAccount(args[0])
	if err != nil {
		return err
	}
	if acc.IsPending() {
		return fmt.Errorf("account %s is not logged in yet", acc.Email)
	}
	if acc.IsInCooldown() {
		return fmt.Errorf("account %s is in rate-limit cooldown until %s", acc.Email, time.Unix(acc.CooldownUntil, 0).Local().Format(time.RFC3339))
	}
	baseCtx := cmd.Context()
	if baseCtx == nil {
		baseCtx = context.Background()
	}
	if devSt := deviceCheckFn(baseCtx); !devSt.Verified {
		return fmt.Errorf("device verification required before probe (%s) — run: anti verify-device", devSt.Reason)
	}
	ctx, stopSignals := signal.NotifyContext(baseCtx, os.Interrupt, syscall.SIGTERM)
	defer stopSignals()

	if _, _, err := warmupValidateFn(acc); err != nil {
		var apiErr *api.APIError
		if errors.As(err, &apiErr) && apiErr.IsAuthRevoked() {
			_ = db.UpdateAccountStatus(acc.Email, "reauth_required", err.Error())
		}
		return fmt.Errorf("token validation failed for %s: %w", acc.Email, err)
	}
	if acc.Token == nil {
		return fmt.Errorf("missing decrypted token for %s", acc.Email)
	}

	if lockDir, dErr := paths.EnsureAgentDir(); dErr == nil {
		if rel, ok, lErr := paths.AcquireFileLock(filepath.Join(lockDir, "credstore.lock"), true); lErr == nil && ok {
			defer rel()
		}
	}

	origCred, origCredErr := warmupReadCredFn()
	origCLIID := db.GetActiveForTarget(string(target.Agy))
	var origEmail string
	if origCLIID != "" {
		if all, lErr := db.ListAccounts(); lErr == nil {
			for i := range all {
				if all[i].ID == origCLIID {
					origEmail = all[i].Email
					break
				}
			}
		}
	}

	changedCred := false
	defer func() {
		if !changedCred {
			return
		}
		if origCredErr == nil && origCred != nil {
			_ = warmupWriteCredFn(origCred)
		}
		if origCLIID != "" {
			_ = db.SetActiveForTarget(string(target.Agy), origCLIID)
		}
		if origEmail != "" {
			_ = db.SetActive(origEmail)
		}
	}()

	if err := warmupWriteCredFn(acc.Token); err != nil {
		return fmt.Errorf("write CLI credentials for %s: %w", acc.Email, err)
	}
	changedCred = true

	model := strings.TrimSpace(probeModel)
	if model == "" {
		model = warmupPickModelFn(ctx, "gemini")
	}
	cmd.Printf("Probing %s via %s...\n", acc.Email, model)
	out, pErr := warmupPromptFn(ctx, model, "Reply with OK.")
	if pErr != nil {
		combined := strings.TrimSpace(out)
		if combined == "" {
			combined = pErr.Error()
		} else if !strings.Contains(combined, pErr.Error()) {
			combined = pErr.Error() + ": " + combined
		}
		st, reason, valURL := api.ClassifyCLIError(combined)
		switch st {
		case "cooldown":
			_ = db.SetAccountCooldown(acc.Email, time.Now().Add(10*time.Minute).Unix())
			return fmt.Errorf("rate limit on %s (10m cooldown set): %w", acc.Email, pErr)
		case "validation_required":
			_ = db.UpdateAccountStatusWithURL(acc.Email, "validation_required", reason, valURL)
			return fmt.Errorf("validation required on %s: %s", acc.Email, reason)
		case "blocked":
			if !strings.HasPrefix(reason, "[prompt]") {
				reason = "[prompt] " + reason
			}
			_ = db.UpdateAccountStatus(acc.Email, "blocked", reason)
			return fmt.Errorf("account suspended/blocked on %s: %s", acc.Email, reason)
		case "reauth_required":
			_ = db.UpdateAccountStatus(acc.Email, "reauth_required", reason)
			return fmt.Errorf("auth rejected on %s: %s", acc.Email, reason)
		default:
			return fmt.Errorf("probe prompt error on %s: %w (%s)", acc.Email, pErr, combined)
		}
	}

	_ = db.UpdateAccountStatus(acc.Email, "active", "")
	cmd.Printf("✓ %s: live prompt succeeded (account active & healthy)\n", acc.Email)
	return nil
}

var warmupCmd = &cobra.Command{
	Use:   "warmup",
	Short: "Paced opt-in initializer for unstarted weekly quota cycles (middle-high risk)",
	Long: "Explicitly initializes unstarted weekly quota timers one account at a time via official `agy` CLI.\n" +
		"Applies mandatory pacing (--delay >= 30s), account cap (--max), fail-fast 429 cooldown protection,\n" +
		"never touches Antigravity IDE, and restores your original active CLI account when finished.",
	Args: cobra.NoArgs,
	RunE: runWarmup,
}

func runWarmup(cmd *cobra.Command, args []string) error {
	groupVal := warmupGroup
	if v, err := cmd.Flags().GetString("group"); err == nil {
		groupVal = v
	}
	groupVal = strings.ToLower(strings.TrimSpace(groupVal))
	if groupVal == "" {
		groupVal = "gemini"
	}
	if groupVal != "gemini" && groupVal != "claude" && groupVal != "both" {
		return fmt.Errorf("--group must be gemini, claude, or both (got %q)", groupVal)
	}

	delayVal := warmupDelay
	if v, err := cmd.Flags().GetInt("delay"); err == nil {
		delayVal = v
	}
	if delayVal < 30 {
		return fmt.Errorf("--delay must be at least 30 seconds to avoid burst traffic (got %d)", delayVal)
	}

	maxVal := warmupMax
	if v, err := cmd.Flags().GetInt("max"); err == nil {
		maxVal = v
	}
	if maxVal < 1 || maxVal > 50 {
		return fmt.Errorf("--max must be between 1 and 50 (got %d)", maxVal)
	}

	dryRunVal := warmupDryRun
	if v, err := cmd.Flags().GetBool("dry-run"); err == nil {
		dryRunVal = v
	}
	yesVal := warmupYes
	if v, err := cmd.Flags().GetBool("yes"); err == nil {
		yesVal = v
	}
	acctFilterRaw := warmupAccounts
	if v, err := cmd.Flags().GetString("accounts"); err == nil {
		acctFilterRaw = v
	}

	allAccounts, err := db.ListAccounts()
	if err != nil {
		return err
	}

	var explicitFilter map[string]bool
	if strings.TrimSpace(acctFilterRaw) != "" {
		explicitFilter = map[string]bool{}
		for _, part := range strings.Split(acctFilterRaw, ",") {
			p := strings.TrimSpace(part)
			if p == "" {
				continue
			}
			resolvedAcc, fErr := findAccount(p)
			if fErr != nil {
				return fErr
			}
			explicitFilter[strings.ToLower(resolvedAcc.Email)] = true
		}
	}

	var eligible []*db.Account
	for i := range allAccounts {
		a := &allAccounts[i]
		if explicitFilter != nil && !explicitFilter[strings.ToLower(a.Email)] {
			continue
		}
		if a.IsPending() || a.IsInCooldown() || a.Status == "reauth_required" || a.Status == "blocked" || a.Status == "paid_disabled" || a.Status == "validation_required" {
			continue
		}
		if a.Quota != nil && len(a.Quota.UsageGroups) > 0 && api.GroupWeeklyStarted(a.Quota.UsageGroups, groupVal) {
			continue
		}
		eligible = append(eligible, a)
	}

	slices.SortFunc(eligible, func(a, b *db.Account) int {
		if c := accountTierRank(a.Tier) - accountTierRank(b.Tier); c != 0 {
			return c
		}
		return strings.Compare(a.Email, b.Email)
	})
	if len(eligible) > maxVal {
		eligible = eligible[:maxVal]
	}

	if len(eligible) == 0 {
		cmd.Println("No eligible accounts with unstarted weekly quota cycle.")
		return nil
	}

	cmd.Printf("Weekly cycle warmup (%s · delay %ds · max %d) targets (%d):\n", groupVal, delayVal, maxVal, len(eligible))
	for _, a := range eligible {
		tierTag := a.Tier
		if tierTag == "" {
			tierTag = "-"
		}
		cmd.Printf("  • %s [tier:%s]\n", a.Email, tierTag)
	}
	if dryRunVal {
		cmd.Println("\nDry run complete; no credentials changed and no prompts sent.")
		return nil
	}

	if !yesVal && !confirmPrompt(cmd.InOrStdin(), fmt.Sprintf("Send single lightweight warmup prompt to %d account(s) with %ds pacing? [y/N]: ", len(eligible), delayVal)) {
		cmd.Println("Cancelled.")
		return nil
	}

	baseCtx := cmd.Context()
	if baseCtx == nil {
		baseCtx = context.Background()
	}
	if devSt := deviceCheckFn(baseCtx); !devSt.Verified {
		return fmt.Errorf("device verification required before warmup (%s) — run: anti verify-device", devSt.Reason)
	}
	ctx, stopSignals := signal.NotifyContext(baseCtx, os.Interrupt, syscall.SIGTERM)
	defer stopSignals()

	if lockDir, dErr := paths.EnsureAgentDir(); dErr == nil {
		if rel, ok, lErr := paths.AcquireFileLock(filepath.Join(lockDir, "credstore.lock"), true); lErr == nil && ok {
			defer rel()
		}
	}

	origCred, origCredErr := warmupReadCredFn()
	origCLIID := db.GetActiveForTarget(string(target.Agy))
	var origEmail string
	if origCLIID != "" {
		for i := range allAccounts {
			if allAccounts[i].ID == origCLIID {
				origEmail = allAccounts[i].Email
				break
			}
		}
	}

	changedCred := false
	defer func() {
		if !changedCred {
			return
		}
		if origCredErr == nil && origCred != nil {
			if err := warmupWriteCredFn(origCred); err != nil {
				cmd.Printf("Warning: failed to restore original CLI credentials: %v\n", err)
			}
		}
		if origCLIID != "" {
			_ = db.SetActiveForTarget(string(target.Agy), origCLIID)
		}
		if origEmail != "" {
			_ = db.SetActive(origEmail)
		}
		if origEmail != "" {
			cmd.Printf("Restored active CLI account: %s\n", origEmail)
		}
	}()

	startedCount, skippedCount := 0, 0
	for i, acc := range eligible {
		if ctx.Err() != nil {
			cmd.Println("Warmup cancelled; stopping cleanly.")
			return ctx.Err()
		}

		cmd.Printf("\n[%d/%d] Checking %s...\n", i+1, len(eligible), acc.Email)
		if _, _, err := warmupValidateFn(acc); err != nil {
			var apiErr *api.APIError
			if errors.As(err, &apiErr) && apiErr.IsAuthRevoked() {
				_ = db.UpdateAccountStatus(acc.Email, "reauth_required", err.Error())
			}
			return fmt.Errorf("fail-fast on %s token validation: %w", acc.Email, err)
		}
		if acc.Token == nil {
			return fmt.Errorf("missing decrypted token for %s", acc.Email)
		}

		if err := warmupWriteCredFn(acc.Token); err != nil {
			return fmt.Errorf("write CLI credentials for %s: %w", acc.Email, err)
		}
		changedCred = true

		// Check live `agy usage --json` first — skip prompt if weekly timer already started!
		if groups, uErr := warmupFetchUsageFn(ctx); uErr == nil && len(groups) > 0 {
			_ = api.SaveAccountUsageGroups(acc, groups)
			if api.GroupWeeklyStarted(groups, groupVal) {
				cmd.Printf("  ✓ Weekly timer already active for %s; skipped prompt.\n", acc.Email)
				skippedCount++
				if i < len(eligible)-1 {
					_ = warmupSleepFn(ctx, 2*time.Second)
				}
				continue
			}
		}

		subGroups := []string{groupVal}
		if groupVal == "both" {
			var curGroups []db.QuotaGroup
			if acc.Quota != nil {
				curGroups = acc.Quota.UsageGroups
			}
			subGroups = nil
			if !api.GroupWeeklyStarted(curGroups, "gemini") {
				subGroups = append(subGroups, "gemini")
			}
			if !api.GroupWeeklyStarted(curGroups, "claude") {
				subGroups = append(subGroups, "claude")
			}
		}

		prompted := false
		for j, sub := range subGroups {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if j > 0 {
				if err := warmupSleepFn(ctx, 3*time.Second); err != nil {
					return err
				}
			}
			model := warmupPickModelFn(ctx, sub)
			cmd.Printf("  → Starting %s weekly timer via %s...\n", sub, model)
			out, pErr := warmupPromptFn(ctx, model, "Reply with OK.")
			prompted = true
			if pErr != nil {
				combined := strings.TrimSpace(out)
				if combined == "" {
					combined = pErr.Error()
				} else if !strings.Contains(combined, pErr.Error()) {
					combined = pErr.Error() + ": " + combined
				}
				st, reason, valURL := api.ClassifyCLIError(combined)
				switch st {
				case "cooldown":
					_ = db.SetAccountCooldown(acc.Email, time.Now().Add(10*time.Minute).Unix())
					return fmt.Errorf("fail-fast rate limit on %s (cooldown 10m set): %w", acc.Email, pErr)
				case "validation_required":
					_ = db.UpdateAccountStatusWithURL(acc.Email, "validation_required", reason, valURL)
					return fmt.Errorf("fail-fast validation required on %s: %w", acc.Email, pErr)
				case "blocked":
					if !strings.HasPrefix(reason, "[prompt]") {
						reason = "[prompt] " + reason
					}
					_ = db.UpdateAccountStatus(acc.Email, "blocked", reason)
					return fmt.Errorf("fail-fast account suspended/blocked on %s (%s): %w", acc.Email, reason, pErr)
				case "reauth_required":
					_ = db.UpdateAccountStatus(acc.Email, "reauth_required", reason)
					return fmt.Errorf("fail-fast auth rejection on %s: %w", acc.Email, pErr)
				default:
					return fmt.Errorf("fail-fast prompt error on %s: %w", acc.Email, pErr)
				}
			}
		}

		if prompted {
			if acc.Status == "blocked" || acc.Status == "validation_required" || acc.Status == "reauth_required" {
				_ = db.UpdateAccountStatus(acc.Email, "active", "")
			}
			startedCount++
			if groups, uErr := warmupFetchUsageFn(ctx); uErr == nil && len(groups) > 0 {
				_ = api.SaveAccountUsageGroups(acc, groups)
				cmd.Printf("  ✓ Weekly timer initialized and synced for %s.\n", acc.Email)
			} else {
				cmd.Printf("  ✓ Warmup prompt sent for %s.\n", acc.Email)
			}
		}

		if i < len(eligible)-1 && prompted {
			cmd.Printf("  ⏳ Waiting %ds before next account...\n", delayVal)
			if err := warmupSleepFn(ctx, time.Duration(delayVal)*time.Second); err != nil {
				return err
			}
		}
	}

	cmd.Printf("\nWarmup finished: %d started, %d already active.\n", startedCount, skippedCount)
	return nil
}
