package paths

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func clearPathEnvs(t *testing.T) {
	t.Helper()
	SetDataDirOverride("")
	SetPortableOverride(false)
	origExe := executablePathFunc
	t.Cleanup(func() {
		SetDataDirOverride("")
		SetPortableOverride(false)
		executablePathFunc = origExe
	})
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

func setFakeExeDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	exeName := "anti"
	if runtime.GOOS == "windows" {
		exeName = "anti.exe"
	}
	fakeExe := filepath.Join(dir, exeName)
	executablePathFunc = func() (string, error) {
		return fakeExe, nil
	}
	return dir
}

func TestPortableMarkerAndDataAutoDetection(t *testing.T) {
	// 1) anti.portable marker file -> <exe_dir>/data
	clearPathEnvs(t)
	exeDir := setFakeExeDir(t)
	if IsPortable() {
		t.Fatal("expected IsPortable() false in empty exe dir")
	}
	if got := PortableRootDir(); got != exeDir {
		t.Fatalf("PortableRootDir() = %q, want %q", got, exeDir)
	}
	if got := PortableConfigPath(); got != filepath.Join(exeDir, PortableConfigFile) {
		t.Fatalf("PortableConfigPath() = %q, want %q", got, filepath.Join(exeDir, PortableConfigFile))
	}
	if err := os.WriteFile(filepath.Join(exeDir, PortableMarkerFile), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if !IsPortable() {
		t.Fatal("expected IsPortable() true with anti.portable")
	}
	wantData := filepath.Join(exeDir, "data")
	if got := AgentDir(); got != wantData {
		t.Fatalf("AgentDir() = %q, want %q", got, wantData)
	}

	// 2) data/cloud_accounts.db auto-detection
	clearPathEnvs(t)
	exeDir = setFakeExeDir(t)
	dataDir := filepath.Join(exeDir, "data")
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, DBName), []byte("db"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !IsPortable() || AgentDir() != dataDir {
		t.Fatalf("expected portable %q via data/cloud_accounts.db, got (%v, %q)", dataDir, IsPortable(), AgentDir())
	}

	// 3) data/.mk auto-detection
	clearPathEnvs(t)
	exeDir = setFakeExeDir(t)
	dataDir = filepath.Join(exeDir, "data")
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, MasterKeyFile), []byte("00"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !IsPortable() || AgentDir() != dataDir {
		t.Fatalf("expected portable %q via data/.mk, got (%v, %q)", dataDir, IsPortable(), AgentDir())
	}

	// 4) <exe_dir>/cloud_accounts.db auto-detection -> <exe_dir>
	clearPathEnvs(t)
	exeDir = setFakeExeDir(t)
	if err := os.WriteFile(filepath.Join(exeDir, DBName), []byte("db"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !IsPortable() || AgentDir() != exeDir {
		t.Fatalf("expected portable %q via exe_dir/cloud_accounts.db, got (%v, %q)", exeDir, IsPortable(), AgentDir())
	}
}

func TestPortableConfigJSON(t *testing.T) {
	// Custom relative data_dir
	clearPathEnvs(t)
	exeDir := setFakeExeDir(t)
	if err := os.WriteFile(filepath.Join(exeDir, PortableConfigFile), []byte(`{"portable": true, "data_dir": "custom_data"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if !IsPortable() {
		t.Fatal("expected IsPortable() true")
	}
	if got := AgentDir(); got != filepath.Join(exeDir, "custom_data") {
		t.Fatalf("AgentDir() = %q, want %q", got, filepath.Join(exeDir, "custom_data"))
	}

	// Default data_dir when omitted
	clearPathEnvs(t)
	exeDir = setFakeExeDir(t)
	if err := os.WriteFile(filepath.Join(exeDir, PortableConfigFile), []byte(`{"portable": true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if !IsPortable() || AgentDir() != filepath.Join(exeDir, "data") {
		t.Fatalf("got (%v, %q), want (true, %q)", IsPortable(), AgentDir(), filepath.Join(exeDir, "data"))
	}

	// Absolute data_dir with omitted portable field
	clearPathEnvs(t)
	exeDir = setFakeExeDir(t)
	absTarget := filepath.Join(t.TempDir(), "abs-portable")
	cfgJSON := `{"data_dir": ` + `"` + filepath.ToSlash(absTarget) + `"}`
	if err := os.WriteFile(filepath.Join(exeDir, PortableConfigFile), []byte(cfgJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	if !IsPortable() || AgentDir() != absTarget {
		t.Fatalf("got (%v, %q), want (true, %q)", IsPortable(), AgentDir(), absTarget)
	}

	// portable: false disables auto-portable even if anti.portable and data/ exist
	clearPathEnvs(t)
	exeDir = setFakeExeDir(t)
	homeDir := t.TempDir()
	t.Setenv("HOME", homeDir)
	t.Setenv("USERPROFILE", homeDir)
	if err := os.WriteFile(filepath.Join(exeDir, PortableMarkerFile), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(exeDir, PortableConfigFile), []byte(`{"portable": false}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if IsPortable() {
		t.Fatal("expected IsPortable() false when portable: false in anti-config.json")
	}
	wantHome := filepath.Join(homeDir, ".antigravity-agent")
	if got := AgentDir(); got != wantHome {
		t.Fatalf("AgentDir() = %q, want %q", got, wantHome)
	}
}

func TestPortableAndDataDirCLIPrecedence(t *testing.T) {
	clearPathEnvs(t)
	exeDir := setFakeExeDir(t)
	if err := os.WriteFile(filepath.Join(exeDir, PortableConfigFile), []byte(`{"portable": false, "data_dir": "portdata"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	// 3) --portable overrides portable: false and uses config data_dir
	SetPortableOverride(true)
	if !IsPortable() {
		t.Fatal("expected IsPortable() true when --portable override is set")
	}
	if got := AgentDir(); got != filepath.Join(exeDir, "portdata") {
		t.Fatalf("AgentDir() with --portable = %q, want %q", got, filepath.Join(exeDir, "portdata"))
	}

	// 2) Env var beats --portable
	envDir := filepath.Join(t.TempDir(), "env-dir")
	t.Setenv("ANTI_DATA_DIR", envDir)
	if IsPortable() {
		t.Fatal("expected IsPortable() false when ANTI_DATA_DIR is set")
	}
	if got := AgentDir(); got != envDir {
		t.Fatalf("AgentDir() with ANTI_DATA_DIR = %q, want %q", got, envDir)
	}

	// 1) --data-dir beats env var and --portable
	cliDir := filepath.Join(t.TempDir(), "cli-dir")
	SetDataDirOverride(cliDir)
	if IsPortable() {
		t.Fatal("expected IsPortable() false when --data-dir is set")
	}
	if got := AgentDir(); got != cliDir {
		t.Fatalf("AgentDir() with --data-dir = %q, want %q", got, cliDir)
	}
}

func TestPortableAndDataDirStrictIsolation(t *testing.T) {
	clearPathEnvs(t)
	homeDir := t.TempDir()
	t.Setenv("HOME", homeDir)
	t.Setenv("USERPROFILE", homeDir)

	// Populate default ~/.antigravity-agent and legacy Electron dirs with DB and .mk
	defaultDir := filepath.Join(homeDir, ".antigravity-agent")
	if err := os.MkdirAll(defaultDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(defaultDir, DBName), []byte("home-db"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(defaultDir, MasterKeyFile), []byte("home-mk"), 0o600); err != nil {
		t.Fatal(err)
	}

	cfgBase := t.TempDir()
	switch runtime.GOOS {
	case "windows":
		t.Setenv("APPDATA", cfgBase)
	case "darwin":
		cfgBase = filepath.Join(homeDir, "Library", "Application Support")
	default:
		t.Setenv("XDG_CONFIG_HOME", cfgBase)
	}
	electronDir := filepath.Join(cfgBase, "Antigravity Manager")
	if err := os.MkdirAll(electronDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(electronDir, DBName), []byte("legacy-db"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(electronDir, MasterKeyFile), []byte("legacy-mk"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Case A: Auto-portable via anti.portable must not fall back
	exeDir := setFakeExeDir(t)
	if err := os.WriteFile(filepath.Join(exeDir, PortableMarkerFile), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := FindDBPath(); got != "" {
		t.Fatalf("portable FindDBPath() leaked %q", got)
	}
	if got := FindMasterKeyPath(); got != "" {
		t.Fatalf("portable FindMasterKeyPath() leaked %q", got)
	}

	// Once created in portable data dir, FindDBPath and FindMasterKeyPath return them
	portData := filepath.Join(exeDir, "data")
	if err := os.MkdirAll(portData, 0o700); err != nil {
		t.Fatal(err)
	}
	portDB := filepath.Join(portData, DBName)
	portMK := filepath.Join(portData, MasterKeyFile)
	if err := os.WriteFile(portDB, []byte("port-db"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(portMK, []byte("port-mk"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := FindDBPath(); got != portDB {
		t.Fatalf("portable FindDBPath() = %q, want %q", got, portDB)
	}
	if got := FindMasterKeyPath(); got != portMK {
		t.Fatalf("portable FindMasterKeyPath() = %q, want %q", got, portMK)
	}

	// Case B: --data-dir must not fall back to portable dir, ~/.antigravity-agent, or legacy Electron
	customDir := filepath.Join(t.TempDir(), "custom-cli")
	SetDataDirOverride(customDir)
	if got := FindDBPath(); got != "" {
		t.Fatalf("--data-dir FindDBPath() leaked %q", got)
	}
	if got := FindMasterKeyPath(); got != "" {
		t.Fatalf("--data-dir FindMasterKeyPath() leaked %q", got)
	}
}
