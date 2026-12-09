package main

import (
	"reflect"
	"strings"
	"testing"
)

const sampleRootHelp = `anti — multi-account CLI for Antigravity (agy / IDE / desktop)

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
`

func TestParseRootHelp(t *testing.T) {
	cmds := ParseRootHelp(sampleRootHelp)
	if len(cmds) != 23 {
		t.Fatalf("expected 23 commands, got %d", len(cmds))
	}

	byName := make(map[string]CommandSpec, len(cmds))
	for _, c := range cmds {
		byName[c.Name] = c
	}

	if c, ok := byName["help"]; !ok || c.Category != "Yardım / Araçlar" {
		t.Fatalf("expected help in Yardım / Araçlar, got %+v", c)
	}
	if c, ok := byName["completion"]; !ok || c.Category != "Yardım / Araçlar" {
		t.Fatalf("expected completion in Yardım / Araçlar, got %+v", c)
	}
	if c, ok := byName["remove"]; !ok || !c.Dangerous || !c.NeedsArgs || c.Category != "Hesaplar" {
		t.Fatalf("unexpected remove spec: %+v", c)
	}
	if c, ok := byName["watch"]; !ok || !c.LongRunning || c.NeedsArgs {
		t.Fatalf("unexpected watch spec: %+v", c)
	}
	if c, ok := byName["list"]; !ok || c.NeedsArgs || c.Dangerous {
		t.Fatalf("unexpected list spec: %+v", c)
	}
	if c, ok := byName["version"]; !ok || c.Category != "Sistem & Kurulum" {
		t.Fatalf("unexpected version spec: %+v", c)
	}

	rootFlags := ParseRootFlags(sampleRootHelp)
	foundPortable, foundDataDir := false, false
	for _, f := range rootFlags {
		if f.Name == "portable" && f.Type == "bool" {
			foundPortable = true
		}
		if f.Name == "data-dir" && f.Type == "string" {
			foundDataDir = true
		}
	}
	if !foundPortable || !foundDataDir {
		t.Fatalf("expected portable and data-dir root flags, got %+v", rootFlags)
	}
}

func TestParseRootHelpCRLFAndCustomCommand(t *testing.T) {
	crlf := strings.ReplaceAll(sampleRootHelp, "\n", "\r\n")
	crlf = strings.Replace(crlf, "  watch         Live list refresh\r\n", "  watch         Live list refresh\r\n  whoami        Show current identity\r\n", 1)

	cmds := ParseRootHelp(crlf)
	if len(cmds) != 24 {
		t.Fatalf("expected 24 commands with CRLF + custom command, got %d", len(cmds))
	}
	var found bool
	for _, c := range cmds {
		if c.Name == "whoami" {
			found = true
			if c.Category != "Diğer Komutlar" {
				t.Fatalf("expected custom command in Diğer Komutlar, got %q", c.Category)
			}
			if c.Description != "Show current identity" {
				t.Fatalf("unexpected description: %q", c.Description)
			}
		}
	}
	if !found {
		t.Fatal("custom command whoami not parsed")
	}
}

func TestParseCommandHelpArgsFlagsAliases(t *testing.T) {
	const switchHelp = `Apply account to target product(s)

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
`
	detail := ParseCommandHelp("switch", switchHelp)
	if detail.Description != "Apply account to target product(s)" {
		t.Fatalf("unexpected description: %q", detail.Description)
	}
	if !detail.NeedsArgs || len(detail.Args) != 1 {
		t.Fatalf("expected 1 positional arg, got %+v", detail.Args)
	}
	if detail.Args[0].Name != "email|alias" || !detail.Args[0].Required {
		t.Fatalf("unexpected arg spec: %+v", detail.Args[0])
	}
	if !reflect.DeepEqual(detail.Aliases, []string{"sw"}) {
		t.Fatalf("unexpected aliases: %+v", detail.Aliases)
	}

	var targetFlag *FlagSpec
	var portableFlag *FlagSpec
	for i := range detail.Flags {
		switch detail.Flags[i].Name {
		case "target":
			targetFlag = &detail.Flags[i]
		case "portable":
			portableFlag = &detail.Flags[i]
		}
	}
	if targetFlag == nil {
		t.Fatal("expected target flag")
	}
	if targetFlag.Shorthand != "t" || targetFlag.Type != "string" || targetFlag.Default != "all" || targetFlag.Global {
		t.Fatalf("unexpected target flag: %+v", *targetFlag)
	}
	if !reflect.DeepEqual(targetFlag.Options, []string{"agy", "ide", "all"}) {
		t.Fatalf("unexpected target options: %+v", targetFlag.Options)
	}
	if portableFlag == nil || !portableFlag.Global || portableFlag.Type != "bool" {
		t.Fatalf("unexpected global portable flag: %+v", portableFlag)
	}
}

func TestParseCommandHelpOptionalArgsAndCRLF(t *testing.T) {
	const aliasHelp = "List or set aliases\r\n\r\nUsage:\r\n  anti alias [name] [email] [flags]\r\n\r\nFlags:\r\n  -h, --help   help for alias\r\n"
	detail := ParseCommandHelp("alias", aliasHelp)
	if !detail.NeedsArgs || len(detail.Args) != 2 {
		t.Fatalf("expected 2 optional args, got %+v", detail.Args)
	}
	if detail.Args[0].Name != "name" || detail.Args[0].Required {
		t.Fatalf("unexpected first arg: %+v", detail.Args[0])
	}
	if detail.Args[1].Name != "email" || detail.Args[1].Required {
		t.Fatalf("unexpected second arg: %+v", detail.Args[1])
	}

	const autoSwitchHelp = "Switch to the best account based on available quota\r\n\r\nUsage:\r\n  anti auto-switch [flags]\r\n\r\nFlags:\r\n  -h, --help            help for auto-switch\r\n      --min int         Minimum quota score percentage (default 50)\r\n      --model string    Filter by model name (gemini|claude)\r\n  -y, --yes             Skip confirmation\r\n"
	as := ParseCommandHelp("auto-switch", autoSwitchHelp)
	if as.NeedsArgs {
		t.Fatalf("expected auto-switch NeedsArgs=false, got args=%+v", as.Args)
	}
	if !as.Dangerous {
		t.Fatal("expected auto-switch Dangerous=true")
	}
	if len(as.Flags) != 4 {
		t.Fatalf("expected 4 flags, got %d: %+v", len(as.Flags), as.Flags)
	}
	if as.Flags[1].Name != "min" || as.Flags[1].Type != "int" || as.Flags[1].Default != "50" {
		t.Fatalf("unexpected min flag: %+v", as.Flags[1])
	}
	if !reflect.DeepEqual(as.Flags[2].Options, []string{"gemini", "claude"}) {
		t.Fatalf("unexpected model options: %+v", as.Flags[2].Options)
	}
	if as.Flags[3].Shorthand != "y" || as.Flags[3].Name != "yes" || as.Flags[3].Type != "bool" {
		t.Fatalf("unexpected yes flag: %+v", as.Flags[3])
	}
}

func TestParseCommandHelpSubcommands(t *testing.T) {
	const completionHelp = `Generate the autocompletion script for anti for the specified shell.

Usage:
  anti completion [command]

Available Commands:
  bash        Generate the autocompletion script for bash
  fish        Generate the autocompletion script for fish
  powershell  Generate the autocompletion script for powershell
  zsh         Generate the autocompletion script for zsh

Flags:
  -h, --help   help for completion
`
	detail := ParseCommandHelp("completion", completionHelp)
	if !detail.NeedsArgs || len(detail.Args) != 1 || detail.Args[0].Name != "command" {
		t.Fatalf("expected [command] arg, got %+v", detail.Args)
	}
	if len(detail.Subcommands) != 4 {
		t.Fatalf("expected 4 subcommands, got %d", len(detail.Subcommands))
	}
}

func TestParseAccountsListAndStripANSI(t *testing.T) {
	raw := "\x1b[32mEMAIL                                STATUS            GEM-PRO  GEM-FLASH     CLAUDE\x1b[0m\r\n" +
		"------------------------------------------------------------------------------------\r\n" +
		"alice@example.com                    cli,ide              100%       100%        80%\r\n" +
		"bob@example.com                                            50%        90%         -\r\n"

	accounts := ParseAccountsList(raw)
	if len(accounts) != 2 {
		t.Fatalf("expected 2 accounts, got %d: %+v", len(accounts), accounts)
	}
	if accounts[0].Email != "alice@example.com" || accounts[0].Status != "cli,ide" || accounts[0].Claude != "80%" {
		t.Fatalf("unexpected first account: %+v", accounts[0])
	}
	if accounts[1].Email != "bob@example.com" || accounts[1].Status != "" || accounts[1].GemPro != "50%" || accounts[1].Claude != "-" {
		t.Fatalf("unexpected second account: %+v", accounts[1])
	}
}
