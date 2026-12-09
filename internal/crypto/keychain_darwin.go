//go:build darwin

package crypto

import (
	"context"
	"os/exec"
	"strings"
	"time"
)

func loadKeychainMasterKey() (MasterKey, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// keytar service/account used by src/shared/security/security.ts
	out, err := exec.CommandContext(
		ctx,
		"security", "find-generic-password",
		"-s", "AntigravityManager",
		"-a", "MasterKey",
		"-w",
	).Output()
	if err != nil {
		return nil, err
	}
	return parseHexKey(strings.TrimSpace(string(out)))
}
