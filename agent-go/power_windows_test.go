//go:build windows

package main

import (
	"reflect"
	"testing"
)

// Command-shape assertions only: the Windows executor is never invoked here,
// so no real power action can execute during tests.
func TestWindowsShutdownCommandShapes(t *testing.T) {
	if got, want := shutdownArgs(false), []string{"/s", "/f", "/t", "0"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("shutdown args = %v, want %v", got, want)
	}
	if got, want := shutdownArgs(true), []string{"/r", "/f", "/t", "0"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("reboot args = %v, want %v", got, want)
	}
	// Executor construction alone must not execute anything.
	_ = NewWindowsPowerExecutor(func(string) {})
}
