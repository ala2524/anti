package main

import (
	"encoding/json"
	"regexp"
	"strings"
)

// CommandSpec summarizes a CLI command discovered from `anti --help`.
type CommandSpec struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Category    string `json:"category"`
	NeedsArgs   bool   `json:"needs_args"`
	Dangerous   bool   `json:"dangerous"`
	LongRunning bool   `json:"long_running"`
}

// ArgSpec describes a positional argument parsed from `Usage:`.
type ArgSpec struct {
	Name     string `json:"name"`
	Required bool   `json:"required"`
	Raw      string `json:"raw"`
}

// FlagSpec describes a CLI flag parsed from `Flags:` or `Global Flags:`.
type FlagSpec struct {
	Name        string   `json:"name"`
	Shorthand   string   `json:"shorthand,omitempty"`
	Type        string   `json:"type"`
	Default     string   `json:"default,omitempty"`
	Description string   `json:"description"`
	Options     []string `json:"options,omitempty"`
	Global      bool     `json:"global,omitempty"`
}

// CommandDetail holds full metadata parsed from `anti <cmd> --help`.
type CommandDetail struct {
	Name        string        `json:"name"`
	Description string        `json:"description"`
	Usage       string        `json:"usage"`
	Aliases     []string      `json:"aliases,omitempty"`
	Args        []ArgSpec     `json:"args,omitempty"`
	Flags       []FlagSpec    `json:"flags,omitempty"`
	Subcommands []CommandSpec `json:"subcommands,omitempty"`
	NeedsArgs   bool          `json:"needs_args"`
	Dangerous   bool          `json:"dangerous"`
	LongRunning bool          `json:"long_running"`
	RawHelp     string        `json:"raw_help"`
}

// ModelQuotaDetail holds per-model remaining and used percentages.
type ModelQuotaDetail struct {
	Provider     string `json:"provider"`
	Name         string `json:"name"`
	RemainingPct int    `json:"remaining_pct"`
	UsedPct      int    `json:"used_pct"`
	ResetTime    string `json:"reset_time,omitempty"`
}

// QuotaBucket mirrors a 5-hour or weekly usage limit bucket.
type QuotaBucket struct {
	ID                string  `json:"id"`
	Name              string  `json:"name"`
	Description       string  `json:"description,omitempty"`
	Window            string  `json:"window"`
	RemainingFraction float64 `json:"remaining_fraction"`
	RemainingPct      int     `json:"remaining_pct"`
	UsedPct           int     `json:"used_pct"`
	ResetTime         string  `json:"reset_time,omitempty"`
}

// QuotaGroup mirrors a model group's shared usage limits.
type QuotaGroup struct {
	Name        string        `json:"name"`
	Description string        `json:"description,omitempty"`
	Buckets     []QuotaBucket `json:"buckets"`
}

// AccountSummary represents a row parsed from `anti list` or `anti list --json`.
type AccountSummary struct {
	ID                   string             `json:"id,omitempty"`
	Email                string             `json:"email"`
	Name                 string             `json:"name,omitempty"`
	Tier                 string             `json:"tier,omitempty"`
	LoggedIn              bool               `json:"logged_in"`
	AuthState             string             `json:"auth_state,omitempty"`
	HealthStatus          string             `json:"health_status,omitempty"`
	StatusReason          string             `json:"status_reason,omitempty"`
	ValidationURL         string             `json:"validation_url,omitempty"`
	CooldownUntil         string             `json:"cooldown_until,omitempty"`
	Status                string             `json:"status,omitempty"`
	ActiveCLI             bool               `json:"active_cli"`
	ActiveIDE             bool               `json:"active_ide"`
	TokenExpired          bool               `json:"token_expired"`
	TokenExpiry           string             `json:"token_expiry,omitempty"`
	GemPro                string             `json:"gem_pro,omitempty"`
	GemFlash              string             `json:"gem_flash,omitempty"`
	Claude                string             `json:"claude,omitempty"`
	GemProPct             *int               `json:"gem_pro_pct,omitempty"`
	GemFlashPct           *int               `json:"gem_flash_pct,omitempty"`
	ClaudePct             *int               `json:"claude_pct,omitempty"`
	AvgRemainingPct       *int               `json:"avg_remaining_pct,omitempty"`
	AvgUsedPct            *int               `json:"avg_used_pct,omitempty"`
	FiveHourRemainingPct  *int               `json:"five_hour_remaining_pct,omitempty"`
	FiveHourUsedPct       *int               `json:"five_hour_used_pct,omitempty"`
	WeeklyRemainingPct    *int               `json:"weekly_remaining_pct,omitempty"`
	WeeklyUsedPct         *int               `json:"weekly_used_pct,omitempty"`
	GeminiUsablePct       *int               `json:"gemini_usable_pct,omitempty"`
	ClaudeUsablePct       *int               `json:"claude_usable_pct,omitempty"`
	EfficiencyScore       float64            `json:"efficiency_score"`
	FiveHourResetTime     string             `json:"five_hour_reset_time,omitempty"`
	WeeklyResetTime       string             `json:"weekly_reset_time,omitempty"`
	GeminiWeeklyResetTime string             `json:"gemini_weekly_reset_time,omitempty"`
	ClaudeWeeklyResetTime string             `json:"claude_weekly_reset_time,omitempty"`
	WeeklyStarted         bool               `json:"weekly_started"`
	HasLiveUsage          bool               `json:"has_live_usage"`
	UsageGroups           []QuotaGroup       `json:"usage_groups,omitempty"`
	QuotaUpdatedAt        string             `json:"quota_updated_at,omitempty"`
	Models                []ModelQuotaDetail `json:"models,omitempty"`
}

// DoctorCheck represents one diagnostic row from `anti doctor`.
type DoctorCheck struct {
	Key    string `json:"key"`
	Status string `json:"status"` // "ok" | "warn" | "error"
	Detail string `json:"detail"`
}

// DoctorResponse is returned by GET /api/doctor.
type DoctorResponse struct {
	Checks []DoctorCheck `json:"checks"`
	Raw    string        `json:"raw"`
	OK     bool          `json:"ok"`
	Error  string        `json:"error,omitempty"`
}

var (
	ansiCSIRegex = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]`)
	ansiOSCRegex = regexp.MustCompile(`\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)`)
	defaultRegex = regexp.MustCompile(`\(default\s+([^)]+)\)`)
	choicesRegex = regexp.MustCompile(`\(([a-zA-Z0-9_-]+(?:\|[a-zA-Z0-9_-]+)+)\)`)
	flagSpecRe   = regexp.MustCompile(`^(?:(-[A-Za-z0-9]),\s+)?--([A-Za-z0-9][A-Za-z0-9-]*)(?:\s+([A-Za-z0-9\[\]._]+))?$`)
)

// StripANSI removes ANSI CSI/OSC escape sequences and normalizes CRLF to LF.
func StripANSI(s string) string {
	s = ansiOSCRegex.ReplaceAllString(s, "")
	s = ansiCSIRegex.ReplaceAllString(s, "")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return s
}

func normalizeLines(raw string) []string {
	s := strings.ReplaceAll(raw, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return strings.Split(s, "\n")
}

// ParseRootHelp parses Cobra's root `--help` output into a slice of CommandSpec.
func ParseRootHelp(raw string) []CommandSpec {
	lines := normalizeLines(raw)
	var out []CommandSpec
	seen := make(map[string]struct{})
	inCommands := false

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "Available Commands:" || trimmed == "Additional Commands:" {
			inCommands = true
			continue
		}
		if !inCommands {
			continue
		}
		if trimmed == "" {
			inCommands = false
			continue
		}
		// Non-indented line starts a new Cobra section.
		if !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "\t") {
			inCommands = false
			continue
		}

		fields := strings.Fields(trimmed)
		if len(fields) == 0 {
			continue
		}
		name := fields[0]
		desc := strings.TrimSpace(strings.TrimPrefix(trimmed, name))
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}

		spec := CommandSpec{
			Name:        name,
			Description: desc,
			Category:    categorizeCommand(name),
			NeedsArgs:   defaultNeedsArgsHint(name),
			Dangerous:   isDangerousCommand(name),
			LongRunning: isLongRunningCommand(name),
		}
		out = append(out, spec)
	}
	return out
}

// ParseRootFlags parses Global/Root flags from `anti --help` to detect supported global flags.
func ParseRootFlags(raw string) []FlagSpec {
	detail := ParseCommandHelp("anti", raw)
	return detail.Flags
}

// ParseCommandHelp parses Cobra's `<anti> <cmd> --help` output into CommandDetail.
func ParseCommandHelp(name, raw string) CommandDetail {
	lines := normalizeLines(raw)
	detail := CommandDetail{
		Name:        name,
		Dangerous:   isDangerousCommand(name),
		LongRunning: isLongRunningCommand(name),
		RawHelp:     strings.ReplaceAll(raw, "\r\n", "\n"),
	}

	section := ""
	var descLines []string
	var usageLines []string
	var flagLines []string
	var globalFlagLines []string
	var subcmdLines []string

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)

		switch trimmed {
		case "Usage:":
			section = "usage"
			continue
		case "Aliases:":
			section = "aliases"
			continue
		case "Examples:":
			section = "examples"
			continue
		case "Available Commands:", "Additional Commands:":
			section = "commands"
			continue
		case "Flags:":
			section = "flags"
			continue
		case "Global Flags:":
			section = "global_flags"
			continue
		}

		if strings.HasPrefix(trimmed, `Use "`) && strings.Contains(trimmed, `--help"`) {
			section = "footer"
			continue
		}

		if section == "" {
			if trimmed != "" {
				descLines = append(descLines, trimmed)
			}
			continue
		}

		if trimmed == "" {
			if section == "flags" || section == "global_flags" || section == "commands" {
				section = "idle"
			}
			continue
		}

		switch section {
		case "usage":
			if !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "\t") {
				section = "idle"
				continue
			}
			usageLines = append(usageLines, trimmed)
		case "aliases":
			for _, part := range strings.Split(trimmed, ",") {
				alias := strings.TrimSpace(part)
				if alias != "" && alias != name {
					detail.Aliases = append(detail.Aliases, alias)
				}
			}
		case "commands":
			if !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "\t") {
				section = "idle"
				continue
			}
			subcmdLines = append(subcmdLines, line)
		case "flags":
			if !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "\t") {
				section = "idle"
				continue
			}
			flagLines = append(flagLines, line)
		case "global_flags":
			if !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "\t") {
				section = "idle"
				continue
			}
			globalFlagLines = append(globalFlagLines, line)
		}
	}

	if len(descLines) > 0 {
		detail.Description = descLines[0]
	}
	if len(usageLines) > 0 {
		detail.Usage = usageLines[0]
		detail.Args = parseUsageArgs(detail.Usage, name)
	}
	detail.NeedsArgs = len(detail.Args) > 0

	if len(subcmdLines) > 0 {
		subHelp := "Available Commands:\n" + strings.Join(subcmdLines, "\n") + "\n"
		detail.Subcommands = ParseRootHelp(subHelp)
	}

	detail.Flags = append(detail.Flags, parseFlagLines(flagLines, false)...)
	detail.Flags = append(detail.Flags, parseFlagLines(globalFlagLines, true)...)
	return detail
}

func parseUsageArgs(usage, cmdName string) []ArgSpec {
	tokens := strings.Fields(usage)
	if len(tokens) == 0 {
		return nil
	}

	// Skip binary name and command token(s) up to cmdName.
	startIdx := 1
	for i, tok := range tokens {
		if tok == cmdName {
			startIdx = i + 1
			break
		}
	}

	var args []ArgSpec
	for i := startIdx; i < len(tokens); i++ {
		tok := tokens[i]
		if tok == "[flags]" || tok == "[command...]" {
			continue
		}
		if strings.HasPrefix(tok, "<") && strings.HasSuffix(tok, ">") {
			inner := strings.TrimSuffix(strings.TrimPrefix(tok, "<"), ">")
			args = append(args, ArgSpec{
				Name:     inner,
				Required: true,
				Raw:      tok,
			})
			continue
		}
		if strings.HasPrefix(tok, "[") && strings.HasSuffix(tok, "]") {
			inner := strings.TrimSuffix(strings.TrimPrefix(tok, "["), "]")
			args = append(args, ArgSpec{
				Name:     inner,
				Required: false,
				Raw:      tok,
			})
		}
	}
	return args
}

func parseFlagLines(lines []string, isGlobal bool) []FlagSpec {
	var flags []FlagSpec

	for _, line := range lines {
		// Cobra wraps long flag descriptions onto heavily-indented continuation lines.
		leadingSpaces := len(line) - len(strings.TrimLeft(line, " "))
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if !strings.HasPrefix(trimmed, "-") {
			if leadingSpaces >= 10 && len(flags) > 0 {
				last := &flags[len(flags)-1]
				last.Description = strings.TrimSpace(last.Description + " " + trimmed)
				enrichFlagFromDesc(last)
			}
			continue
		}

		// Split left flag spec from description at 2+ consecutive spaces.
		specPart, descPart := splitFlagAndDesc(trimmed)
		m := flagSpecRe.FindStringSubmatch(specPart)
		if m == nil {
			continue
		}
		flagType := strings.TrimSpace(m[3])
		if flagType == "" {
			flagType = "bool"
		}
		f := FlagSpec{
			Shorthand:   strings.TrimPrefix(m[1], "-"),
			Name:        m[2],
			Type:        flagType,
			Description: descPart,
			Global:      isGlobal,
		}
		enrichFlagFromDesc(&f)
		flags = append(flags, f)
	}

	return flags
}

func splitFlagAndDesc(trimmed string) (string, string) {
	idx := strings.Index(trimmed, "  ")
	if idx < 0 {
		return trimmed, ""
	}
	return strings.TrimSpace(trimmed[:idx]), strings.TrimSpace(trimmed[idx:])
}

func enrichFlagFromDesc(f *FlagSpec) {
	if f.Description == "" {
		return
	}
	if m := defaultRegex.FindStringSubmatch(f.Description); len(m) == 2 {
		val := strings.TrimSpace(m[1])
		val = strings.Trim(val, `"`)
		f.Default = val
	}
	if f.Type != "bool" {
		if m := choicesRegex.FindStringSubmatch(f.Description); len(m) == 2 {
			parts := strings.Split(m[1], "|")
			if len(parts) >= 2 && len(parts) <= 10 {
				f.Options = parts
			}
		}
	}
}

// ParseAccountsList extracts account rows from `anti list` stdout.
func ParseAccountsList(raw string) []AccountSummary {
	clean := StripANSI(raw)
	lines := strings.Split(clean, "\n")
	var out []AccountSummary
	headerPassed := false

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if strings.HasPrefix(trimmed, "EMAIL") && strings.Contains(trimmed, "STATUS") {
			headerPassed = true
			continue
		}
		if strings.HasPrefix(trimmed, "---") {
			headerPassed = true
			continue
		}
		if !headerPassed {
			continue
		}
		fields := strings.Fields(trimmed)
		if len(fields) == 0 || !strings.Contains(fields[0], "@") {
			continue
		}
		acc := AccountSummary{Email: fields[0]}
		switch len(fields) {
		case 4:
			// Status column empty: EMAIL GEM-PRO GEM-FLASH CLAUDE
			acc.GemPro = fields[1]
			acc.GemFlash = fields[2]
			acc.Claude = fields[3]
		default:
			if len(fields) >= 5 {
				acc.Status = fields[1]
				acc.GemPro = fields[2]
				acc.GemFlash = fields[3]
				acc.Claude = fields[4]
			}
		}
		out = append(out, acc)
	}
	return out
}

// ParseAccountsJSON parses the structured JSON emitted by `anti list --json`.
func ParseAccountsJSON(raw string) ([]AccountSummary, bool) {
	trimmed := strings.TrimSpace(raw)
	if !strings.HasPrefix(trimmed, "[") {
		return nil, false
	}
	var out []AccountSummary
	if err := json.Unmarshal([]byte(trimmed), &out); err != nil {
		return nil, false
	}
	if out == nil {
		out = []AccountSummary{}
	}
	return out, true
}

// ParseDoctorOutput parses `anti doctor` diagnostic lines into structured checks.
func ParseDoctorOutput(raw string) DoctorResponse {
	clean := StripANSI(raw)
	resp := DoctorResponse{
		Checks: []DoctorCheck{},
		Raw:    clean,
		OK:     true,
	}
	for _, line := range strings.Split(clean, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "Running diagnostics") {
			continue
		}
		var status, rest string
		switch {
		case strings.HasPrefix(trimmed, "✓"):
			status = "ok"
			rest = strings.TrimSpace(strings.TrimPrefix(trimmed, "✓"))
		case strings.HasPrefix(trimmed, "⚠"):
			status = "warn"
			rest = strings.TrimSpace(strings.TrimPrefix(trimmed, "⚠"))
		case strings.HasPrefix(trimmed, "✗"):
			status = "error"
			resp.OK = false
			rest = strings.TrimSpace(strings.TrimPrefix(trimmed, "✗"))
		default:
			continue
		}
		idx := strings.Index(rest, ":")
		if idx <= 0 {
			continue
		}
		key := strings.TrimSpace(rest[:idx])
		detail := strings.TrimSpace(rest[idx+1:])
		resp.Checks = append(resp.Checks, DoctorCheck{
			Key:    key,
			Status: status,
			Detail: detail,
		})
	}
	return resp
}

func categorizeCommand(name string) string {
	switch name {
	case "help", "completion":
		return "Yardım / Araçlar"
	case "list", "status", "info", "login", "register", "import-ide", "import-cli", "remove", "tier":
		return "Hesaplar"
	case "switch", "auto-switch", "refresh", "refresh-all", "validate", "watch", "sync", "warmup":
		return "Geçiş & Kota"
	case "alias", "unalias", "export", "import-backup":
		return "Yedek & Takma Ad"
	case "proxy", "provider", "key", "combo", "launch":
		return "API Gateway & CLI"
	case "init", "doctor", "version", "verify-device":
		return "Sistem & Kurulum"
	default:
		return "Diğer Komutlar"
	}
}

func defaultNeedsArgsHint(name string) bool {
	switch name {
	case "info", "switch", "refresh", "remove", "tier", "register", "unalias", "import-backup", "alias", "export", "help", "completion":
		return true
	default:
		return false
	}
}

func isDangerousCommand(name string) bool {
	switch name {
	case "remove", "auto-switch", "warmup":
		return true
	default:
		return false
	}
}

func isLongRunningCommand(name string) bool {
	switch name {
	case "watch", "login", "warmup", "verify-device":
		return true
	default:
		return false
	}
}
