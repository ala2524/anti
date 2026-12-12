package main

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ala2524/anti/internal/db"
)

func (a *App) handleAntigravityUsage(w http.ResponseWriter, r *http.Request) {
	if err := a.syncGatewayDataPaths(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	hours := 24
	if hStr := r.URL.Query().Get("hours"); hStr != "" {
		if h, err := strconv.Atoi(hStr); err == nil && h > 0 && h <= 24*30 {
			hours = h
		}
	}
	email := strings.TrimSpace(r.URL.Query().Get("email"))
	since := time.Now().Add(-time.Duration(hours) * time.Hour).Unix()

	sum, logs, err := db.QueryAntigravityUsage(since, email)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"summary": sum,
		"logs":    logs,
	})
}

func (a *App) recordAntigravitySnapshots(accounts []AccountSummary, source string) {
	if len(accounts) == 0 {
		return
	}
	if err := a.syncGatewayDataPaths(); err != nil {
		return
	}
	now := time.Now().Unix()
	ptrVal := func(p *int) int {
		if p == nil {
			return -1
		}
		return *p
	}
	for _, acc := range accounts {
		if strings.TrimSpace(acc.Email) == "" {
			continue
		}
		gp := ptrVal(acc.GemProPct)
		gf := ptrVal(acc.GemFlashPct)
		cl := ptrVal(acc.ClaudePct)
		fh := ptrVal(acc.FiveHourRemainingPct)
		wk := ptrVal(acc.WeeklyRemainingPct)
		if gp < 0 && gf < 0 && cl < 0 && fh < 0 && wk < 0 {
			continue
		}
		_ = db.RecordAccountQuotaSnapshot(&db.AccountUsageSnapshot{
			Timestamp:   now,
			Email:       acc.Email,
			Tier:        acc.Tier,
			GemProPct:   gp,
			GemFlashPct: gf,
			ClaudePct:   cl,
			FiveHourPct: fh,
			WeeklyPct:   wk,
			Source:      source,
		})
	}
}

func (a *App) recordAntigravityCommandActivity(commandLine string, exitCode int) {
	fields := strings.Fields(strings.TrimSpace(commandLine))
	if len(fields) < 2 {
		return
	}
	// Strip leading `anti` binary name
	cmdIdx := 0
	if strings.EqualFold(fields[0], "anti") || strings.EqualFold(fields[0], "anti.exe") {
		cmdIdx = 1
	}
	if cmdIdx >= len(fields) {
		return
	}
	action := strings.ToLower(fields[cmdIdx])
	switch action {
	case "switch", "refresh", "refresh-all", "validate", "warmup", "probe", "login", "verify-account", "verify-device", "remove", "block", "unblock":
	default:
		return
	}

	email := ""
	target := ""
	for i := cmdIdx + 1; i < len(fields); i++ {
		tok := fields[i]
		if tok == "--target" && i+1 < len(fields) {
			target = fields[i+1]
			i++
			continue
		}
		if strings.HasPrefix(tok, "--target=") {
			target = strings.TrimPrefix(tok, "--target=")
			continue
		}
		if strings.HasPrefix(tok, "-") {
			continue
		}
		if email == "" && strings.Contains(tok, "@") {
			email = tok
		}
	}

	status := "ok"
	if exitCode != 0 {
		status = "error"
	}
	if err := a.syncGatewayDataPaths(); err != nil {
		return
	}
	_ = db.RecordAccountActivity(email, action, target, status, commandLine)
}
