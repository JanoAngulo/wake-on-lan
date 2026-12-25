//go:build !windows

package main

import "os"

// FileLock placeholder off Windows (single-instance is best-effort there).
type FileLock struct{ f *os.File }

func TryLockFile(path string) (*FileLock, bool) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, false
	}
	return &FileLock{f: f}, true
}

func (l *FileLock) Close() {
	if l != nil && l.f != nil {
		_ = l.f.Close()
	}
}
