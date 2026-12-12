package main

import (
	"crypto/sha256"
	_ "embed"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

//go:embed icon.ico
var embeddedIconICO []byte

type trayOptions struct {
	UIURL          string
	IsProxyRunning func() bool
	ProxyPort      func() int
	OnOpenUI       func()
	OnToggleProxy  func()
	OnQuit         func()
}

type guiInstanceMeta struct {
	PID       int    `json:"pid"`
	URL       string `json:"url"`
	StartedAt int64  `json:"started_at"`
}

func formatTrayTooltip(proxyRunning bool, port int) string {
	if proxyRunning {
		if port <= 0 {
			port = 20128
		}
		return fmt.Sprintf("anti — API Proxy Açık (:%d)", port)
	}
	return "anti — API Proxy Kapalı (Tıklayarak aç / odakla)"
}

// extractICOFrame parses a multi-resolution Windows .ico container and returns
// the raw image payload (PNG or DIB) whose dimension is closest to preferredSize.
func extractICOFrame(ico []byte, preferredSize int) []byte {
	if len(ico) < 6 {
		return nil
	}
	reserved := binary.LittleEndian.Uint16(ico[0:2])
	imgType := binary.LittleEndian.Uint16(ico[2:4])
	count := int(binary.LittleEndian.Uint16(ico[4:6]))
	if reserved != 0 || imgType != 1 || count <= 0 || len(ico) < 6+count*16 {
		return nil
	}
	bestIdx := -1
	bestDiff := 1 << 30
	var bestOff, bestSize uint32
	for i := 0; i < count; i++ {
		entry := ico[6+i*16 : 6+(i+1)*16]
		w := int(entry[0])
		if w == 0 {
			w = 256
		}
		bytesInRes := binary.LittleEndian.Uint32(entry[8:12])
		imageOffset := binary.LittleEndian.Uint32(entry[12:16])
		if bytesInRes == 0 || uint64(imageOffset)+uint64(bytesInRes) > uint64(len(ico)) {
			continue
		}
		diff := w - preferredSize
		if diff < 0 {
			diff = -diff
		}
		if bestIdx < 0 || diff < bestDiff {
			bestIdx = i
			bestDiff = diff
			bestOff = imageOffset
			bestSize = bytesInRes
		}
	}
	if bestIdx < 0 {
		return nil
	}
	frame := make([]byte, bestSize)
	copy(frame, ico[bestOff:bestOff+bestSize])
	return frame
}

func singleInstanceMutexName(dataDir string) string {
	clean := strings.ToLower(filepath.Clean(strings.TrimSpace(dataDir)))
	sum := sha256.Sum256([]byte(clean))
	return `Local\anti-gui-instance-` + hex.EncodeToString(sum[:8])
}

func instanceLockPath(dataDir string) string {
	if strings.TrimSpace(dataDir) == "" {
		return ""
	}
	return filepath.Join(dataDir, "gui.instance.json")
}

func writeInstanceFile(dataDir, uiURL string) {
	p := instanceLockPath(dataDir)
	if p == "" {
		return
	}
	meta := guiInstanceMeta{
		PID:       os.Getpid(),
		URL:       strings.TrimSpace(uiURL),
		StartedAt: time.Now().Unix(),
	}
	raw, err := json.Marshal(meta)
	if err != nil {
		return
	}
	_ = writeJSONFileAtomic(p, json.RawMessage(raw))
}

func readInstanceURL(dataDir string) string {
	p := instanceLockPath(dataDir)
	if p == "" {
		return ""
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	var meta guiInstanceMeta
	if json.Unmarshal(raw, &meta) != nil {
		return ""
	}
	return strings.TrimSpace(meta.URL)
}

func removeInstanceFile(dataDir string) {
	p := instanceLockPath(dataDir)
	if p == "" {
		return
	}
	_ = os.Remove(p)
}
