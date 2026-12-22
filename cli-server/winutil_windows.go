//go:build windows

package main

import (
	"os/exec"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	mbOK        = 0x00000000
	mbIconError = 0x00000010
	mbIconWarn  = 0x00000030
)

var (
	user32DLL            = windows.NewLazySystemDLL("user32.dll")
	procMessageBoxW      = user32DLL.NewProc("MessageBoxW")
	procGetDesktopWindow = user32DLL.NewProc("GetDesktopWindow")
)

// showErrorBox is used only for failures (install, clipboard, startup). The
// normal running state shows nothing except the tray icon.
func showErrorBox(title, text string) {
	showMessageBox(title, text, mbOK|mbIconError)
}

func showWarningBox(title, text string) {
	showMessageBox(title, text, mbOK|mbIconWarn)
}

func showMessageBox(title, text string, flags uintptr) {
	titlePtr, err := windows.UTF16PtrFromString(title)
	if err != nil {
		return
	}
	textPtr, err := windows.UTF16PtrFromString(text)
	if err != nil {
		return
	}
	_, _, _ = procMessageBoxW.Call(0, uintptr(unsafe.Pointer(textPtr)), uintptr(unsafe.Pointer(titlePtr)), flags)
}

// openWithShell asks the Windows shell to open a folder or file with its
// default action. The tray process itself has no console or main window.
func openWithShell(path string) error {
	verb, err := windows.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	file, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, verb, file, nil, nil, windows.SW_SHOWNORMAL)
}

func startNotepad(path string) error {
	cmd := exec.Command("notepad.exe", path)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
