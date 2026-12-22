//go:build windows

package main

import (
	"testing"

	"golang.org/x/sys/windows"
)

func TestAlreadyExistingInstanceDoesNotHoldMutex(t *testing.T) {
	name, err := windows.UTF16PtrFromString(instanceMutexName)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := windows.CreateMutex(nil, false, name)
	if err != nil && err != windows.ERROR_ALREADY_EXISTS {
		t.Fatalf("CreateMutex: %v", err)
	}
	defer windows.CloseHandle(owner)

	lock, already, err := acquireInstanceMutex()
	if err != nil {
		t.Fatalf("acquireInstanceMutex (already): %v", err)
	}
	if !already || lock != nil {
		t.Fatalf("already=%v lock=%v, want true/nil", already, lock)
	}

	if err := windows.CloseHandle(owner); err != nil {
		t.Fatalf("close owner: %v", err)
	}
	lock, already, err = acquireInstanceMutex()
	if err != nil {
		t.Fatalf("acquireInstanceMutex (new): %v", err)
	}
	if already || lock == nil {
		t.Fatalf("already=%v lock=%v, want false/non-nil", already, lock)
	}
	lock.Release()
}
