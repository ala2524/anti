//go:build windows

package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	modKernel32 = windows.NewLazySystemDLL("kernel32.dll")
	modUser32   = windows.NewLazySystemDLL("user32.dll")
	modShell32  = windows.NewLazySystemDLL("shell32.dll")

	procGetModuleHandleW        = modKernel32.NewProc("GetModuleHandleW")
	procRegisterClassExW        = modUser32.NewProc("RegisterClassExW")
	procUnregisterClassW        = modUser32.NewProc("UnregisterClassW")
	procCreateWindowExW         = modUser32.NewProc("CreateWindowExW")
	procDestroyWindow           = modUser32.NewProc("DestroyWindow")
	procDefWindowProcW          = modUser32.NewProc("DefWindowProcW")
	procGetMessageW             = modUser32.NewProc("GetMessageW")
	procTranslateMessage        = modUser32.NewProc("TranslateMessage")
	procDispatchMessageW        = modUser32.NewProc("DispatchMessageW")
	procPostMessageW            = modUser32.NewProc("PostMessageW")
	procPostQuitMessage         = modUser32.NewProc("PostQuitMessage")
	procRegisterWindowMessageW  = modUser32.NewProc("RegisterWindowMessageW")
	procLoadIconW               = modUser32.NewProc("LoadIconW")
	procLoadCursorW             = modUser32.NewProc("LoadCursorW")
	procCreateIconFromResourceEx = modUser32.NewProc("CreateIconFromResourceEx")
	procDestroyIcon             = modUser32.NewProc("DestroyIcon")
	procCreatePopupMenu         = modUser32.NewProc("CreatePopupMenu")
	procAppendMenuW             = modUser32.NewProc("AppendMenuW")
	procSetMenuDefaultItem      = modUser32.NewProc("SetMenuDefaultItem")
	procTrackPopupMenu          = modUser32.NewProc("TrackPopupMenu")
	procDestroyMenu             = modUser32.NewProc("DestroyMenu")
	procSetForegroundWindow     = modUser32.NewProc("SetForegroundWindow")
	procGetCursorPos            = modUser32.NewProc("GetCursorPos")
	procShellNotifyIconW        = modShell32.NewProc("Shell_NotifyIconW")
)

const (
	wmDestroy     = 0x0002
	wmClose       = 0x0010
	wmUser        = 0x0400
	wmTrayIcon    = wmUser + 1
	wmTrayRefresh = wmUser + 2
	wmLButtonUp   = 0x0202
	wmLButtonDbl  = 0x0203
	wmRButtonUp   = 0x0205

	nimAdd    = 0x00000000
	nimModify = 0x00000001
	nimDelete = 0x00000002

	nifMessage = 0x00000001
	nifIcon    = 0x00000002
	nifTip     = 0x00000004

	mfString    = 0x00000000
	mfSeparator = 0x00000800
	tpmReturn   = 0x0100
	tpmRightBtn = 0x0002

	idiApplication = 32512
	idcArrow       = 32512
	lrDefaultColor = 0x00000000

	menuOpenUI      = 1001
	menuToggleProxy = 1002
	menuQuit        = 1003
)

type wndClassExW struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     windows.Handle
	HIcon         windows.Handle
	HCursor       windows.Handle
	HbrBackground windows.Handle
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       windows.Handle
}

type winPoint struct {
	X int32
	Y int32
}

type winMsg struct {
	HWnd    windows.Handle
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      winPoint
}

type notifyIconDataW struct {
	CbSize           uint32
	HWnd             windows.Handle
	UID              uint32
	UFlags           uint32
	UCallbackMessage uint32
	HIcon            windows.Handle
	SzTip            [128]uint16
	DwState          uint32
	DwStateMask      uint32
	SzInfo           [256]uint16
	UVersion         uint32
	SzInfoTitle      [64]uint16
	DwInfoFlags      uint32
	GuidItem         windows.GUID
	HBalloonIcon     windows.Handle
}

func traySupported() bool {
	return true
}

func acquireSingleInstance(dataDir string) (windows.Handle, bool, string) {
	namePtr, err := windows.UTF16PtrFromString(singleInstanceMutexName(dataDir))
	if err != nil {
		return 0, false, ""
	}
	h, err := windows.CreateMutex(nil, false, namePtr)
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		if h != 0 {
			_ = windows.CloseHandle(h)
		}
		existingURL := readInstanceURL(dataDir)
		if existingURL != "" && probeExistingGUI(existingURL) {
			return 0, true, existingURL
		}
		return 0, false, ""
	}
	if err != nil {
		return 0, false, ""
	}
	return h, false, ""
}

func releaseSingleInstance(h windows.Handle, dataDir string) {
	removeInstanceFile(dataDir)
	if h != 0 {
		_ = windows.CloseHandle(h)
	}
}

func probeExistingGUI(baseURL string) bool {
	client := &http.Client{Timeout: 600 * time.Millisecond}
	resp, err := client.Get(baseURL + "/api/info")
	if err != nil {
		return false
	}
	_ = resp.Body.Close()
	return resp.StatusCode >= 200 && resp.StatusCode < 500
}

type activeTrayState struct {
	opts             trayOptions
	hwnd             windows.Handle
	hIcon            windows.Handle
	customIconOwned  bool
	taskbarCreatedID uint32
}

var (
	trayStateMu sync.RWMutex
	trayStates  = map[uintptr]*activeTrayState{}
	traySeq     atomic.Uint64
)

func trayWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	trayStateMu.RLock()
	st := trayStates[hwnd]
	trayStateMu.RUnlock()

	if st == nil {
		r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
		return r
	}

	switch {
	case msg == st.taskbarCreatedID && st.taskbarCreatedID != 0:
		st.applyNotifyIcon(nimAdd)
		return 0
	case msg == wmTrayRefresh:
		st.applyNotifyIcon(nimModify)
		return 0
	case msg == wmTrayIcon:
		switch uint32(lParam) {
		case wmLButtonUp, wmLButtonDbl:
			if st.opts.OnOpenUI != nil {
				go st.opts.OnOpenUI()
			}
		case wmRButtonUp:
			st.showContextMenu()
		}
		return 0
	case msg == wmClose:
		_, _, _ = procDestroyWindow.Call(hwnd)
		return 0
	case msg == wmDestroy:
		st.applyNotifyIcon(nimDelete)
		_, _, _ = procPostQuitMessage.Call(0)
		return 0
	default:
		r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
		return r
	}
}

func (st *activeTrayState) applyNotifyIcon(action uint32) {
	var nid notifyIconDataW
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	nid.HWnd = st.hwnd
	nid.UID = 1
	if action != nimDelete {
		nid.UFlags = nifMessage | nifIcon | nifTip
		nid.UCallbackMessage = wmTrayIcon
		nid.HIcon = st.hIcon
		running := false
		if st.opts.IsProxyRunning != nil {
			running = st.opts.IsProxyRunning()
		}
		port := 20128
		if st.opts.ProxyPort != nil {
			if p := st.opts.ProxyPort(); p > 0 {
				port = p
			}
		}
		tipUTF16, _ := windows.UTF16FromString(formatTrayTooltip(running, port))
		copy(nid.SzTip[:len(nid.SzTip)-1], tipUTF16)
	}
	_, _, _ = procShellNotifyIconW.Call(uintptr(action), uintptr(unsafe.Pointer(&nid)))
}

func (st *activeTrayState) showContextMenu() {
	hMenu, _, _ := procCreatePopupMenu.Call()
	if hMenu == 0 {
		return
	}
	defer func() { _, _, _ = procDestroyMenu.Call(hMenu) }()

	openLabel, _ := windows.UTF16PtrFromString("Paneli Aç")
	_, _, _ = procAppendMenuW.Call(hMenu, mfString, menuOpenUI, uintptr(unsafe.Pointer(openLabel)))
	_, _, _ = procSetMenuDefaultItem.Call(hMenu, menuOpenUI, 0)
	_, _, _ = procAppendMenuW.Call(hMenu, mfSeparator, 0, 0)

	running := st.opts.IsProxyRunning != nil && st.opts.IsProxyRunning()
	port := 20128
	if st.opts.ProxyPort != nil {
		if p := st.opts.ProxyPort(); p > 0 {
			port = p
		}
	}
	proxyText := fmt.Sprintf("API Proxy Başlat (:%d)", port)
	if running {
		proxyText = fmt.Sprintf("API Proxy Durdur (:%d)", port)
	}
	proxyLabel, _ := windows.UTF16PtrFromString(proxyText)
	_, _, _ = procAppendMenuW.Call(hMenu, mfString, menuToggleProxy, uintptr(unsafe.Pointer(proxyLabel)))
	_, _, _ = procAppendMenuW.Call(hMenu, mfSeparator, 0, 0)

	quitLabel, _ := windows.UTF16PtrFromString("Çıkış (Proxy + GUI Kapat)")
	_, _, _ = procAppendMenuW.Call(hMenu, mfString, menuQuit, uintptr(unsafe.Pointer(quitLabel)))

	var pt winPoint
	_, _, _ = procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	_, _, _ = procSetForegroundWindow.Call(uintptr(st.hwnd))
	cmd, _, _ := procTrackPopupMenu.Call(
		hMenu,
		tpmRightBtn|tpmReturn,
		uintptr(pt.X),
		uintptr(pt.Y),
		0,
		uintptr(st.hwnd),
		0,
	)
	switch cmd {
	case menuOpenUI:
		if st.opts.OnOpenUI != nil {
			go st.opts.OnOpenUI()
		}
	case menuToggleProxy:
		if st.opts.OnToggleProxy != nil {
			go func() {
				st.opts.OnToggleProxy()
				_, _, _ = procPostMessageW.Call(uintptr(st.hwnd), wmTrayRefresh, 0, 0)
			}()
		}
	case menuQuit:
		if st.opts.OnQuit != nil {
			go st.opts.OnQuit()
		}
	}
}

func loadTrayIcon() (windows.Handle, bool) {
	if frame := extractICOFrame(embeddedIconICO, 32); len(frame) > 0 {
		h, _, _ := procCreateIconFromResourceEx.Call(
			uintptr(unsafe.Pointer(&frame[0])),
			uintptr(len(frame)),
			1,          // TRUE = icon
			0x00030000, // standard Windows icon version
			32,
			32,
			lrDefaultColor,
		)
		if h != 0 {
			return windows.Handle(h), true
		}
	}
	h, _, _ := procLoadIconW.Call(0, idiApplication)
	return windows.Handle(h), false
}

var trayWndProcCallback = syscall.NewCallback(trayWndProc)

func startSystemTray(ctx context.Context, opts trayOptions) (func(), func()) {
	ready := make(chan windows.Handle, 1)
	done := make(chan struct{})

	go func() {
		defer close(done)
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		hInstRaw, _, _ := procGetModuleHandleW.Call(0)
		hInst := windows.Handle(hInstRaw)

		classNameStr := fmt.Sprintf("AntiTrayClass_%d", traySeq.Add(1))
		className, err := windows.UTF16PtrFromString(classNameStr)
		if err != nil {
			ready <- 0
			return
		}
		hIcon, owned := loadTrayIcon()
		hCursor, _, _ := procLoadCursorW.Call(0, idcArrow)

		wc := wndClassExW{
			CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
			LpfnWndProc:   trayWndProcCallback,
			HInstance:     hInst,
			HIcon:         hIcon,
			HCursor:       windows.Handle(hCursor),
			LpszClassName: className,
			HIconSm:       hIcon,
		}
		atom, _, _ := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
		if atom == 0 {
			if owned && hIcon != 0 {
				_, _, _ = procDestroyIcon.Call(uintptr(hIcon))
			}
			ready <- 0
			return
		}
		defer func() {
			_, _, _ = procUnregisterClassW.Call(uintptr(unsafe.Pointer(className)), uintptr(hInst))
		}()

		hwndRaw, _, _ := procCreateWindowExW.Call(
			0,
			uintptr(unsafe.Pointer(className)),
			uintptr(unsafe.Pointer(className)),
			0,
			0, 0, 0, 0,
			0, 0,
			uintptr(hInst),
			0,
		)
		if hwndRaw == 0 {
			if owned && hIcon != 0 {
				_, _, _ = procDestroyIcon.Call(uintptr(hIcon))
			}
			ready <- 0
			return
		}
		hwnd := windows.Handle(hwndRaw)
		tbStr, _ := windows.UTF16PtrFromString("TaskbarCreated")
		tbID, _, _ := procRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(tbStr)))

		st := &activeTrayState{
			opts:             opts,
			hwnd:             hwnd,
			hIcon:            hIcon,
			customIconOwned:  owned,
			taskbarCreatedID: uint32(tbID),
		}
		trayStateMu.Lock()
		trayStates[hwndRaw] = st
		trayStateMu.Unlock()
		defer func() {
			trayStateMu.Lock()
			delete(trayStates, hwndRaw)
			trayStateMu.Unlock()
			if st.customIconOwned && st.hIcon != 0 {
				_, _, _ = procDestroyIcon.Call(uintptr(st.hIcon))
			}
		}()

		st.applyNotifyIcon(nimAdd)
		ready <- hwnd

		go func() {
			<-ctx.Done()
			_, _, _ = procPostMessageW.Call(hwndRaw, wmClose, 0, 0)
		}()

		var msg winMsg
		for {
			ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
			if int32(ret) <= 0 {
				break
			}
			_, _, _ = procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
			_, _, _ = procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
		}
	}()

	hwnd := <-ready
	updateFn := func() {
		if hwnd != 0 {
			_, _, _ = procPostMessageW.Call(uintptr(hwnd), wmTrayRefresh, 0, 0)
		}
	}
	stopFn := func() {
		if hwnd != 0 {
			_, _, _ = procPostMessageW.Call(uintptr(hwnd), wmClose, 0, 0)
		}
		<-done
	}
	return updateFn, stopFn
}
