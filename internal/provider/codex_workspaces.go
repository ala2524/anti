package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/ala2524/anti/internal/db"
)

var codexAccountsCheckURLFn = func() string {
	return "https://chatgpt.com/backend-api/accounts/check/v4-2023-04-27"
}

var (
	codexWorkspaceQuotaSpacing  = 700 * time.Millisecond
	codexWorkspaceQuotaJitter   = 700 * time.Millisecond
	codexWorkspaceQuotaCacheTTL = 2 * time.Minute
)

type accountsCheckResponse struct {
	Accounts map[string]struct {
		Account struct {
			AccountID     string `json:"account_id"`
			Name          string `json:"name"`
			Structure     string `json:"structure"`
			PlanType      string `json:"plan_type"`
			IsDeactivated bool   `json:"is_deactivated"`
			IsDefault     bool   `json:"is_default"`
		} `json:"account"`
		Entitlement struct {
			SubscriptionPlan string `json:"subscription_plan"`
		} `json:"entitlement"`
	} `json:"accounts"`
	AccountOrdering []string `json:"account_ordering"`
}

// DiscoverCodexWorkspaces discovers all active workspaces for a single Codex OAuth session
// using JWT claims + chatgpt.com/backend-api/accounts/check without triggering any extra OAuth login.
// Newly discovered active workspaces default to Enabled=true; existing toggles/quotas are preserved.
func DiscoverCodexWorkspaces(ctx context.Context, conn *db.ProviderConnection, client *http.Client) ([]db.WorkspaceInfo, error) {
	if conn == nil {
		return nil, fmt.Errorf("nil provider connection")
	}
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	auth, err := EnsureFreshCodexAuth(ctx, conn, client)
	if err != nil {
		return nil, err
	}
	conn.Auth = auth

	jwtClaims := ExtractCodexClaims(auth.IDToken, auth.AccessToken)
	var discovered []db.WorkspaceInfo

	if strings.TrimSpace(auth.AccessToken) != "" {
		reqCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()

		req, reqErr := http.NewRequestWithContext(reqCtx, http.MethodGet, codexAccountsCheckURLFn(), nil)
		if reqErr == nil {
			req.Header.Set("Authorization", "Bearer "+auth.AccessToken)
			req.Header.Set("Accept", "application/json")
			req.Header.Set("originator", "codex_cli_rs")
			req.Header.Set("User-Agent", "codex_cli_rs/"+codexCLIVersion)

			if resp, doErr := client.Do(req); doErr == nil {
				body, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
				_ = resp.Body.Close()
				if resp.StatusCode >= 200 && resp.StatusCode < 300 {
					discovered = parseAccountsCheckWorkspaces(body)
				} else if resp.StatusCode == http.StatusUnauthorized {
					_ = db.SetConnectionStatus(conn.ID, "reauth_required", "Codex workspace discovery unauthorized (401)")
				} else if resp.StatusCode == http.StatusTooManyRequests {
					wait := parseCodexRetryAfter(resp.Header)
					if wait <= 0 {
						wait = 5 * time.Minute
					}
					_ = db.SetConnectionCooldown(conn.ID, time.Now().Add(wait).Unix(), "429 workspace discovery rate limit")
				}
			}
		}
	}

	merged := db.MergeWorkspaces(conn.Workspaces, append(jwtClaims.Workspaces, discovered...))
	if len(merged) == 0 && strings.TrimSpace(conn.WorkspaceID) != "" {
		merged = []db.WorkspaceInfo{{
			ID:        conn.WorkspaceID,
			Name:      firstNonEmptyStr(conn.WorkspaceName, "Default Workspace"),
			PlanType:  conn.PlanType,
			IsDefault: true,
			Enabled:   true,
		}}
	}

	activeID := conn.WorkspaceID
	activeName := conn.WorkspaceName
	if activeID == "" && len(merged) > 0 {
		activeID = merged[0].ID
		activeName = merged[0].Name
		for _, ws := range merged {
			if ws.IsDefault {
				activeID = ws.ID
				activeName = ws.Name
				break
			}
		}
	}

	if err := db.UpdateConnectionWorkspaces(conn.ID, merged, activeID, activeName); err != nil {
		return nil, err
	}
	conn.Workspaces = merged
	conn.WorkspaceID = activeID
	conn.WorkspaceName = activeName
	return merged, nil
}

func parseAccountsCheckWorkspaces(body []byte) []db.WorkspaceInfo {
	var parsed accountsCheckResponse
	if json.Unmarshal(body, &parsed) != nil || len(parsed.Accounts) == 0 {
		return nil
	}

	orderIndex := map[string]int{}
	for idx, id := range parsed.AccountOrdering {
		orderIndex[id] = idx
	}

	var out []db.WorkspaceInfo
	for keyID, entry := range parsed.Accounts {
		if entry.Account.IsDeactivated {
			continue
		}
		accID := strings.TrimSpace(entry.Account.AccountID)
		if accID == "" {
			accID = strings.TrimSpace(keyID)
		}
		if accID == "" || strings.EqualFold(accID, "default") {
			continue
		}
		plan := strings.ToLower(strings.TrimSpace(entry.Account.PlanType))
		if plan == "" {
			plan = strings.ToLower(strings.TrimSpace(entry.Entitlement.SubscriptionPlan))
		}
		structure := strings.ToLower(strings.TrimSpace(entry.Account.Structure))
		name := strings.TrimSpace(entry.Account.Name)
		if name == "" {
			if structure == "personal" {
				name = "Personal"
			} else {
				name = "Workspace (" + accID + ")"
			}
		}
		out = append(out, db.WorkspaceInfo{
			ID:        accID,
			Name:      name,
			PlanType:  plan,
			Structure: structure,
			IsDefault: entry.Account.IsDefault,
			Enabled:   true,
		})
	}

	sort.SliceStable(out, func(i, j int) bool {
		oi, okI := orderIndex[out[i].ID]
		oj, okJ := orderIndex[out[j].ID]
		if okI && okJ && oi != oj {
			return oi < oj
		}
		if out[i].IsDefault != out[j].IsDefault {
			return out[i].IsDefault
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// RefreshCodexWorkspacesQuotas fetches live 5h/weekly quotas for every enabled workspace on the connection
// using the single shared OAuth access token and distinct ChatGPT-Account-ID headers.
func RefreshCodexWorkspacesQuotas(ctx context.Context, conn *db.ProviderConnection, client *http.Client) (*db.ProviderConnection, error) {
	if conn == nil {
		return nil, fmt.Errorf("nil provider connection")
	}
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	auth, err := EnsureFreshCodexAuth(ctx, conn, client)
	if err != nil {
		return nil, err
	}
	conn.Auth = auth

	var targets []db.WorkspaceInfo
	now := time.Now()
	for _, ws := range conn.Workspaces {
		if !ws.Enabled || ws.Hidden || ws.IsInCooldown() {
			continue
		}
		if isWorkspaceQuotaFresh(ws.Quota, now, codexWorkspaceQuotaCacheTTL) {
			continue
		}
		targets = append(targets, ws)
	}
	if len(targets) == 0 && len(conn.Workspaces) == 0 && strings.TrimSpace(conn.WorkspaceID) != "" {
		targets = append(targets, db.WorkspaceInfo{ID: conn.WorkspaceID, Enabled: true})
	}
	if len(targets) == 0 {
		if len(conn.Workspaces) > 0 {
			// All enabled non-hidden workspaces already have fresh cached quotas or are in cooldown.
			return db.GetProviderConnection(conn.ID)
		}
		q, plan, fErr := FetchCodexUsage(ctx, conn, client)
		if fErr != nil {
			return nil, fErr
		}
		_ = db.UpdateConnectionQuota(conn.ID, q, plan)
		return db.GetProviderConnection(conn.ID)
	}

	var firstErr error
	for idx, ws := range targets {
		if idx > 0 && codexWorkspaceQuotaSpacing > 0 {
			wait := codexWorkspaceQuotaSpacing
			if codexWorkspaceQuotaJitter > 0 {
				wait += time.Duration(rand.Int63n(int64(codexWorkspaceQuotaJitter)))
			}
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(wait):
			}
		}
		probe := *conn
		probe.WorkspaceID = ws.ID
		q, plan, fErr := FetchCodexUsage(ctx, &probe, client)
		if fErr != nil {
			if firstErr == nil {
				firstErr = fErr
			}
			var upErr *UpstreamError
			if errors.As(fErr, &upErr) {
				if upErr.AuthRevoked {
					_ = db.SetConnectionStatus(conn.ID, "reauth_required", upErr.Message)
					break
				}
				if upErr.StatusCode == http.StatusTooManyRequests {
					_ = db.SetWorkspaceCooldown(conn.ID, ws.ID, time.Now().Add(upErr.CooldownDuration()).Unix(), upErr.Message)
					break
				}
			}
			continue
		}
		_ = db.UpdateWorkspaceQuota(conn.ID, ws.ID, q, plan)
	}

	updated, getErr := db.GetProviderConnection(conn.ID)
	if getErr != nil {
		return nil, getErr
	}
	if updated.Quota == nil && firstErr != nil {
		return updated, firstErr
	}
	return updated, nil
}

func isWorkspaceQuotaFresh(q *db.Quota, now time.Time, ttl time.Duration) bool {
	if q == nil || ttl <= 0 || strings.TrimSpace(q.UpdatedAt) == "" {
		return false
	}
	parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(q.UpdatedAt))
	if err != nil {
		return false
	}
	return now.Sub(parsed) < ttl
}
