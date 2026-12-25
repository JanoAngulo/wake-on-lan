//go:build windows

package main

import (
	"os"

	"golang.org/x/sys/windows"
)

// FileLock is a held LockFileEx exclusive lock (FileChannel.tryLock parity).
type FileLock struct {
	f *os.File
}

func TryLockFile(path string) (*FileLock, bool) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, false
	}
	ol := &windows.Overlapped{}
	err = windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, ol)
	if err != nil {
		_ = f.Close()
		return nil, false
	}
	return &FileLock{f: f}, true
}

func (l *FileLock) Close() {
	if l == nil || l.f == nil {
		return
	}
	ol := &windows.Overlapped{}
	_ = windows.UnlockFileEx(windows.Handle(l.f.Fd()), 0, 1, 0, ol)
	_ = l.f.Close()
	l.f = nil
}
