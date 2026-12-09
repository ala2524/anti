package process

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/ala2524/anti/internal/target"
)

func TestExtractCommandPathWithSpaces(t *testing.T) {
	tmp := t.TempDir()
	appBin := filepath.Join(tmp, "Antigravity IDE.app", "Contents", "MacOS", "Electron")
	if err := os.MkdirAll(filepath.Dir(appBin), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(appBin, []byte("bin"), 0o755); err != nil {
		t.Fatal(err)
	}

	cmdline := appBin + " --type=renderer --enable-crashpad"
	got := extractCommandPath(cmdline, fileExists)
	if got != appBin {
		t.Errorf("extractCommandPath = %q, want %q", got, appBin)
	}

	quoted := `"` + appBin + `" --no-sandbox`
	if got := extractCommandPath(quoted, fileExists); got != appBin {
		t.Errorf("quoted extractCommandPath = %q, want %q", got, appBin)
	}
}

func TestParsePSOutput(t *testing.T) {
	tmp := t.TempDir()
	appBin := filepath.Join(tmp, "Antigravity IDE.app", "Contents", "MacOS", "Electron")
	if err := os.MkdirAll(filepath.Dir(appBin), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(appBin, []byte("bin"), 0o755); err != nil {
		t.Fatal(err)
	}

	ps := "  101     1 " + appBin + " --enable-features=Wayland\n" +
		"  202   101 vim Antigravity IDE notes.md\n" +
		"invalid line\n"
	procs := parsePSOutput(ps)
	if len(procs) != 2 {
		t.Fatalf("got %d procs, want 2: %+v", len(procs), procs)
	}
	if procs[0].pid != 101 || procs[0].ppid != 1 || procs[0].exePath != appBin {
		t.Errorf("proc[0] = %+v", procs[0])
	}
	if procs[1].pid != 202 || procs[1].exePath != "vim" {
		t.Errorf("proc[1] = %+v", procs[1])
	}
}

func TestIsIDEProcessSafety(t *testing.T) {
	cases := []struct {
		name string
		proc procInfo
		goos string
		want bool
	}{
		{
			name: "self pid excluded",
			proc: procInfo{pid: 100, ppid: 1, exePath: "/usr/bin/antigravity-ide"},
			goos: "linux",
			want: false,
		},
		{
			name: "parent pid excluded",
			proc: procInfo{pid: 50, ppid: 1, exePath: "/usr/bin/antigravity-ide"},
			goos: "linux",
			want: false,
		},
		{
			name: "unrelated vim editing Antigravity IDE doc",
			proc: procInfo{pid: 200, ppid: 1, exePath: "/usr/bin/vim", cmdline: "/usr/bin/vim Antigravity IDE.md"},
			goos: "linux",
			want: false,
		},
		{
			name: "unrelated electron app",
			proc: procInfo{pid: 201, ppid: 1, exePath: "/Applications/Slack.app/Contents/MacOS/Electron"},
			goos: "darwin",
			want: false,
		},
		{
			name: "Antigravity Manager excluded",
			proc: procInfo{pid: 202, ppid: 1, exePath: "/Applications/Antigravity Manager.app/Contents/MacOS/Electron"},
			goos: "darwin",
			want: false,
		},
		{
			name: "anti excluded",
			proc: procInfo{pid: 203, ppid: 1, exePath: "/usr/local/bin/anti"},
			goos: "linux",
			want: false,
		},
		{
			name: "anti windows release binary excluded",
			proc: procInfo{pid: 205, ppid: 1, exePath: `C:\bin\anti-windows-amd64.exe`},
			goos: "windows",
			want: false,
		},
		{
			name: "agyred excluded",
			proc: procInfo{pid: 206, ppid: 1, exePath: "/usr/local/bin/agyred"},
			goos: "linux",
			want: false,
		},
		{
			name: "agm excluded",
			proc: procInfo{pid: 207, ppid: 1, exePath: "/usr/local/bin/agm"},
			goos: "linux",
			want: false,
		},
		{
			name: "agy CLI excluded",
			proc: procInfo{pid: 204, ppid: 1, exePath: "/usr/local/bin/agy"},
			goos: "linux",
			want: false,
		},
		{
			name: "darwin Antigravity IDE app",
			proc: procInfo{pid: 300, ppid: 1, exePath: "/Applications/Antigravity IDE.app/Contents/MacOS/Electron"},
			goos: "darwin",
			want: true,
		},
		{
			name: "darwin Antigravity app",
			proc: procInfo{pid: 301, ppid: 1, exePath: "/Applications/Antigravity.app/Contents/MacOS/Antigravity"},
			goos: "darwin",
			want: true,
		},
		{
			name: "linux antigravity-ide",
			proc: procInfo{pid: 302, ppid: 1, exePath: "/usr/bin/antigravity-ide"},
			goos: "linux",
			want: true,
		},
		{
			name: "windows Antigravity IDE.exe",
			proc: procInfo{pid: 303, ppid: 1, exePath: `C:\Users\u\AppData\Local\Programs\Antigravity IDE\Antigravity IDE.exe`},
			goos: "windows",
			want: true,
		},
		{
			name: "windows Antigravity.exe",
			proc: procInfo{pid: 304, ppid: 1, exePath: `C:\Users\u\AppData\Local\Programs\Antigravity\Antigravity.exe`},
			goos: "windows",
			want: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := isIDEProcess(tc.proc, 100, 50, tc.goos)
			if got != tc.want {
				t.Errorf("isIDEProcess(%+v, %s) = %v, want %v", tc.proc, tc.goos, got, tc.want)
			}
		})
	}
}

func TestIsElectronHelperAndMacBundle(t *testing.T) {
	if !isElectronHelper("/Applications/Antigravity.app/Contents/Frameworks/Antigravity Helper (Renderer).app/Contents/MacOS/Antigravity Helper (Renderer)", "") {
		t.Error("expected macOS Helper app to be detected as helper")
	}
	if !isElectronHelper("/usr/share/antigravity/antigravity", "/usr/share/antigravity/antigravity --type=renderer") {
		t.Error("expected --type=renderer to be detected as helper")
	}
	if isElectronHelper("/Applications/Antigravity IDE.app/Contents/MacOS/Electron", "/Applications/Antigravity IDE.app/Contents/MacOS/Electron") {
		t.Error("main Electron binary must not be classified as helper")
	}

	wantBundle := filepath.FromSlash("/Applications/Antigravity IDE.app")
	if got := macAppBundlePath("/Applications/Antigravity IDE.app/Contents/MacOS/Electron"); got != wantBundle {
		t.Errorf("macAppBundlePath = %q, want %q", got, wantBundle)
	}
	if got := macAppBundlePath("/usr/bin/antigravity-ide"); got != "" {
		t.Errorf("macAppBundlePath on non-bundle = %q, want empty", got)
	}
}

func TestSwitchFlowValidationAndAgy(t *testing.T) {
	if err := SwitchFlow(SwitchOptions{Target: target.All}); err == nil {
		t.Error("expected error for target.All")
	}
	if err := SwitchFlow(SwitchOptions{Target: target.Target("unknown")}); err == nil {
		t.Error("expected error for unknown target")
	}
	if err := SwitchFlow(SwitchOptions{Target: target.Agy}); err == nil {
		t.Error("expected error when Inject is nil for Agy")
	}

	called := false
	if err := SwitchFlow(SwitchOptions{
		Target: target.Agy,
		Inject: func() error {
			called = true
			return nil
		},
	}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !called {
		t.Error("expected Inject to be called")
	}

	sentinel := errors.New("inject failed")
	if err := SwitchFlow(SwitchOptions{
		Target: target.Agy,
		Inject: func() error { return sentinel },
	}); !errors.Is(err, sentinel) {
		t.Errorf("got %v, want %v", err, sentinel)
	}
}

func TestGetIDEStatusSafe(t *testing.T) {
	st := GetIDEStatus()
	if st.ProcessCount < 0 {
		t.Fatalf("invalid process count: %d", st.ProcessCount)
	}
	if st.Running && st.ProcessCount == 0 {
		t.Fatalf("running=true must have ProcessCount > 0")
	}
	if (st.Running || st.ExePath != "") && !st.Available {
		t.Fatalf("expected Available=true when running or ExePath non-empty: %+v", st)
	}
}
