//go:build windows

package main

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	mbOK        = 0x00000000
	mbIconError = 0x00000010
)

var (
	modKernel32Main      = windows.NewLazySystemDLL("kernel32.dll")
	procGetConsoleWindow = modKernel32Main.NewProc("GetConsoleWindow")

	modUser32Main   = windows.NewLazySystemDLL("user32.dll")
	procMessageBoxW = modUser32Main.NewProc("MessageBoxW")
)

func hasConsole() bool {
	if procGetConsoleWindow.Find() != nil {
		return false
	}
	hwnd, _, _ := procGetConsoleWindow.Call()
	return hwnd != 0
}

func showFatalError(err error, logPath string) {
	if err == nil || hasConsole() || procMessageBoxW.Find() != nil {
		return
	}
	msg := fmt.Sprintf("ondee failed to start:\n\n%v", err)
	if logPath != "" {
		msg += fmt.Sprintf("\n\nDetails were logged to:\n%s", logPath)
	}
	titlePtr, titleErr := windows.UTF16PtrFromString("ondee")
	msgPtr, msgErr := windows.UTF16PtrFromString(msg)
	if titleErr != nil || msgErr != nil {
		return
	}
	_, _, _ = procMessageBoxW.Call(
		0,
		uintptr(unsafe.Pointer(msgPtr)),
		uintptr(unsafe.Pointer(titlePtr)),
		uintptr(mbOK|mbIconError),
	)
}
