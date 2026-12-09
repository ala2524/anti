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
	out, err := cmd.Output()
	if err != nil {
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

	q := targetAcc.Quota
	if q == nil {
		q = &db.Quota{Models: map[string]db.ModelQuota{}}
	} else if q.Models == nil {
		q.Models = map[string]db.ModelQuota{}
	}
	q.UsageGroups = groups
	q.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	return db.UpdateQuotaJSON(targetAcc.Email, q)
}
