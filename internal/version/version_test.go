package version

import "testing"

func TestVersionFormatting(t *testing.T) {
	origV, origC, origD := Version, Commit, BuildDate
	t.Cleanup(func() {
		Version, Commit, BuildDate = origV, origC, origD
	})

	Version, Commit, BuildDate = "dev", "none", "unknown"
	if got := String(); got != "dev" {
		t.Errorf("String() = %q, want %q", got, "dev")
	}
	if got := Detailed(); got != "dev" {
		t.Errorf("Detailed() = %q, want %q", got, "dev")
	}

	Version, Commit, BuildDate = "v1.0.0", "abc1234", "2026-12-09T10:00:00Z"
	if got := String(); got != "v1.0.0" {
		t.Errorf("String() = %q, want %q", got, "v1.0.0")
	}
	want := "v1.0.0 (commit abc1234, built 2026-12-09T10:00:00Z)"
	if got := Detailed(); got != want {
		t.Errorf("Detailed() = %q, want %q", got, want)
	}

	Version, Commit, BuildDate = "v1.0.0", "abc1234", "unknown"
	if got := Detailed(); got != "v1.0.0 (commit abc1234)" {
		t.Errorf("Detailed() commit-only = %q", got)
	}

	Version, Commit, BuildDate = "v1.0.0", "none", "2026-12-09T10:00:00Z"
	if got := Detailed(); got != "v1.0.0 (built 2026-12-09T10:00:00Z)" {
		t.Errorf("Detailed() date-only = %q", got)
	}
}
