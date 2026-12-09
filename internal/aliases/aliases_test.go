package aliases

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func isolateAliasesDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("ANTI_DATA_DIR", dir)
	t.Setenv("AGYRED_DATA_DIR", "")
	t.Setenv("AGM_DATA_DIR", "")
	t.Setenv("ANTIGRAVITY_AGENT_DIR", "")
	return dir
}

func TestSetLoadResolveRemove(t *testing.T) {
	dir := isolateAliasesDir(t)

	if err := Set("work", "work@company.com"); err != nil {
		t.Fatalf("Set failed: %v", err)
	}
	if err := Set("  personal  ", "  me@gmail.com  "); err != nil {
		t.Fatalf("Set trimmed failed: %v", err)
	}

	m := Load()
	if m["work"] != "work@company.com" || m["personal"] != "me@gmail.com" {
		t.Fatalf("unexpected loaded aliases: %v", m)
	}

	if got := Resolve("work"); got != "work@company.com" {
		t.Errorf("Resolve(work) = %q", got)
	}
	if got := Resolve("  WORK  "); got != "work@company.com" {
		t.Errorf("case-insensitive Resolve = %q", got)
	}
	if got := Resolve("unknown@example.com"); got != "unknown@example.com" {
		t.Errorf("unmatched Resolve = %q", got)
	}

	if runtime.GOOS != "windows" {
		st, err := os.Stat(filepath.Join(dir, "aliases.json"))
		if err != nil {
			t.Fatalf("stat aliases.json: %v", err)
		}
		if perm := st.Mode().Perm(); perm != 0o600 {
			t.Errorf("aliases.json mode = %o, want 0600", perm)
		}
	}

	if !Remove("work") {
		t.Error("expected Remove(work) to return true")
	}
	if Remove("work") {
		t.Error("expected second Remove(work) to return false")
	}
	if Remove("") {
		t.Error("expected Remove(\"\") to return false")
	}
}

func TestSetValidation(t *testing.T) {
	isolateAliasesDir(t)

	for _, tc := range []struct {
		name, email string
	}{
		{"", "a@b.com"},
		{"   ", "a@b.com"},
		{"has space", "a@b.com"},
		{"work", ""},
		{"work", "   "},
		{"same@x.com", "SAME@x.com"},
	} {
		if err := Set(tc.name, tc.email); err == nil {
			t.Errorf("expected Set(%q, %q) to fail", tc.name, tc.email)
		}
	}
}

func TestResolveCycleAndBOM(t *testing.T) {
	dir := isolateAliasesDir(t)

	// Write aliases.json with UTF-8 BOM and chained + cyclic entries
	raw := "\uFEFF" + `{
  "a": "b",
  "b": "target@example.com",
  "c1": "c2",
  "c2": "c1",
  "": "ignored"
}`
	if err := os.WriteFile(filepath.Join(dir, "aliases.json"), []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}

	m := Load()
	if _, hasEmpty := m[""]; hasEmpty {
		t.Error("expected empty alias key to be filtered")
	}
	if got := Resolve("a"); got != "target@example.com" {
		t.Errorf("chained Resolve(a) = %q, want target@example.com", got)
	}
	// Cycle must terminate cleanly without hanging
	if got := Resolve("c1"); got != "c1" && got != "c2" {
		t.Errorf("cyclic Resolve(c1) = %q", got)
	}
}

func TestSaveNilWritesValidJSON(t *testing.T) {
	isolateAliasesDir(t)
	if err := Save(nil); err != nil {
		t.Fatalf("Save(nil) failed: %v", err)
	}
	m := Load()
	if len(m) != 0 {
		t.Errorf("expected empty map, got %v", m)
	}
}
