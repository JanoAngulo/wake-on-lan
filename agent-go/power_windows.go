//go:build windows

package main

import (
	"fmt"
	"os/exec"
	"sync"
	"syscall"
)

// WindowsPowerExecutor mirrors WindowsPowerActions.kt:
// shutdown = child "shutdown /s /f /t 0" fire-and-forget (never waited),
// reboot = "shutdown /r /f /t 0", sleep = powrprof SetSuspendState(0,0,0)
// BYTE result logged, lock = user32 LockWorkStation bool logged.
type WindowsPowerExecutor struct {
	log func(string)
}

func NewWindowsPowerExecutor(log func(string)) *WindowsPowerExecutor {
	return &WindowsPowerExecutor{log: log}
}

func shutdownArgs(reboot bool) []string {
	if reboot {
		return []string{"/r", "/f", "/t", "0"}
	}
	return []string{"/s", "/f", "/t", "0"}
}

func (e *WindowsPowerExecutor) runShutdown(reboot bool) error {
	args := shutdownArgs(reboot)
	if e.log != nil {
		e.log("running shutdown " + joinArgs(args))
	}
	cmd := exec.Command("shutdown", args...)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		_ = cmd.Wait() // reap; Kotlin never waits, Go must not leave a zombie
	}()
	return cmd.Start()
}

func joinArgs(args []string) string {
	s := ""
	for i, a := range args {
		if i > 0 {
			s += " "
		}
		s += a
	}
	return s
}

func (e *WindowsPowerExecutor) Shutdown() error { return e.runShutdown(false) }
func (e *WindowsPowerExecutor) Reboot() error   { return e.runShutdown(true) }

var (
	powrprof     = syscall.NewLazyDLL("powrprof.dll")
	setSuspend   = powrprof.NewProc("SetSuspendState")
	user32dll    = syscall.NewLazyDLL("user32.dll")
	lockWorkStat = user32dll.NewProc("LockWorkStation")
	kernel32dll  = syscall.NewLazyDLL("kernel32.dll")
	getTickCount = kernel32dll.NewProc("GetTickCount64")
)

func (e *WindowsPowerExecutor) Sleep() error {
	r, _, _ := setSuspend.Call(0, 0, 0)
	if e.log != nil {
		e.log(fmt.Sprintf("sleep requested, result=%d", byte(r)))
	}
	if byte(r) == 0 {
		return fmt.Errorf("SetSuspendState returned 0")
	}
	return nil
}

func (e *WindowsPowerExecutor) Lock() error {
	r, _, _ := lockWorkStat.Call()
	if e.log != nil {
		e.log(fmt.Sprintf("lock requested, result=%v", r != 0))
	}
	return nil
}

// UptimeSeconds mirrors WindowsSystem.uptimeSeconds (GetTickCount64/1000).
func UptimeSeconds() int64 {
	r, _, _ := getTickCount.Call()
	return int64(r) / 1000
}

func localTimestamp() string {
	return formatLocalTime()
}
