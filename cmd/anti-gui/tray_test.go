package main

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"time"
)

func TestExtractICOFrameFormatTooltipAndInstanceFile(t *testing.T) {
	frame := extractICOFrame(embeddedIconICO, 32)
	if len(frame) < 8 {
		t.Fatalf("expected non-empty ICO frame, got len=%d", len(frame))
	}
	// scripts/gen-icon embeds PNG images inside icon.ico
	pngSig := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}
	if !bytes.HasPrefix(frame, pngSig) {
		t.Fatalf("expected PNG signature in extracted ICO frame, got %x", frame[:8])
	}
	if bad := extractICOFrame([]byte{1, 2, 3}, 32); bad != nil {
		t.Fatalf("expected nil for malformed ICO header, got len=%d", len(bad))
	}

	onTip := formatTrayTooltip(true, 20128)
	if !strings.Contains(onTip, "Açık") || !strings.Contains(onTip, "20128") {
		t.Fatalf("unexpected active tray tooltip: %q", onTip)
	}
	offTip := formatTrayTooltip(false, 0)
	if !strings.Contains(offTip, "Kapalı") {
		t.Fatalf("unexpected stopped tray tooltip: %q", offTip)
	}

	dir := t.TempDir()
	name1 := singleInstanceMutexName(dir)
	name2 := singleInstanceMutexName(dir + string(os.PathSeparator))
	if !strings.HasPrefix(name1, `Local\anti-gui-instance-`) || name1 != name2 {
		t.Fatalf("expected stable mutex name across equivalent paths, got %q vs %q", name1, name2)
	}

	writeInstanceFile(dir, "http://127.0.0.1:51234")
	if got := readInstanceURL(dir); got != "http://127.0.0.1:51234" {
		t.Fatalf("expected saved instance URL, got %q", got)
	}
	removeInstanceFile(dir)
	if got := readInstanceURL(dir); got != "" {
		t.Fatalf("expected empty URL after removeInstanceFile, got %q", got)
	}
}

func TestIsAntiAppWindow(t *testing.T) {
	if !isAntiAppWindow("Chrome_WidgetWin_1", "anti") {
		t.Fatalf("expected Chrome_WidgetWin_1 + 'anti' to match")
	}
	if !isAntiAppWindow(" chrome_widgetwin_1 ", " anti ") {
		t.Fatalf("expected case-insensitive trimmed match")
	}
	for _, tc := range [][2]string{
		{"Chrome_WidgetWin_1", "GitHub - ala2524/anti"},
		{"Chrome_WidgetWin_1", "anti - Microsoft Edge"},
		{"CabinetWClass", "anti"},
		{"Chrome_WidgetWin_1", ""},
	} {
		if isAntiAppWindow(tc[0], tc[1]) {
			t.Fatalf("did not expect (%q, %q) to match", tc[0], tc[1])
		}
	}
}

func TestOpenWindowsAppWindowFocusAndDebounce(t *testing.T) {
	origFocus := focusWindowFn
	origLaunch := launchWindowFn
	origNow := browserNowFn
	appWindowMu.Lock()
	origLast := lastAppWindowLaunch
	lastAppWindowLaunch = time.Time{}
	appWindowMu.Unlock()
	t.Cleanup(func() {
		focusWindowFn = origFocus
		launchWindowFn = origLaunch
		browserNowFn = origNow
		appWindowMu.Lock()
		lastAppWindowLaunch = origLast
		appWindowMu.Unlock()
	})

	now := time.Unix(1_760_000_000, 0)
	browserNowFn = func() time.Time { return now }

	windowExists := true
	launchCount := 0
	focusWindowFn = func() bool { return windowExists }
	launchWindowFn = func(url string) error {
		launchCount++
		return nil
	}

	// 1. Existing window found -> focus only, never launch a duplicate
	if err := openWindowsAppWindow("http://127.0.0.1:9999"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if launchCount != 0 {
		t.Fatalf("expected 0 launches when existing window focused, got %d", launchCount)
	}

	// 2. No window yet -> first call launches once, rapid 2nd click (200ms) is debounced
	windowExists = false
	if err := openWindowsAppWindow("http://127.0.0.1:9999"); err != nil {
		t.Fatalf("unexpected error on initial launch: %v", err)
	}
	if launchCount != 1 {
		t.Fatalf("expected 1 launch on first call, got %d", launchCount)
	}
	now = now.Add(200 * time.Millisecond)
	if err := openWindowsAppWindow("http://127.0.0.1:9999"); err != nil {
		t.Fatalf("unexpected error during debounce window: %v", err)
	}
	if launchCount != 1 {
		t.Fatalf("expected second click within debounce to be ignored, got %d launches", launchCount)
	}

	// 3. After cooldown (>2.5s), if window is still absent, launch succeeds again
	now = now.Add(3 * time.Second)
	if err := openWindowsAppWindow("http://127.0.0.1:9999"); err != nil {
		t.Fatalf("unexpected error after cooldown: %v", err)
	}
	if launchCount != 2 {
		t.Fatalf("expected launch after cooldown expired, got %d launches", launchCount)
	}
}
