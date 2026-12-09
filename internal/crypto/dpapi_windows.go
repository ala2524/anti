//go:build windows

package crypto

import (
	"fmt"
	"math"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	crypt32              = windows.NewLazySystemDLL("crypt32.dll")
	procCryptUnprotectData = crypt32.NewProc("CryptUnprotectData")
)

type dataBlob struct {
	cbData uint32
	pbData *byte
}

func dpapiUnprotect(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("empty DPAPI blob")
	}
	if uint64(len(data)) > math.MaxUint32 {
		return nil, fmt.Errorf("DPAPI blob too large")
	}

	var in, out dataBlob
	in.cbData = uint32(len(data))
	in.pbData = &data[0]

	r, _, err := procCryptUnprotectData.Call(
		uintptr(unsafe.Pointer(&in)),
		0, 0, 0, 0, 0,
		uintptr(unsafe.Pointer(&out)),
	)
	runtime.KeepAlive(data)
	runtime.KeepAlive(&in)
	if r == 0 {
		return nil, fmt.Errorf("CryptUnprotectData: %w", err)
	}
	if out.pbData != nil {
		defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.pbData)))
	}
	if out.cbData == 0 || out.pbData == nil {
		return []byte{}, nil
	}

	result := make([]byte, out.cbData)
	copy(result, unsafe.Slice(out.pbData, out.cbData))
	return result, nil
}
