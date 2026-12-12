//go:build !windows

package main

func focusExistingWindowsAppWindow() bool {
	return false
}
