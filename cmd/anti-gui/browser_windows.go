//go:build windows

package main

import (
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	procEnumWindows              = modUser32.NewProc("EnumWindows")
	procIsWindowVisible          = modUser32.NewProc("IsWindowVisible")
	procIsIconic                 = modUser32.NewProc("IsIconic")
	procGetWindow                = modUser32.NewProc("GetWindow")
	procGetClassNameW            = modUser32.NewProc("GetClassNameW")
	procGetWindowTextW           = modUser32.NewProc("GetWindowTextW")
	procShowWindow               = modUser32.NewProc("ShowWindow")
	procBringWindowToTop         = modUser32.NewProc("BringWindowToTop")
	procGetForegroundWindow      = modUser32.NewProc("GetForegroundWindow")
	procGetWindowThreadProcessId = modUser32.NewProc("GetWindowThreadProcessId")
	procAttachThreadInput        = modUser32.NewProc("AttachThreadInput")
	procAllowSetForegroundWindow = modUser32.NewProc("AllowSetForegroundWindow")
	procSwitchToThisWindow       = modUser32.NewProc("SwitchToThisWindow")
	procGetCurrentThreadId       = modKernel32.NewProc("GetCurrentThreadId")
)

const (
	gwOwner               = 4
	swShow                = 5
	swRestore             = 9
	asfwAny         uint32 = 0xFFFFFFFF
)

func findExistingWindowsAppWindow() windows.Handle {
	var found windows.Handle
	cb := syscall.NewCallback(func(hwnd uintptr, _ uintptr) uintptr {
		vis, _, _ := procIsWindowVisible.Call(hwnd)
		if vis == 0 {
			return 1
		}
		owner, _, _ := procGetWindow.Call(hwnd, gwOwner)
		if owner != 0 {
			return 1
		}
		var clsBuf [128]uint16
		cLen, _, _ := procGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&clsBuf[0])), uintptr(len(clsBuf)))
		if cLen == 0 {
			return 1
		}
		className := windows.UTF16ToString(clsBuf[:cLen])

		var titleBuf [128]uint16
		tLen, _, _ := procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&titleBuf[0])), uintptr(len(titleBuf)))
		if tLen == 0 {
			return 1
		}
		title := windows.UTF16ToString(titleBuf[:tLen])

		if isAntiAppWindow(className, title) {
			found = windows.Handle(hwnd)
			return 0
		}
		return 1
	})
	_, _, _ = procEnumWindows.Call(cb, 0)
	return found
}

func focusExistingWindowsAppWindow() bool {
	hwnd := findExistingWindowsAppWindow()
	if hwnd == 0 {
		return false
	}
	iconic, _, _ := procIsIconic.Call(uintptr(hwnd))
	if iconic != 0 {
		_, _, _ = procShowWindow.Call(uintptr(hwnd), swRestore)
	} else {
		_, _, _ = procShowWindow.Call(uintptr(hwnd), swShow)
	}
	_, _, _ = procAllowSetForegroundWindow.Call(uintptr(asfwAny))

	fg, _, _ := procGetForegroundWindow.Call()
	curTid, _, _ := procGetCurrentThreadId.Call()
	var fgTid uintptr
	if fg != 0 {
		fgTid, _, _ = procGetWindowThreadProcessId.Call(fg, 0)
	}
	attached := false
	if fgTid != 0 && curTid != 0 && fgTid != curTid {
		ok, _, _ := procAttachThreadInput.Call(curTid, fgTid, 1)
		attached = ok != 0
	}
	_, _, _ = procBringWindowToTop.Call(uintptr(hwnd))
	_, _, _ = procSetForegroundWindow.Call(uintptr(hwnd))
	if attached {
		_, _, _ = procAttachThreadInput.Call(curTid, fgTid, 0)
	}

	afterFg, _, _ := procGetForegroundWindow.Call()
	if afterFg != uintptr(hwnd) {
		_, _, _ = procSwitchToThisWindow.Call(uintptr(hwnd), 1)
	}
	return true
}
