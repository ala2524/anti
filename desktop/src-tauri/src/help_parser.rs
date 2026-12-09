use serde::{Deserialize, Serialize};
use std::collections::HashSet;

fn is_false(v: &bool) -> bool {
    !*v
}

/// Summarizes a CLI command discovered from `anti --help`.
#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
pub struct CommandSpec {
    pub name: String,
    pub description: String,
    pub category: String,
    pub needs_args: bool,
    pub dangerous: bool,
    pub long_running: bool,
}

/// Describes a positional argument parsed from `Usage:`.
#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
pub struct ArgSpec {
    pub name: String,
    pub required: bool,
    pub raw: String,
}

/// Describes a CLI flag parsed from `Flags:` or `Global Flags:`.
#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
pub struct FlagSpec {
    pub name: String,
    #[serde(skip_serializing_if = "String::is_empty", default)]
    pub shorthand: String,
    #[serde(rename = "type")]
    pub flag_type: String,
    #[serde(skip_serializing_if = "String::is_empty", default)]
    pub default: String,
    pub description: String,
    #[serde(skip_serializing_if = "Vec::is_empty", default)]
    pub options: Vec<String>,
    #[serde(skip_serializing_if = "is_false", default)]
    pub global: bool,
}

/// Full metadata parsed from `anti <cmd> --help`.
#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
pub struct CommandDetail {
    pub name: String,
    pub description: String,
    pub usage: String,
    #[serde(skip_serializing_if = "Vec::is_empty", default)]
    pub aliases: Vec<String>,
    #[serde(skip_serializing_if = "Vec::is_empty", default)]
    pub args: Vec<ArgSpec>,
    #[serde(skip_serializing_if = "Vec::is_empty", default)]
    pub flags: Vec<FlagSpec>,
    #[serde(skip_serializing_if = "Vec::is_empty", default)]
    pub subcommands: Vec<CommandSpec>,
    pub needs_args: bool,
    pub dangerous: bool,
    pub long_running: bool,
    pub raw_help: String,
}

/// Represents a row parsed from `anti list`.
#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
pub struct AccountSummary {
    pub email: String,
    #[serde(skip_serializing_if = "String::is_empty", default)]
    pub status: String,
    #[serde(skip_serializing_if = "String::is_empty", default)]
    pub gem_pro: String,
    #[serde(skip_serializing_if = "String::is_empty", default)]
    pub gem_flash: String,
    #[serde(skip_serializing_if = "String::is_empty", default)]
    pub claude: String,
}

/// Removes ANSI CSI/OSC escape sequences and normalizes CRLF to LF.
pub fn strip_ansi(input: &str) -> String {
    let bytes = input.as_bytes();
    let mut out = String::with_capacity(input.len());
    let mut i = 0;

    while i < bytes.len() {
        if bytes[i] == 0x1B && i + 1 < bytes.len() {
            let next = bytes[i + 1];
            if next == b'[' {
                // CSI: \x1b[ [0-9;?]* [ -/]* [@-~]
                let mut j = i + 2;
                while j < bytes.len() && (bytes[j].is_ascii_digit() || bytes[j] == b';' || bytes[j] == b'?') {
                    j += 1;
                }
                while j < bytes.len() && (0x20..=0x2F).contains(&bytes[j]) {
                    j += 1;
                }
                if j < bytes.len() && (0x40..=0x7E).contains(&bytes[j]) {
                    i = j + 1;
                    continue;
                }
            } else if next == b']' {
                // OSC: \x1b] ... (\x07 | \x1b\\)
                let mut j = i + 2;
                let mut found = false;
                while j < bytes.len() {
                    if bytes[j] == 0x07 {
                        i = j + 1;
                        found = true;
                        break;
                    }
                    if bytes[j] == 0x1B && j + 1 < bytes.len() && bytes[j + 1] == b'\\' {
                        i = j + 2;
                        found = true;
                        break;
                    }
                    j += 1;
                }
                if found {
                    continue;
                }
            }
        }

        // Copy valid UTF-8 scalar from current offset
        let rest = &input[i..];
        if let Some(ch) = rest.chars().next() {
            if ch == '\r' {
                if rest.starts_with("\r\n") {
                    out.push('\n');
                    i += 2;
                    continue;
                }
                out.push('\r');
                i += 1;
                continue;
            }
            out.push(ch);
            i += ch.len_utf8();
        } else {
            break;
        }
    }

    out
}

fn normalize_lines(raw: &str) -> Vec<String> {
    let s = raw.replace("\r\n", "\n").replace('\r', "\n");
    s.split('\n').map(ToString::to_string).collect()
}

/// Parses Cobra's root `--help` output into a list of `CommandSpec`.
pub fn parse_root_help(raw: &str) -> Vec<CommandSpec> {
    let lines = normalize_lines(raw);
    let mut out = Vec::new();
    let mut seen = HashSet::new();
    let mut in_commands = false;

    for line in &lines {
        let trimmed = line.trim();
        if trimmed == "Available Commands:" || trimmed == "Additional Commands:" {
            in_commands = true;
            continue;
        }
        if !in_commands {
            continue;
        }
        if trimmed.is_empty() {
            in_commands = false;
            continue;
        }
        if !line.starts_with(' ') && !line.starts_with('\t') {
            in_commands = false;
            continue;
        }

        let Some(name) = trimmed.split_whitespace().next() else {
            continue;
        };
        if !seen.insert(name.to_string()) {
            continue;
        }
        let desc = trimmed.strip_prefix(name).unwrap_or("").trim().to_string();
        out.push(CommandSpec {
            name: name.to_string(),
            description: desc,
            category: categorize_command(name).to_string(),
            needs_args: default_needs_args_hint(name),
            dangerous: is_dangerous_command(name),
            long_running: is_long_running_command(name),
        });
    }

    out
}

/// Parses Global/Root flags from `anti --help`.
pub fn parse_root_flags(raw: &str) -> Vec<FlagSpec> {
    parse_command_help("anti", raw).flags
}

/// Parses Cobra's `anti <cmd> --help` output into `CommandDetail`.
pub fn parse_command_help(name: &str, raw: &str) -> CommandDetail {
    let lines = normalize_lines(raw);
    let mut detail = CommandDetail {
        name: name.to_string(),
        description: String::new(),
        usage: String::new(),
        aliases: Vec::new(),
        args: Vec::new(),
        flags: Vec::new(),
        subcommands: Vec::new(),
        needs_args: false,
        dangerous: is_dangerous_command(name),
        long_running: is_long_running_command(name),
        raw_help: raw.replace("\r\n", "\n"),
    };

    let mut section = "";
    let mut desc_lines: Vec<String> = Vec::new();
    let mut usage_lines: Vec<String> = Vec::new();
    let mut flag_lines: Vec<String> = Vec::new();
    let mut global_flag_lines: Vec<String> = Vec::new();
    let mut subcmd_lines: Vec<String> = Vec::new();

    for line in &lines {
        let trimmed = line.trim();

        match trimmed {
            "Usage:" => {
                section = "usage";
                continue;
            }
            "Aliases:" => {
                section = "aliases";
                continue;
            }
            "Examples:" => {
                section = "examples";
                continue;
            }
            "Available Commands:" | "Additional Commands:" => {
                section = "commands";
                continue;
            }
            "Flags:" => {
                section = "flags";
                continue;
            }
            "Global Flags:" => {
                section = "global_flags";
                continue;
            }
            _ => {}
        }

        if trimmed.starts_with("Use \"") && trimmed.contains("--help\"") {
            section = "footer";
            continue;
        }

        if section.is_empty() {
            if !trimmed.is_empty() {
                desc_lines.push(trimmed.to_string());
            }
            continue;
        }

        if trimmed.is_empty() {
            if matches!(section, "flags" | "global_flags" | "commands") {
                section = "idle";
            }
            continue;
        }

        match section {
            "usage" => {
                if !line.starts_with(' ') && !line.starts_with('\t') {
                    section = "idle";
                    continue;
                }
                usage_lines.push(trimmed.to_string());
            }
            "aliases" => {
                for part in trimmed.split(',') {
                    let alias = part.trim();
                    if !alias.is_empty() && alias != name {
                        detail.aliases.push(alias.to_string());
                    }
                }
            }
            "commands" => {
                if !line.starts_with(' ') && !line.starts_with('\t') {
                    section = "idle";
                    continue;
                }
                subcmd_lines.push(line.clone());
            }
            "flags" => {
                if !line.starts_with(' ') && !line.starts_with('\t') {
                    section = "idle";
                    continue;
                }
                flag_lines.push(line.clone());
            }
            "global_flags" => {
                if !line.starts_with(' ') && !line.starts_with('\t') {
                    section = "idle";
                    continue;
                }
                global_flag_lines.push(line.clone());
            }
            _ => {}
        }
    }

    if let Some(first) = desc_lines.first() {
        detail.description = first.clone();
    }
    if let Some(first) = usage_lines.first() {
        detail.usage = first.clone();
        detail.args = parse_usage_args(&detail.usage, name);
    }
    detail.needs_args = !detail.args.is_empty();

    if !subcmd_lines.is_empty() {
        let sub_help = format!("Available Commands:\n{}\n", subcmd_lines.join("\n"));
        detail.subcommands = parse_root_help(&sub_help);
    }

    detail.flags.extend(parse_flag_lines(&flag_lines, false));
    detail.flags.extend(parse_flag_lines(&global_flag_lines, true));
    detail
}

fn parse_usage_args(usage: &str, cmd_name: &str) -> Vec<ArgSpec> {
    let tokens: Vec<&str> = usage.split_whitespace().collect();
    if tokens.is_empty() {
        return Vec::new();
    }

    let mut start_idx = 1;
    for (i, tok) in tokens.iter().enumerate() {
        if *tok == cmd_name {
            start_idx = i + 1;
            break;
        }
    }

    let mut args = Vec::new();
    for tok in tokens.iter().skip(start_idx) {
        if *tok == "[flags]" || *tok == "[command...]" {
            continue;
        }
        if tok.starts_with('<') && tok.ends_with('>') && tok.len() >= 2 {
            let inner = &tok[1..tok.len() - 1];
            args.push(ArgSpec {
                name: inner.to_string(),
                required: true,
                raw: (*tok).to_string(),
            });
            continue;
        }
        if tok.starts_with('[') && tok.ends_with(']') && tok.len() >= 2 {
            let inner = &tok[1..tok.len() - 1];
            args.push(ArgSpec {
                name: inner.to_string(),
                required: false,
                raw: (*tok).to_string(),
            });
        }
    }

    args
}

fn parse_flag_lines(lines: &[String], is_global: bool) -> Vec<FlagSpec> {
    let mut flags: Vec<FlagSpec> = Vec::new();

    for line in lines {
        let leading_spaces = line.len() - line.trim_start_matches(' ').len();
        let trimmed = line.trim();
        if trimmed.is_empty() {
            continue;
        }
        if !trimmed.starts_with('-') {
            if leading_spaces >= 10 {
                if let Some(last) = flags.last_mut() {
                    if last.description.is_empty() {
                        last.description = trimmed.to_string();
                    } else {
                        last.description = format!("{} {}", last.description, trimmed);
                    }
                    enrich_flag_from_desc(last);
                }
            }
            continue;
        }

        let (spec_part, desc_part) = split_flag_and_desc(trimmed);
        let Some((shorthand, name, raw_type)) = parse_flag_spec(spec_part) else {
            continue;
        };
        let flag_type = if raw_type.is_empty() {
            "bool".to_string()
        } else {
            raw_type
        };

        let mut f = FlagSpec {
            name,
            shorthand,
            flag_type,
            default: String::new(),
            description: desc_part.to_string(),
            options: Vec::new(),
            global: is_global,
        };
        enrich_flag_from_desc(&mut f);
        flags.push(f);
    }

    flags
}

fn split_flag_and_desc(trimmed: &str) -> (&str, &str) {
    match trimmed.find("  ") {
        Some(idx) => (trimmed[..idx].trim(), trimmed[idx..].trim()),
        None => (trimmed, ""),
    }
}

/// Parses `(-X, )--flag-name( type)?`
fn parse_flag_spec(spec: &str) -> Option<(String, String, String)> {
    let mut rest = spec.trim();
    let mut shorthand = String::new();

    if rest.starts_with('-') && !rest.starts_with("--") {
        let mut chars = rest.chars();
        let _dash = chars.next()?;
        let ch = chars.next()?;
        if !ch.is_ascii_alphanumeric() {
            return None;
        }
        let after = chars.as_str();
        if !after.starts_with(", ") {
            return None;
        }
        shorthand.push(ch);
        rest = after[2..].trim_start();
    }

    let long_part = rest.strip_prefix("--")?;
    let mut parts = long_part.split_whitespace();
    let name = parts.next()?;
    let mut name_chars = name.chars();
    let first = name_chars.next()?;
    if !first.is_ascii_alphanumeric() || !name_chars.all(|c| c.is_ascii_alphanumeric() || c == '-') {
        return None;
    }

    let flag_type = match parts.next() {
        Some(t) => {
            if parts.next().is_some() {
                return None;
            }
            if !t
                .chars()
                .all(|c| c.is_ascii_alphanumeric() || matches!(c, '[' | ']' | '.' | '_'))
            {
                return None;
            }
            t.to_string()
        }
        None => String::new(),
    };

    Some((shorthand, name.to_string(), flag_type))
}

fn enrich_flag_from_desc(flag: &mut FlagSpec) {
    if flag.description.is_empty() {
        return;
    }

    if let Some(start) = flag.description.find("(default ") {
        let after = &flag.description[start + "(default ".len()..];
        if let Some(end) = after.find(')') {
            let val = after[..end].trim().trim_matches('"');
            flag.default = val.to_string();
        }
    }

    if flag.flag_type != "bool" {
        let desc = flag.description.as_str();
        let mut idx = 0;
        while let Some(open) = desc[idx..].find('(') {
            let abs_open = idx + open;
            if let Some(close) = desc[abs_open + 1..].find(')') {
                let inner = &desc[abs_open + 1..abs_open + 1 + close];
                if inner.contains('|') {
                    let parts: Vec<String> = inner.split('|').map(ToString::to_string).collect();
                    let valid = (2..=10).contains(&parts.len())
                        && parts.iter().all(|p| {
                            !p.is_empty()
                                && p.chars()
                                    .all(|c| c.is_ascii_alphanumeric() || c == '_' || c == '-')
                        });
                    if valid {
                        flag.options = parts;
                        break;
                    }
                }
                idx = abs_open + 1 + close + 1;
            } else {
                break;
            }
        }
    }
}

/// Extracts account rows from `anti list` stdout.
pub fn parse_accounts_list(raw: &str) -> Vec<AccountSummary> {
    let clean = strip_ansi(raw);
    let mut out = Vec::new();
    let mut header_passed = false;

    for line in clean.split('\n') {
        let trimmed = line.trim();
        if trimmed.is_empty() {
            continue;
        }
        if trimmed.starts_with("EMAIL") && trimmed.contains("STATUS") {
            header_passed = true;
            continue;
        }
        if trimmed.starts_with("---") {
            header_passed = true;
            continue;
        }
        if !header_passed {
            continue;
        }

        let fields: Vec<&str> = trimmed.split_whitespace().collect();
        if fields.is_empty() || !fields[0].contains('@') {
            continue;
        }

        let mut acc = AccountSummary {
            email: fields[0].to_string(),
            status: String::new(),
            gem_pro: String::new(),
            gem_flash: String::new(),
            claude: String::new(),
        };

        if fields.len() == 4 {
            acc.gem_pro = fields[1].to_string();
            acc.gem_flash = fields[2].to_string();
            acc.claude = fields[3].to_string();
        } else if fields.len() >= 5 {
            acc.status = fields[1].to_string();
            acc.gem_pro = fields[2].to_string();
            acc.gem_flash = fields[3].to_string();
            acc.claude = fields[4].to_string();
        }
        out.push(acc);
    }

    out
}

fn categorize_command(name: &str) -> &'static str {
    match name {
        "help" | "completion" => "Yardım / Araçlar",
        "list" | "status" | "info" | "login" | "import-ide" | "import-cli" | "remove" => "Hesaplar",
        "switch" | "auto-switch" | "refresh" | "refresh-all" | "validate" | "watch" | "sync" => {
            "Geçiş & Kota"
        }
        "alias" | "unalias" | "export" | "import-backup" => "Yedek & Takma Ad",
        "init" | "doctor" | "version" => "Sistem & Kurulum",
        _ => "Diğer Komutlar",
    }
}

fn default_needs_args_hint(name: &str) -> bool {
    matches!(
        name,
        "info"
            | "switch"
            | "refresh"
            | "remove"
            | "unalias"
            | "import-backup"
            | "alias"
            | "export"
            | "help"
            | "completion"
    )
}

pub fn is_dangerous_command(name: &str) -> bool {
    matches!(name, "remove" | "auto-switch")
}

pub fn is_long_running_command(name: &str) -> bool {
    matches!(name, "watch" | "login")
}

#[cfg(test)]
mod tests {
    use super::*;

    const SAMPLE_ROOT_HELP: &str = r#"anti — multi-account CLI for Antigravity (agy / IDE / desktop)

Data: ~/.antigravity-agent/

Usage:
  anti [command]

Aliases:
  anti, agyred, agm

Available Commands:
  alias         List or set aliases
  auto-switch   Switch to the best account based on available quota
  completion    Generate the autocompletion script for the specified shell
  doctor        Diagnostics
  export        Export accounts to JSON
  help          Help about any command
  import-backup Import accounts from backup
  import-cli    Import account from Antigravity CLI credential store (agy)
  import-ide    Import account from Antigravity IDE (state.vscdb)
  info          Detailed quotas for one account
  init          Create data dir, key, and empty database
  list          List accounts with quota summary
  login         Add a Google account (browser OAuth)
  refresh       Refresh live quotas for one account
  refresh-all   Refresh quotas for all accounts
  remove        Delete account from local DB
  status        Active account quick view
  switch        Apply account to target product(s)
  sync          Compare local DB vs IDE / CLI credential store
  unalias       Remove an alias
  validate      Refresh expired tokens
  version       Print version information
  watch         Live list refresh

Flags:
  -h, --help              help for anti
      --portable          Use portable data directory next to executable
      --data-dir string   Explicit data directory path
  -v, --version           version for anti

Use "anti [command] --help" for more information about a command.
"#;

    #[test]
    fn test_parse_root_help_and_flags() {
        let cmds = parse_root_help(SAMPLE_ROOT_HELP);
        assert_eq!(cmds.len(), 23);

        let remove = cmds.iter().find(|c| c.name == "remove").unwrap();
        assert!(remove.dangerous);
        assert!(remove.needs_args);
        assert_eq!(remove.category, "Hesaplar");

        let watch = cmds.iter().find(|c| c.name == "watch").unwrap();
        assert!(watch.long_running);
        assert!(!watch.needs_args);

        let root_flags = parse_root_flags(SAMPLE_ROOT_HELP);
        assert!(root_flags.iter().any(|f| f.name == "portable" && f.flag_type == "bool"));
        assert!(root_flags.iter().any(|f| f.name == "data-dir" && f.flag_type == "string"));
    }

    #[test]
    fn test_parse_command_help_details() {
        let switch_help = r#"Apply account to target product(s)

Usage:
  anti switch <email|alias> [flags]

Aliases:
  switch, sw

Flags:
  -h, --help            help for switch
  -t, --target string   Apply account to target product(s) (agy|ide|all) (default "all")

Global Flags:
      --data-dir string   Explicit data directory path
      --portable          Use portable data directory next to executable
"#;
        let det = parse_command_help("switch", switch_help);
        assert_eq!(det.description, "Apply account to target product(s)");
        assert!(det.needs_args);
        assert_eq!(det.args.len(), 1);
        assert_eq!(det.args[0].name, "email|alias");
        assert!(det.args[0].required);
        assert_eq!(det.aliases, vec!["sw"]);

        let target = det.flags.iter().find(|f| f.name == "target").unwrap();
        assert_eq!(target.shorthand, "t");
        assert_eq!(target.flag_type, "string");
        assert_eq!(target.default, "all");
        assert!(!target.global);
        assert_eq!(target.options, vec!["agy", "ide", "all"]);

        let portable = det.flags.iter().find(|f| f.name == "portable").unwrap();
        assert!(portable.global);
        assert_eq!(portable.flag_type, "bool");
    }

    #[test]
    fn test_parse_accounts_and_strip_ansi() {
        let raw = "\x1b[32mEMAIL                                STATUS            GEM-PRO  GEM-FLASH     CLAUDE\x1b[0m\r\n\
------------------------------------------------------------------------------------\r\n\
alice@example.com                    cli,ide              100%       100%        80%\r\n\
bob@example.com                                            50%        90%         -\r\n";

        let accounts = parse_accounts_list(raw);
        assert_eq!(accounts.len(), 2);
        assert_eq!(accounts[0].email, "alice@example.com");
        assert_eq!(accounts[0].status, "cli,ide");
        assert_eq!(accounts[0].claude, "80%");
        assert_eq!(accounts[1].email, "bob@example.com");
        assert_eq!(accounts[1].status, "");
        assert_eq!(accounts[1].gem_pro, "50%");
        assert_eq!(accounts[1].claude, "-");
    }
}
