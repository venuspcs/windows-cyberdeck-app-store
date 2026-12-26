//go:build windows

package main

import (
	"strings"
	"syscall"
	"unsafe"
)

var (
	user32                = syscall.NewLazyDLL("user32.dll")
	procEnumWindows       = user32.NewProc("EnumWindows")
	procIsWindowVisible   = user32.NewProc("IsWindowVisible")
	procGetWindowTextW    = user32.NewProc("GetWindowTextW")
	procGetWindowTextLenW = user32.NewProc("GetWindowTextLengthW")
	enumWindowsCallback   = syscall.NewCallback(enumWindowsProc)
	enumFound             bool
	enumPort              string
)

func enumWindowsProc(hwnd uintptr, _ uintptr) uintptr {
	if v, _, _ := procIsWindowVisible.Call(hwnd); v == 0 {
		return 1
	}
	n, _, _ := procGetWindowTextLenW.Call(hwnd)
	if n == 0 {
		return 1
	}
	buf := make([]uint16, n+1)
	procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), n+1)
	title := syscall.UTF16ToString(buf)
	// The app window shows the page title, or its address while the page is still loading.
	if strings.Contains(title, "Cyberdeck App Store for Windows") || (enumPort != "" && strings.HasPrefix(title, "127.0.0.1")) {
		enumFound = true
		return 0
	}
	return 1
}

// storeWindowVisible reports whether the store's app window is open on this desktop.
func storeWindowVisible(port string) bool {
	enumFound = false
	enumPort = port
	procEnumWindows.Call(enumWindowsCallback, 0)
	return enumFound
}
