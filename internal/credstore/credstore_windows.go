//go:build windows

package credstore

import (
	"errors"
	"fmt"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	credTypeGeneric         uint32 = 1
	credPersistLocalMachine uint32 = 2
	errNotFound             windows.Errno = 1168
)

type winCredential struct {
	Flags              uint32
	Type               uint32
	TargetName         *uint16
	Comment            *uint16
	LastWritten        windows.Filetime
	CredentialBlobSize uint32
	CredentialBlob     *byte
	Persist            uint32
	AttributeCount     uint32
	Attributes         uintptr
	TargetAlias        *uint16
	UserName           *uint16
}

var (
	advapi32       = windows.NewLazySystemDLL("advapi32.dll")
	procCredWriteW = advapi32.NewProc("CredWriteW")
	procCredReadW  = advapi32.NewProc("CredReadW")
	procCredDeleteW = advapi32.NewProc("CredDeleteW")
	procCredFree   = advapi32.NewProc("CredFree")
)

func writeWindowsCredential(payload string) error {
	return writeWindowsCredentialTarget(nativeTarget, accountName, payload)
}

func writeWindowsCredentialTarget(target, user, payload string) error {
	targetPtr, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return fmt.Errorf("CredWrite target: %w", err)
	}
	userPtr, err := windows.UTF16PtrFromString(user)
	if err != nil {
		return fmt.Errorf("CredWrite user: %w", err)
	}
	blob := []byte(payload)
	var blobPtr *byte
	if len(blob) > 0 {
		blobPtr = &blob[0]
	}

	cred := winCredential{
		Type:               credTypeGeneric,
		TargetName:         targetPtr,
		UserName:           userPtr,
		CredentialBlobSize: uint32(len(blob)),
		CredentialBlob:     blobPtr,
		Persist:            credPersistLocalMachine,
	}

	r, _, callErr := procCredWriteW.Call(uintptr(unsafe.Pointer(&cred)), 0)
	if r == 0 {
		// Preserve previous credential in memory so we can restore it if the retry fails.
		prevPayload, prevErr := readWindowsCredentialTarget(target)
		_, _, _ = procCredDeleteW.Call(uintptr(unsafe.Pointer(targetPtr)), uintptr(credTypeGeneric), 0)
		r, _, callErr = procCredWriteW.Call(uintptr(unsafe.Pointer(&cred)), 0)
		if r == 0 && prevErr == nil && prevPayload != "" {
			prevBlob := []byte(prevPayload)
			prevCred := winCredential{
				Type:               credTypeGeneric,
				TargetName:         targetPtr,
				UserName:           userPtr,
				CredentialBlobSize: uint32(len(prevBlob)),
				CredentialBlob:     &prevBlob[0],
				Persist:            credPersistLocalMachine,
			}
			_, _, _ = procCredWriteW.Call(uintptr(unsafe.Pointer(&prevCred)), 0)
			runtime.KeepAlive(prevBlob)
			runtime.KeepAlive(&prevCred)
		}
	}
	runtime.KeepAlive(targetPtr)
	runtime.KeepAlive(userPtr)
	runtime.KeepAlive(blob)
	runtime.KeepAlive(&cred)
	if r == 0 {
		return fmt.Errorf("CredWrite: %w", callErr)
	}
	return nil
}

func readWindowsCredential() (string, error) {
	raw, err := readWindowsCredentialTarget(nativeTarget)
	if err != nil && errors.Is(err, errNotFound) {
		if legacy, legacyErr := readWindowsCredentialTarget(legacyNativeTarget); legacyErr == nil {
			return legacy, nil
		}
	}
	return raw, err
}

func readWindowsCredentialTarget(target string) (string, error) {
	targetPtr, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return "", fmt.Errorf("CredRead target: %w", err)
	}
	var credPtr *winCredential
	r, _, callErr := procCredReadW.Call(
		uintptr(unsafe.Pointer(targetPtr)),
		uintptr(credTypeGeneric),
		0,
		uintptr(unsafe.Pointer(&credPtr)),
	)
	if r == 0 {
		return "", fmt.Errorf("CredRead(%s): %w", target, callErr)
	}
	defer procCredFree.Call(uintptr(unsafe.Pointer(credPtr)))

	if credPtr == nil || credPtr.CredentialBlobSize == 0 || credPtr.CredentialBlob == nil {
		return "", fmt.Errorf("CredRead(%s): empty credential blob", target)
	}
	blob := unsafe.Slice(credPtr.CredentialBlob, credPtr.CredentialBlobSize)
	copied := make([]byte, len(blob))
	copy(copied, blob)
	decoded := decodeCredentialBlob(copied)
	if decoded == "" {
		return "", fmt.Errorf("CredRead(%s): empty credential payload", target)
	}
	return decoded, nil
}

func deleteWindowsCredentialTarget(target string) error {
	targetPtr, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	r, _, callErr := procCredDeleteW.Call(uintptr(unsafe.Pointer(targetPtr)), uintptr(credTypeGeneric), 0)
	if r == 0 {
		return callErr
	}
	return nil
}
