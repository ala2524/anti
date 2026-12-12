//go:build !windows

package crypto

import "os"

// RestrictOwnerOnly tightens file permissions to 0600 on Unix systems.
func RestrictOwnerOnly(path string) error {
	return os.Chmod(path, 0o600)
}
