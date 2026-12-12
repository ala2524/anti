//go:build !windows

package main

import "context"

func traySupported() bool {
	return false
}

func acquireSingleInstance(dataDir string) (uintptr, bool, string) {
	return 0, false, ""
}

func releaseSingleInstance(h uintptr, dataDir string) {
	removeInstanceFile(dataDir)
}

func startSystemTray(_ context.Context, _ trayOptions) (func(), func()) {
	return func() {}, func() {}
}
