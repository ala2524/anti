package main

import (
	"bytes"
	"os"
	"strings"
	"testing"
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
