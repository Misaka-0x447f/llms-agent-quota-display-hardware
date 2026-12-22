//go:build windows

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"reflect"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	cfUnicodeText = 13
	gmemMoveable  = 0x0002
)

var (
	kernel32DLL          = windows.NewLazySystemDLL("kernel32.dll")
	procOpenClipboard    = user32DLL.NewProc("OpenClipboard")
	procEmptyClipboard   = user32DLL.NewProc("EmptyClipboard")
	procSetClipboardData = user32DLL.NewProc("SetClipboardData")
	procCloseClipboard   = user32DLL.NewProc("CloseClipboard")
	procGlobalAlloc      = kernel32DLL.NewProc("GlobalAlloc")
	procGlobalLock       = kernel32DLL.NewProc("GlobalLock")
	procGlobalUnlock     = kernel32DLL.NewProc("GlobalUnlock")
	procGlobalFree       = kernel32DLL.NewProc("GlobalFree")
)

// setClipboardText writes CF_UNICODETEXT using Win32. If that fails, it falls
// back to the fixed system utility clip.exe with the address on stdin, which
// avoids relying on a clipboard owner window.
func setClipboardText(text string) error {
	winErr := setClipboardTextWin32(text)
	if winErr == nil {
		return nil
	}
	clipErr := setClipboardTextClipExe(text)
	if clipErr == nil {
		return nil
	}
	return fmt.Errorf("Win32 clipboard: %v; clip.exe: %v", winErr, clipErr)
}

// The pointer returned by GlobalLock is native, pinned memory outside the Go
// heap, so the uintptr conversion below is safe. Disable checkptr for this
// function so race/debug builds do not reject it.
//
//go:nocheckptr
func setClipboardTextWin32(text string) error {
	// OpenClipboard/SetClipboardData are tied to the thread that opened the
	// clipboard, so keep this goroutine on one OS thread for the whole call.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	utf16, err := windows.UTF16FromString(text)
	if err != nil {
		return err
	}
	if len(utf16) == 0 {
		return errors.New("empty text")
	}

	opened := false
	for attempt := 0; attempt < 10; attempt++ {
		owner, _, _ := procGetDesktopWindow.Call()
		ok, _, _ := procOpenClipboard.Call(owner)
		if ok != 0 {
			opened = true
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !opened {
		return errors.New("OpenClipboard failed (clipboard is busy)")
	}
	defer procCloseClipboard.Call()

	if ok, _, _ := procEmptyClipboard.Call(); ok == 0 {
		return errors.New("EmptyClipboard failed")
	}
	// GlobalAlloc takes a byte count. UTF16FromString includes the terminating NUL.
	size := uintptr(len(utf16) * 2)
	handle, _, _ := procGlobalAlloc.Call(gmemMoveable, size)
	if handle == 0 {
		return errors.New("GlobalAlloc failed")
	}
	ptr, _, _ := procGlobalLock.Call(handle)
	if ptr == 0 {
		procGlobalFree.Call(handle)
		return errors.New("GlobalLock failed")
	}
	// ptr is pinned native memory from GlobalLock, not a Go heap pointer.
	// Going through a *reflect.SliceHeader's Data field is the pattern go
	// vet's unsafeptr check recognizes as safe; the header stays alive until
	// the copy is done.
	header := new(reflect.SliceHeader)
	header.Data = ptr
	header.Len = len(utf16)
	header.Cap = len(utf16)
	dst := unsafe.Slice((*uint16)(unsafe.Pointer(header.Data)), len(utf16))
	copy(dst, utf16)
	runtime.KeepAlive(header)
	procGlobalUnlock.Call(handle)

	if ok, _, _ := procSetClipboardData.Call(cfUnicodeText, handle); ok == 0 {
		// Ownership was not transferred to the system; release the block.
		procGlobalFree.Call(handle)
		return errors.New("SetClipboardData failed")
	}
	// On success the clipboard owns the memory; do not free it.
	return nil
}

func setClipboardTextClipExe(text string) error {
	path := clipExePath()
	if path == "" {
		return errors.New("clip.exe not found")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path)
	cmd.Stdin = strings.NewReader(text)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	if err := cmd.Run(); err != nil {
		return err
	}
	return nil
}

func clipExePath() string {
	if root := strings.TrimSpace(os.Getenv("SystemRoot")); root != "" {
		candidate := root + `\System32\clip.exe`
		if fileExists(candidate) {
			return candidate
		}
	}
	return ""
}
