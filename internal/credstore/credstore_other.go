//go:build !windows

package credstore

import "fmt"

func writeWindowsCredential(string) error {
	return fmt.Errorf("windows credential store unsupported on this OS")
}

func readWindowsCredential() (string, error) {
	return "", fmt.Errorf("windows credential store unsupported on this OS")
}
