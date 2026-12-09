package main

import (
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

// AccountSummary represents a row parsed from `anti list`.
type AccountSummary struct {
	Email    string `json:"email"`
	Status   string `json:"status,omitempty"`
	GemPro   string `json:"gem_pro,omitempty"`
	GemFlash string `json:"gem_flash,omitempty"`
	Claude   string `json:"claude,omitempty"`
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

func categorizeCommand(name string) string {
	switch name {
	case "help", "completion":
		return "Yardım / Araçlar"
	case "list", "status", "info", "login", "import-ide", "import-cli", "remove":
		return "Hesaplar"
	case "switch", "auto-switch", "refresh", "refresh-all", "validate", "watch", "sync":
		return "Geçiş & Kota"
	case "alias", "unalias", "export", "import-backup":
		return "Yedek & Takma Ad"
	case "init", "doctor", "version":
		return "Sistem & Kurulum"
	default:
		return "Diğer Komutlar"
	}
}

func defaultNeedsArgsHint(name string) bool {
	switch name {
	case "info", "switch", "refresh", "remove", "unalias", "import-backup", "alias", "export", "help", "completion":
		return true
	default:
		return false
	}
}

func isDangerousCommand(name string) bool {
	switch name {
	case "remove", "auto-switch":
		return true
	default:
		return false
	}
}

func isLongRunningCommand(name string) bool {
	switch name {
	case "watch", "login":
		return true
	default:
		return false
	}
}
