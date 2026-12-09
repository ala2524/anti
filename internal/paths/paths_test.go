package paths

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func clearPathEnvs(t *testing.T) {
	t.Helper()
	for _, k := range []string{
		"ANTI_DATA_DIR",
		"AGYRED_DATA_DIR",
		"AGM_DATA_DIR",
		"ANTIGRAVITY_AGENT_DIR",
		"ANTI_DB_PATH",
		"AGYRED_DB_PATH",
		"AGM_DB_PATH",
	} {
		t.Setenv(k, "")
	}
}

func TestAgentDirPrecedence(t *testing.T) {
	clearPathEnvs(t)

	d1 := filepath.Join(t.TempDir(), "one")
	d2 := filepath.Join(t.TempDir(), "two")
	d3 := filepath.Join(t.TempDir(), "three")
	d4 := filepath.Join(t.TempDir(), "four")

	t.Setenv("ANTIGRAVITY_AGENT_DIR", d4)
	if got := AgentDir(); got != d4 {
		t.Errorf("got %q, want %q", got, d4)
	}

	t.Setenv("AGM_DATA_DIR", d3)
	if got := AgentDir(); got != d3 {
		t.Errorf("got %q, want %q", got, d3)
	}

	t.Setenv("AGYRED_DATA_DIR", d2)
	if got := AgentDir(); got != d2 {
		t.Errorf("got %q, want %q", got, d2)
	}

	t.Setenv("ANTI_DATA_DIR", "  "+d1+string(filepath.Separator)+" ")
	if got := AgentDir(); got != d1 {
		t.Errorf("got %q, want %q", got, d1)
	}
}

func TestCloudAccountsDBPathPrecedence(t *testing.T) {
	clearPathEnvs(t)

	dataDir := filepath.Join(t.TempDir(), "data")
	t.Setenv("ANTI_DATA_DIR", dataDir)
	wantDefault := filepath.Join(dataDir, DBName)
	if got := CloudAccountsDBPath(); got != wantDefault {
		t.Errorf("default DB path = %q, want %q", got, wantDefault)
	}

	agmDB := filepath.Join(t.TempDir(), "agm.db")
	agyDB := filepath.Join(t.TempDir(), "agyred.db")
	antiDB := filepath.Join(t.TempDir(), "anti.db")

	t.Setenv("AGM_DB_PATH", agmDB)
	if got := CloudAccountsDBPath(); got != agmDB {
		t.Errorf("AGM_DB_PATH = %q, want %q", got, agmDB)
	}

	t.Setenv("AGYRED_DB_PATH", agyDB)
	if got := CloudAccountsDBPath(); got != agyDB {
		t.Errorf("AGYRED_DB_PATH = %q, want %q", got, agyDB)
	}

	t.Setenv("ANTI_DB_PATH", antiDB)
	if got := CloudAccountsDBPath(); got != antiDB {
		t.Errorf("ANTI_DB_PATH = %q, want %q", got, antiDB)
	}
}

func TestFindDBPathExplicitOverrideDoesNotFallThrough(t *testing.T) {
	clearPathEnvs(t)

	tmp := t.TempDir()
	existingAGM := filepath.Join(tmp, "agm.db")
	if err := os.WriteFile(existingAGM, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	existingAGY := filepath.Join(tmp, "agyred.db")
	if err := os.WriteFile(existingAGY, []byte("y"), 0o600); err != nil {
		t.Fatal(err)
	}
	missingAnti := filepath.Join(tmp, "missing-anti.db")

	t.Setenv("AGM_DB_PATH", existingAGM)
	t.Setenv("AGYRED_DB_PATH", existingAGY)
	t.Setenv("ANTI_DB_PATH", missingAnti)

	if got := FindDBPath(); got != "" {
		t.Fatalf("expected empty when explicit ANTI_DB_PATH does not exist, got %q", got)
	}

	if err := os.WriteFile(missingAnti, []byte("z"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := FindDBPath(); got != missingAnti {
		t.Fatalf("got %q, want %q", got, missingAnti)
	}
}

func TestDataDirOverrideIsolation(t *testing.T) {
	clearPathEnvs(t)

	isolated := filepath.Join(t.TempDir(), "isolated")
	t.Setenv("ANTI_DATA_DIR", isolated)

	if got := FindDBPath(); got != "" {
		t.Errorf("expected empty FindDBPath in fresh isolated dir, got %q", got)
	}
	if got := FindMasterKeyPath(); got != "" {
		t.Errorf("expected empty FindMasterKeyPath in fresh isolated dir, got %q", got)
	}

	dir, err := EnsureAgentDir()
	if err != nil {
		t.Fatalf("EnsureAgentDir failed: %v", err)
	}
	if dir != isolated {
		t.Errorf("EnsureAgentDir = %q, want %q", dir, isolated)
	}

	mk := MasterKeyPath()
	if err := os.WriteFile(mk, []byte("0123"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := FindMasterKeyPath(); got != mk {
		t.Errorf("FindMasterKeyPath = %q, want %q", got, mk)
	}
}

func TestFindStateDB(t *testing.T) {
	clearPathEnvs(t)

	cfgBase := t.TempDir()
	switch runtime.GOOS {
	case "windows":
		t.Setenv("APPDATA", cfgBase)
	case "darwin":
		t.Setenv("HOME", cfgBase)
		cfgBase = filepath.Join(cfgBase, "Library", "Application Support")
	default:
		t.Setenv("XDG_CONFIG_HOME", cfgBase)
	}

	dbPath := filepath.Join(cfgBase, "Antigravity IDE", "User", "globalStorage", "state.vscdb")
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dbPath, []byte("sqlite"), 0o600); err != nil {
		t.Fatal(err)
	}

	if got := FindStateDB("ide"); got != dbPath {
		t.Errorf("FindStateDB(ide) = %q, want %q", got, dbPath)
	}
	if got := FindIDEStateDB(); got != dbPath {
		t.Errorf("FindIDEStateDB() = %q, want %q", got, dbPath)
	}
}

func TestElectronUserDataDirsNotRelativeWhenEnvEmpty(t *testing.T) {
	clearPathEnvs(t)
	if runtime.GOOS == "windows" {
		t.Setenv("APPDATA", "")
		t.Setenv("USERPROFILE", "")
		t.Setenv("HOME", "")
		t.Setenv("HOMEDRIVE", "")
		t.Setenv("HOMEPATH", "")
	} else {
		t.Setenv("XDG_CONFIG_HOME", "")
		t.Setenv("HOME", "")
	}
	for _, d := range ElectronUserDataDirs() {
		if !filepath.IsAbs(d) {
			t.Errorf("ElectronUserDataDirs returned relative path %q", d)
		}
	}
}

func TestUniqueStrings(t *testing.T) {
	base := t.TempDir()
	a := filepath.Join(base, "dir")
	b := a + string(filepath.Separator)
	got := uniqueStrings([]string{"", "  ", a, b, filepath.Join(base, "other")})
	if len(got) != 2 {
		t.Fatalf("len(uniqueStrings) = %d, want 2 (%v)", len(got), got)
	}
}

func TestMatchEmail(t *testing.T) {
	if MatchEmail("Alice@Example.com", "") {
		t.Error("empty needle must not match")
	}
	if MatchEmail("Alice@Example.com", "   ") {
		t.Error("whitespace needle must not match")
	}
	if !MatchEmail("Alice@Example.com", "  alice ") {
		t.Error("expected trimmed case-insensitive substring match")
	}
	if MatchEmail("Alice@Example.com", "bob") {
		t.Error("unexpected match for bob")
	}
}
