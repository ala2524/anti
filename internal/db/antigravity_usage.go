package db

import (
	"strings"
	"time"
)

// AccountUsageSnapshot stores a point-in-time Antigravity account quota observation.
type AccountUsageSnapshot struct {
	ID          int64  `json:"id"`
	Timestamp   int64  `json:"timestamp"`
	Email       string `json:"email"`
	Tier        string `json:"tier,omitempty"`
	GemProPct   int    `json:"gem_pro_pct"`
	GemFlashPct int    `json:"gem_flash_pct"`
	ClaudePct   int    `json:"claude_pct"`
	FiveHourPct int    `json:"five_hour_pct"`
	WeeklyPct   int    `json:"weekly_pct"`
	Source      string `json:"source,omitempty"`
}

// AccountActivityLog records an Antigravity control-plane event (switch, refresh, warmup, login, verify).
type AccountActivityLog struct {
	ID        int64  `json:"id"`
	Timestamp int64  `json:"timestamp"`
	Email     string `json:"email,omitempty"`
	Action    string `json:"action"`
	Target    string `json:"target,omitempty"`
	Status    string `json:"status"`
	Detail    string `json:"detail,omitempty"`
}

// AntigravityTimeBucket aggregates average remaining & used percentages across a time bucket.
type AntigravityTimeBucket struct {
	BucketUnix       int64 `json:"bucket_unix"`
	Samples          int   `json:"samples"`
	GemProRemPct     int   `json:"gem_pro_rem_pct"`
	GemFlashRemPct   int   `json:"gem_flash_rem_pct"`
	ClaudeRemPct     int   `json:"claude_rem_pct"`
	FiveHourRemPct   int   `json:"five_hour_rem_pct"`
	GemProUsedPct    int   `json:"gem_pro_used_pct"`
	GemFlashUsedPct  int   `json:"gem_flash_used_pct"`
	ClaudeUsedPct    int   `json:"claude_used_pct"`
	FiveHourUsedPct  int   `json:"five_hour_used_pct"`
}

// AntigravityUsageSummary holds aggregated activity and time-series data for Antigravity accounts.
type AntigravityUsageSummary struct {
	SinceUnix     int64                   `json:"since_unix"`
	SwitchCount   int                     `json:"switch_count"`
	RefreshCount  int                     `json:"refresh_count"`
	WarmupCount   int                     `json:"warmup_count"`
	SnapshotCount int                     `json:"snapshot_count"`
	TimeSeries    []AntigravityTimeBucket `json:"time_series,omitempty"`
}

// RecordAccountQuotaSnapshot records a quota snapshot for an Antigravity account,
// skipping duplicate identical readings for the same email within 2 minutes.
func RecordAccountQuotaSnapshot(s *AccountUsageSnapshot) error {
	if s == nil || strings.TrimSpace(s.Email) == "" {
		return nil
	}
	if s.GemProPct < 0 && s.GemFlashPct < 0 && s.ClaudePct < 0 && s.FiveHourPct < 0 && s.WeeklyPct < 0 {
		return nil
	}
	conn, _, err := openDB()
	if err != nil {
		return err
	}
	defer conn.Close()

	now := s.Timestamp
	if now == 0 {
		now = time.Now().Unix()
	}
	email := strings.ToLower(strings.TrimSpace(s.Email))

	var lastTS int64
	var lGP, lGF, lCL, l5H, lWK int
	if err := conn.QueryRow(`
		SELECT timestamp, gem_pro_pct, gem_flash_pct, claude_pct, five_hour_pct, weekly_pct
		FROM account_usage_snapshots
		WHERE lower(email) = ?
		ORDER BY timestamp DESC, id DESC LIMIT 1
	`, email).Scan(&lastTS, &lGP, &lGF, &lCL, &l5H, &lWK); err == nil {
		if now-lastTS < 120 &&
			lGP == s.GemProPct && lGF == s.GemFlashPct && lCL == s.ClaudePct &&
			l5H == s.FiveHourPct && lWK == s.WeeklyPct {
			return nil
		}
	}

	_, err = conn.Exec(`
		INSERT INTO account_usage_snapshots (
			timestamp, email, tier, gem_pro_pct, gem_flash_pct, claude_pct, five_hour_pct, weekly_pct, source
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, now, email, strings.TrimSpace(s.Tier), s.GemProPct, s.GemFlashPct, s.ClaudePct, s.FiveHourPct, s.WeeklyPct, strings.TrimSpace(s.Source))
	return err
}

// RecordAccountActivity logs an Antigravity account operation (switch, refresh, warmup, login, verify).
func RecordAccountActivity(email, action, target, status, detail string) error {
	act := strings.TrimSpace(action)
	if act == "" {
		return nil
	}
	if strings.TrimSpace(status) == "" {
		status = "ok"
	}
	conn, _, err := openDB()
	if err != nil {
		return err
	}
	defer conn.Close()

	_, err = conn.Exec(`
		INSERT INTO account_activity_logs (timestamp, email, action, target, status, detail)
		VALUES (?, ?, ?, ?, ?, ?)
	`, time.Now().Unix(), strings.TrimSpace(email), act, strings.TrimSpace(target), strings.TrimSpace(status), strings.TrimSpace(detail))
	return err
}

// QueryAntigravityUsage returns aggregated time-series quota metrics and recent activity logs.
func QueryAntigravityUsage(sinceUnix int64, emailFilter string) (*AntigravityUsageSummary, []AccountActivityLog, error) {
	conn, _, err := openDB()
	if err != nil {
		return nil, nil, err
	}
	defer conn.Close()

	email := strings.ToLower(strings.TrimSpace(emailFilter))
	snapWhere := `WHERE timestamp >= ?`
	snapArgs := []any{sinceUnix}
	actWhere := `WHERE timestamp >= ?`
	actArgs := []any{sinceUnix}
	if email != "" {
		snapWhere += ` AND lower(email) = ?`
		snapArgs = append(snapArgs, email)
		actWhere += ` AND lower(email) = ?`
		actArgs = append(actArgs, email)
	}

	sum := &AntigravityUsageSummary{SinceUnix: sinceUnix}
	_ = conn.QueryRow(`SELECT COUNT(*) FROM account_usage_snapshots `+snapWhere, snapArgs...).Scan(&sum.SnapshotCount)

	_ = conn.QueryRow(`
		SELECT
			COALESCE(SUM(CASE WHEN action = 'switch' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN action = 'refresh' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN action = 'warmup' THEN 1 ELSE 0 END), 0)
		FROM account_activity_logs `+actWhere, actArgs...,
	).Scan(&sum.SwitchCount, &sum.RefreshCount, &sum.WarmupCount)

	bucketSecs := int64(3600)
	if time.Now().Unix()-sinceUnix > 48*3600 {
		bucketSecs = 86400
	}
	tsArgs := append([]any{bucketSecs, bucketSecs}, snapArgs...)
	rows, err := conn.Query(`
		SELECT
			(timestamp / ?) * ? AS bucket_unix,
			COUNT(*),
			COALESCE(CAST(AVG(CASE WHEN gem_pro_pct >= 0 THEN gem_pro_pct END) AS INTEGER), -1),
			COALESCE(CAST(AVG(CASE WHEN gem_flash_pct >= 0 THEN gem_flash_pct END) AS INTEGER), -1),
			COALESCE(CAST(AVG(CASE WHEN claude_pct >= 0 THEN claude_pct END) AS INTEGER), -1),
			COALESCE(CAST(AVG(CASE WHEN five_hour_pct >= 0 THEN five_hour_pct END) AS INTEGER), -1)
		FROM account_usage_snapshots `+snapWhere+` GROUP BY bucket_unix ORDER BY bucket_unix ASC`, tsArgs...,
	)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var tb AntigravityTimeBucket
			if rows.Scan(&tb.BucketUnix, &tb.Samples, &tb.GemProRemPct, &tb.GemFlashRemPct, &tb.ClaudeRemPct, &tb.FiveHourRemPct) == nil {
				if tb.GemProRemPct >= 0 {
					tb.GemProUsedPct = clampPct(100 - tb.GemProRemPct)
				}
				if tb.GemFlashRemPct >= 0 {
					tb.GemFlashUsedPct = clampPct(100 - tb.GemFlashRemPct)
				}
				if tb.ClaudeRemPct >= 0 {
					tb.ClaudeUsedPct = clampPct(100 - tb.ClaudeRemPct)
				}
				if tb.FiveHourRemPct >= 0 {
					tb.FiveHourUsedPct = clampPct(100 - tb.FiveHourRemPct)
				}
				sum.TimeSeries = append(sum.TimeSeries, tb)
			}
		}
	}

	var logs []AccountActivityLog
	lrows, lErr := conn.Query(`
		SELECT id, timestamp, COALESCE(email,''), action, COALESCE(target,''), COALESCE(status,'ok'), COALESCE(detail,'')
		FROM account_activity_logs `+actWhere+` ORDER BY timestamp DESC, id DESC LIMIT 50`, actArgs...,
	)
	if lErr == nil {
		defer lrows.Close()
		for lrows.Next() {
			var l AccountActivityLog
			if lrows.Scan(&l.ID, &l.Timestamp, &l.Email, &l.Action, &l.Target, &l.Status, &l.Detail) == nil {
				logs = append(logs, l)
			}
		}
	}
	if logs == nil {
		logs = []AccountActivityLog{}
	}
	return sum, logs, nil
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
