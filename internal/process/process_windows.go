//go:build windows

package process

import (
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

func isCandidateIDEExeName(exeFile string) bool {
	base := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(exeFile), ".exe"))
	switch base {
	case "antigravity ide", "antigravityide", "antigravity", "electron":
		return true
	default:
		return false
	}
}

func listAllProcesses() ([]procInfo, error) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(snap)

	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	if err := windows.Process32First(snap, &entry); err != nil {
		return nil, err
	}

	var out []procInfo
	for {
		exe := windows.UTF16ToString(entry.ExeFile[:])
		if isCandidateIDEExeName(exe) {
			pid := int(entry.ProcessID)
			if full := queryProcessImagePath(entry.ProcessID); full != "" {
				exe = full
			}
			cmdline := exe
			if isIDEExecutable(exe, exe, "windows") {
				if fullCmd := queryProcessCommandLine(entry.ProcessID); fullCmd != "" {
					cmdline = fullCmd
				}
			}
			out = append(out, procInfo{
				pid:     pid,
				ppid:    int(entry.ParentProcessID),
				exePath: exe,
				cmdline: cmdline,
			})
		}
		if err := windows.Process32Next(snap, &entry); err != nil {
			break
		}
	}
	return out, nil
}

func queryProcessImagePath(pid uint32) string {
	if pid == 0 {
		return ""
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(h)

	buf := make([]uint16, 1024)
	size := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &size); err != nil {
		return ""
	}
	return windows.UTF16ToString(buf[:size])
}

func queryProcessCommandLine(pid uint32) string {
	if pid == 0 {
		return ""
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(h)

	bufSize := uint32(2048)
	buf := make([]byte, bufSize)
	var retLen uint32
	if err := windows.NtQueryInformationProcess(h, windows.ProcessCommandLineInformation, unsafe.Pointer(&buf[0]), bufSize, &retLen); err != nil {
		if retLen <= bufSize || retLen > 65536 {
			return ""
		}
		buf = make([]byte, retLen)
		if err := windows.NtQueryInformationProcess(h, windows.ProcessCommandLineInformation, unsafe.Pointer(&buf[0]), retLen, &retLen); err != nil {
			return ""
		}
	}
	us := (*windows.NTUnicodeString)(unsafe.Pointer(&buf[0]))
	if us.Length == 0 || us.Buffer == nil {
		return ""
	}
	return us.String()
}

func terminateProcessGraceful(pid int) error {
	cmd := exec.Command("taskkill", "/PID", strconv.Itoa(pid))
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Run()
}

func killProcessForce(pid int) error {
	cmd := exec.Command("taskkill", "/F", "/PID", strconv.Itoa(pid))
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Run()
}

func configureDetachedStart(cmd *exec.Cmd, exe string) {
	if exe != "" {
		cmd.Dir = filepath.Dir(exe)
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: windows.CREATE_NEW_PROCESS_GROUP,
	}
}
