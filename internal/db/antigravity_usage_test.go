package db

import (
	"testing"
	"time"
)

func TestAntigravityUsageSnapshotsAndActivityLogs(t *testing.T) {
	setupGatewayTestDB(t)

	now := time.Now().Unix()
	if err := RecordAccountQuotaSnapshot(&AccountUsageSnapshot{
		Timestamp:   now - 3600,
		Email:       "user@example.com",
		Tier:        "pro",
		GemProPct:   80,
		GemFlashPct: 90,
		ClaudePct:   70,
		FiveHourPct: 75,
		WeeklyPct:   85,
		Source:      "live",
	}); err != nil {
		t.Fatalf("RecordAccountQuotaSnapshot 1: %v", err)
	}
	// Duplicate within 2 minutes should be throttled (ignored)
	if err := RecordAccountQuotaSnapshot(&AccountUsageSnapshot{
		Timestamp:   now - 3550,
		Email:       "user@example.com",
		Tier:        "pro",
		GemProPct:   80,
		GemFlashPct: 90,
		ClaudePct:   70,
		FiveHourPct: 75,
		WeeklyPct:   85,
		Source:      "live",
	}); err != nil {
		t.Fatalf("RecordAccountQuotaSnapshot dup: %v", err)
	}
	if err := RecordAccountQuotaSnapshot(&AccountUsageSnapshot{
		Timestamp:   now,
		Email:       "user@example.com",
		Tier:        "pro",
		GemProPct:   60,
		GemFlashPct: 80,
		ClaudePct:   50,
		FiveHourPct: 55,
		WeeklyPct:   80,
		Source:      "live",
	}); err != nil {
		t.Fatalf("RecordAccountQuotaSnapshot 2: %v", err)
	}

	_ = RecordAccountActivity("user@example.com", "switch", "all", "ok", "Switched active account")
	_ = RecordAccountActivity("user@example.com", "refresh", "all", "ok", "Live quota sync")

	sum, logs, err := QueryAntigravityUsage(now-7200, "user@example.com")
	if err != nil {
		t.Fatalf("QueryAntigravityUsage: %v", err)
	}
	if sum.SnapshotCount != 2 {
		t.Fatalf("expected 2 deduplicated snapshots, got %d", sum.SnapshotCount)
	}
	if sum.SwitchCount != 1 || sum.RefreshCount != 1 {
		t.Fatalf("unexpected activity counts: %#v", sum)
	}
	if len(sum.TimeSeries) == 0 || sum.TimeSeries[len(sum.TimeSeries)-1].ClaudeUsedPct != 50 {
		t.Fatalf("unexpected time series: %#v", sum.TimeSeries)
	}
	if len(logs) != 2 {
		t.Fatalf("expected 2 activity logs, got %d", len(logs))
	}
}
