//go:build !windows

package main

import (
	"fmt"
	"os"
)

func pathInstallSupported() bool {
	return false
}

func isDirInUserPath(dir string) bool {
	return pathContainsDir(os.Getenv("PATH"), dir, false)
}

func installDirToUserPath(dir string) (bool, error) {
	return false, fmt.Errorf("otomatik PATH kurulumu yalnızca Windows'ta desteklenir; lütfen %s dizinini kabuk PATH ayarınıza ekleyin", dir)
}

func removeDirFromUserPath(dir string) (bool, error) {
	return false, fmt.Errorf("otomatik PATH kaldırma yalnızca Windows'ta desteklenir; lütfen %s dizinini kabuk PATH ayarınızdan kaldırın", dir)
}
