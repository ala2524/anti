//go:build windows

package main

import (
	"errors"
	"fmt"
	"os"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows/registry"
)

var (
	user32DLL             = syscall.NewLazyDLL("user32.dll")
	procSendMessageTimeout = user32DLL.NewProc("SendMessageTimeoutW")
)

const (
	hwndBroadcast  = 0xffff
	wmSettingChange = 0x001A
	smtoAbortIfHung = 0x0002
)

func pathInstallSupported() bool {
	return true
}

func readUserPathWindows() (string, uint32, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Environment`, registry.QUERY_VALUE)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return "", registry.EXPAND_SZ, nil
		}
		return "", 0, err
	}
	defer k.Close()

	val, valType, err := k.GetStringValue("Path")
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return "", registry.EXPAND_SZ, nil
		}
		return "", 0, err
	}
	if valType != registry.SZ && valType != registry.EXPAND_SZ {
		valType = registry.EXPAND_SZ
	}
	return val, valType, nil
}

func isDirInUserPath(dir string) bool {
	clean := normalizePathEntry(dir)
	if clean == "" {
		return false
	}
	userPath, _, err := readUserPathWindows()
	if err == nil && pathContainsDir(userPath, clean, true) {
		return true
	}
	return pathContainsDir(os.Getenv("PATH"), clean, true)
}

func installDirToUserPath(dir string) (bool, error) {
	clean := normalizePathEntry(dir)
	if clean == "" {
		return false, fmt.Errorf("hedef klasör boş")
	}

	cur, valType, err := readUserPathWindows()
	if err != nil {
		return false, fmt.Errorf("kullanıcı PATH okunamadı: %w", err)
	}

	next, changed := prependDirToPath(cur, clean, true)
	if !changed {
		return false, nil
	}

	k, _, err := registry.CreateKey(registry.CURRENT_USER, `Environment`, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return false, fmt.Errorf("kayıt defteri Environment açılamadı: %w", err)
	}
	defer k.Close()

	if valType == registry.SZ {
		err = k.SetStringValue("Path", next)
	} else {
		err = k.SetExpandStringValue("Path", next)
	}
	if err != nil {
		return false, fmt.Errorf("PATH yazılamadı: %w", err)
	}

	// Update current process PATH as well and broadcast WM_SETTINGCHANGE.
	if procPath, ok := prependDirToPath(os.Getenv("PATH"), clean, true); ok {
		_ = os.Setenv("PATH", procPath)
	}
	broadcastEnvChange()
	return true, nil
}

func removeDirFromUserPath(dir string) (bool, error) {
	clean := normalizePathEntry(dir)
	if clean == "" {
		return false, fmt.Errorf("hedef klasör boş")
	}

	cur, valType, err := readUserPathWindows()
	if err != nil {
		return false, fmt.Errorf("kullanıcı PATH okunamadı: %w", err)
	}

	next, changed := removeDirFromPath(cur, clean, true)
	if !changed {
		return false, nil
	}

	k, err := registry.OpenKey(registry.CURRENT_USER, `Environment`, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return false, fmt.Errorf("kayıt defteri Environment açılamadı: %w", err)
	}
	defer k.Close()

	if next == "" {
		if err := k.DeleteValue("Path"); err != nil && !errors.Is(err, registry.ErrNotExist) {
			return false, fmt.Errorf("PATH silinemedi: %w", err)
		}
	} else if valType == registry.SZ {
		if err := k.SetStringValue("Path", next); err != nil {
			return false, fmt.Errorf("PATH güncellenemedi: %w", err)
		}
	} else {
		if err := k.SetExpandStringValue("Path", next); err != nil {
			return false, fmt.Errorf("PATH güncellenemedi: %w", err)
		}
	}

	if procPath, ok := removeDirFromPath(os.Getenv("PATH"), clean, true); ok {
		_ = os.Setenv("PATH", procPath)
	}
	broadcastEnvChange()
	return true, nil
}

func broadcastEnvChange() {
	envPtr, err := syscall.UTF16PtrFromString("Environment")
	if err != nil {
		return
	}
	var result uintptr
	_, _, _ = procSendMessageTimeout.Call(
		hwndBroadcast,
		wmSettingChange,
		0,
		uintptr(unsafe.Pointer(envPtr)),
		smtoAbortIfHung,
		1500,
		uintptr(unsafe.Pointer(&result)),
	)
}
