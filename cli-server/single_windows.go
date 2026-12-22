//go:build windows

package main

import (
	"errors"
	"sync"

	"golang.org/x/sys/windows"
)

// instanceMutexName is per interactive session (Local\), which matches the
// per-user Run entry. Two simultaneous Windows sessions can each run their
// own tray service; within a session only one tray may exist.
const instanceMutexName = `Local\QuotaCliServer.SingleInstance`

type instanceLock struct {
	mu       sync.Mutex
	handle   windows.Handle
	released bool
}

// acquireInstanceMutex returns already=true when another process in this
// session owns the mutex. When already is true it closes the non-owner handle
// immediately and returns a nil lock, so a process handing over to an installed
// copy cannot keep the mutex alive and make the new copy exit.
func acquireInstanceMutex() (lock *instanceLock, already bool, err error) {
	name, err := windows.UTF16PtrFromString(instanceMutexName)
	if err != nil {
		return nil, false, err
	}
	handle, err := windows.CreateMutex(nil, false, name)
	if err != nil && !errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		if handle != 0 {
			_ = windows.CloseHandle(handle)
		}
		return nil, false, err
	}
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		if handle != 0 {
			if closeErr := windows.CloseHandle(handle); closeErr != nil {
				return nil, true, closeErr
			}
		}
		return nil, true, nil
	}
	return &instanceLock{handle: handle}, false, nil
}

func (l *instanceLock) Release() {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.released {
		return
	}
	l.released = true
	if l.handle != 0 {
		_ = windows.CloseHandle(l.handle)
		l.handle = 0
	}
}
