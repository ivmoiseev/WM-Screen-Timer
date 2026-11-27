package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

var (
	createInstanceMutex = syscall.NewLazyDLL("kernel32.dll").NewProc("CreateMutexW")
	showMessageBox      = syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW")
	shellOpen           = syscall.NewLazyDLL("shell32.dll").NewProc("ShellExecuteW")
)

func instanceRecordPath() (string, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(cache, "WM-Screen-Timer-instance.json"), nil
}

func claimInstance(path string) (release func(), alreadyRunning bool, err error) {
	hash := sha256.Sum256([]byte(strings.ToLower(path)))
	name, _ := syscall.UTF16PtrFromString(fmt.Sprintf(`Global\WM.Screen.Timer.%x`, hash))
	handle, _, callErr := createInstanceMutex.Call(0, 0, uintptr(unsafe.Pointer(name)))
	if handle == 0 {
		return nil, false, callErr
	}
	if errors.Is(callErr, syscall.ERROR_ALREADY_EXISTS) {
		syscall.CloseHandle(syscall.Handle(handle))
		return nil, true, nil
	}
	return func() { syscall.CloseHandle(syscall.Handle(handle)) }, false, nil
}

func windowsPortUnavailable(err error) bool {
	const (
		wsaAccess       = syscall.Errno(10013)
		wsaAddressInUse = syscall.Errno(10048)
	)
	return errors.Is(err, wsaAddressInUse) || errors.Is(err, wsaAccess)
}

func showStartupError(message string) {
	title, _ := syscall.UTF16PtrFromString("WM Screen Timer")
	body, _ := syscall.UTF16PtrFromString(strings.ReplaceAll(message, "\x00", ""))
	showMessageBox.Call(0, uintptr(unsafe.Pointer(body)), uintptr(unsafe.Pointer(title)), 0x00010010)
}

func openPanel(address string) error {
	target, err := syscall.UTF16PtrFromString(address)
	if err != nil {
		return err
	}
	status, _, _ := shellOpen.Call(0, 0, uintptr(unsafe.Pointer(target)), 0, 0, 1)
	if status <= 32 {
		return fmt.Errorf("не удалось открыть браузер (код %d). Откройте %s вручную", status, address)
	}
	return nil
}
