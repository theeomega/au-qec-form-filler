//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

var (
	shell32       = syscall.NewLazyDLL("shell32.dll")
	shellExecuteW = shell32.NewProc("ShellExecuteW")
)

// openCaptchaPreview asks Windows to open the local HTML preview directly.
// Avoids spawning rundll32.exe, which antivirus products and Smart App Control
// often treat as suspicious.
func openCaptchaPreview(path string) bool {
	verb, err := syscall.UTF16PtrFromString("open")
	if err != nil {
		return false
	}
	file, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return false
	}
	result, _, _ := shellExecuteW.Call(
		0,
		uintptr(unsafe.Pointer(verb)),
		uintptr(unsafe.Pointer(file)),
		0,
		0,
		1, // SW_SHOWNORMAL
	)
	return result > 32
}
