package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/ala2524/anti/internal/db"
)

type agyUsagePayload struct {
	Status  string `json:"status"`
	Command *struct {
		Name string `json:"name"`
		Data *struct {
			Description string `json:"description"`
			Groups      []struct {
				Name        string `json:"name"`
				Description string `json:"description"`
				Buckets     []struct {
					ID                string  `json:"id"`
					Name              string  `json:"name"`
					Description       string  `json:"description"`
					Window            string  `json:"window"`
					RemainingFraction float64 `json:"remaining_fraction"`
					ResetTime         string  `json:"reset_time"`
				} `json:"buckets"`
			} `json:"groups"`
		} `json:"data"`
	} `json:"command"`
}

// ParseCLIUsageJSON parses the JSON output emitted by `agy usage --json`.
func ParseCLIUsageJSON(raw []byte) ([]db.QuotaGroup, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, fmt.Errorf("empty agy usage output")
	}
	var payload agyUsagePayload
	if err := json.Unmarshal(trimmed, &payload); err != nil {
		return nil, fmt.Errorf("parse agy usage json: %w", err)
	}
	if payload.Command == nil || payload.Command.Data == nil {
		return nil, fmt.Errorf("agy usage json missing command.data")
	}
	groups := make([]db.QuotaGroup, 0, len(payload.Command.Data.Groups))
	for _, g := range payload.Command.Data.Groups {
		buckets := make([]db.QuotaBucket, 0, len(g.Buckets))
		for _, b := range g.Buckets {
			rem := fractionToPercentage(b.RemainingFraction)
			rst := strings.TrimSpace(b.ResetTime)
			if strings.HasPrefix(rst, "1970-01-01T00:00:00") {
				rst = ""
			}
			buckets = append(buckets, db.QuotaBucket{
				ID:                strings.TrimSpace(b.ID),
				Name:              strings.TrimSpace(b.Name),
				Description:       strings.TrimSpace(b.Description),
				Window:            strings.TrimSpace(b.Window),
				RemainingFraction: b.RemainingFraction,
				RemainingPct:      rem,
				UsedPct:           100 - rem,
				ResetTime:         rst,
			})
		}
		groups = append(groups, db.QuotaGroup{
			Name:        strings.TrimSpace(g.Name),
			Description: strings.TrimSpace(g.Description),
			Buckets:     buckets,
		})
	}
	return groups, nil
}

func findAgyBinary() string {
	if p, err := exec.LookPath("agy"); err == nil && p != "" {
		return p
	}
	home, _ := os.UserHomeDir()
	var candidates []string
	switch runtime.GOOS {
	case "windows":
		if local := strings.TrimSpace(os.Getenv("LOCALAPPDATA")); local != "" {
			candidates = append(candidates,
				filepath.Join(local, "agy", "bin", "agy.exe"),
				filepath.Join(local, "Programs", "agy", "agy.exe"),
			)
		}
		if home != "" {
			candidates = append(candidates,
				filepath.Join(home, "AppData", "Local", "agy", "bin", "agy.exe"),
				filepath.Join(home, ".local", "bin", "agy.exe"),
			)
		}
	default:
		if home != "" {
			candidates = append(candidates,
				filepath.Join(home, ".local", "bin", "agy"),
				filepath.Join(home, "bin", "agy"),
			)
		}
		candidates = append(candidates, "/usr/local/bin/agy", "/opt/homebrew/bin/agy")
	}
	for _, c := range candidates {
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			return c
		}
	}
	return ""
}

// FetchCLIUsage executes `agy usage --json` to read live 5-hour and weekly quota limits.
func FetchCLIUsage(ctx context.Context) ([]db.QuotaGroup, error) {
	agyPath := findAgyBinary()
	if agyPath == "" {
		return nil, fmt.Errorf("agy executable not found")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	runCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	cmd := exec.CommandContext(runCtx, agyPath, "usage", "--json")
	configureHiddenCmd(cmd)
	var stderrBuf bytes.Buffer
	cmd.Stderr = &stderrBuf
	out, err := cmd.Output()
	if err != nil {
		errDetail := strings.TrimSpace(stderrBuf.String())
		if errDetail != "" {
			return nil, fmt.Errorf("run agy usage --json: %w (%s)", err, errDetail)
		}
		return nil, fmt.Errorf("run agy usage --json: %w", err)
	}
	return ParseCLIUsageJSON(out)
}

// SyncActiveCLIUsage fetches live 5h/weekly limits from `agy usage --json`
// and updates the currently active CLI (`agy`) account in the database.
func SyncActiveCLIUsage(ctx context.Context) error {
	accounts, err := db.ListAccounts()
	if err != nil || len(accounts) == 0 {
		return err
	}
	activeCLI := db.GetActiveForTarget("agy")
	var targetAcc *db.Account
	for i := range accounts {
		if activeCLI != "" && accounts[i].ID == activeCLI {
			targetAcc = &accounts[i]
			break
		}
	}
	if targetAcc == nil {
		for i := range accounts {
			if accounts[i].IsActive {
				targetAcc = &accounts[i]
				break
			}
		}
	}
	if targetAcc == nil {
		return nil
	}

	groups, err := FetchCLIUsage(ctx)
	if err != nil {
		return err
	}
	return SaveAccountUsageGroups(targetAcc, groups)
}

// SaveAccountUsageGroups updates an account's stored UsageGroups + UpdatedAt and persists to DB.
func SaveAccountUsageGroups(acc *db.Account, groups []db.QuotaGroup) error {
	if acc == nil {
		return fmt.Errorf("account is nil")
	}
	q := acc.Quota
	if q == nil {
		q = &db.Quota{Models: map[string]db.ModelQuota{}}
	} else if q.Models == nil {
		q.Models = map[string]db.ModelQuota{}
	}
	q.UsageGroups = groups
	q.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	acc.Quota = q
	return db.UpdateQuotaJSON(acc.Email, q)
}

// GroupWeeklyStarted reports whether the target group ("gemini"|"claude"|"both") already has an active future weekly reset_time.
func GroupWeeklyStarted(groups []db.QuotaGroup, group string) bool {
	return GroupWeeklyStartedAt(groups, group, time.Now())
}

// GroupWeeklyStartedAt checks active weekly reset times relative to refTime.
func GroupWeeklyStartedAt(groups []db.QuotaGroup, group string, refTime time.Time) bool {
	if len(groups) == 0 {
		return false
	}
	var gemStarted, claudeStarted bool
	for _, g := range groups {
		gLow := strings.ToLower(g.Name)
		isGem := strings.Contains(gLow, "gemini")
		isClaude := strings.Contains(gLow, "claude") || strings.Contains(gLow, "gpt")
		hasWeekly := false
		for _, b := range g.Buckets {
			if strings.ToLower(b.Window) != "weekly" || strings.TrimSpace(b.ResetTime) == "" {
				continue
			}
			if t, err := time.Parse(time.RFC3339, b.ResetTime); err == nil && t.After(refTime) {
				hasWeekly = true
				break
			}
		}
		if hasWeekly {
			if isGem {
				gemStarted = true
			}
			if isClaude {
				claudeStarted = true
			}
		}
	}
	switch strings.ToLower(strings.TrimSpace(group)) {
	case "claude":
		return claudeStarted
	case "both", "all":
		return gemStarted && claudeStarted
	case "gemini", "":
		return gemStarted
	default:
		return gemStarted
	}
}

// PickLightestCLIModel queries `agy models` and selects the lightest low-tier model for warmup.
func PickLightestCLIModel(ctx context.Context, group string) string {
	g := strings.ToLower(strings.TrimSpace(group))
	fallback := "gemini-4-carbon-low"
	if g == "claude" {
		fallback = "claude-sonnet-5-5-low"
	}

	agyPath := findAgyBinary()
	if agyPath == "" {
		return fallback
	}
	if ctx == nil {
		ctx = context.Background()
	}
	runCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	cmd := exec.CommandContext(runCtx, agyPath, "models")
	configureHiddenCmd(cmd)
	out, err := cmd.Output()
	if err != nil {
		return fallback
	}

	var candidates []string
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		id := strings.TrimSpace(fields[0])
		low := strings.ToLower(id)
		if g == "claude" {
			if strings.Contains(low, "claude") {
				candidates = append(candidates, id)
			}
		} else {
			if strings.Contains(low, "gemini") && !strings.Contains(low, "orchestrator") {
				candidates = append(candidates, id)
			}
		}
	}
	if len(candidates) == 0 {
		return fallback
	}

	// Priority: flash/carbon + low -> any low -> first match
	for _, c := range candidates {
		low := strings.ToLower(c)
		if g == "claude" && strings.Contains(low, "sonnet") && strings.Contains(low, "low") {
			return c
		}
		if g != "claude" && (strings.Contains(low, "carbon") || strings.Contains(low, "flash")) && strings.Contains(low, "low") {
			return c
		}
	}
	for _, c := range candidates {
		if strings.Contains(strings.ToLower(c), "low") {
			return c
		}
	}
	return candidates[0]
}

// RunCLIWarmupPrompt runs a single lightweight non-interactive `agy --print` prompt to initialize weekly quota tracking.
func RunCLIWarmupPrompt(ctx context.Context, model, prompt string) (string, error) {
	agyPath := findAgyBinary()
	if agyPath == "" {
		return "", fmt.Errorf("agy executable not found")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	runCtx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()

	args := []string{"--print", "--disable-slash-commands", "--print-timeout", "30s"}
	if m := strings.TrimSpace(model); m != "" {
		args = append(args, "--model", m)
	}
	if strings.TrimSpace(prompt) == "" {
		prompt = "Reply with OK."
	}
	args = append(args, "--prompt", prompt)

	cmd := exec.CommandContext(runCtx, agyPath, args...)
	configureHiddenCmd(cmd)
	out, err := cmd.CombinedOutput()
	return string(out), err
}
