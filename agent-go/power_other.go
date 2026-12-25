//go:build !windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"time"
)

// Non-Windows PowerExecutor: power actions are Windows-only. Shutdown/reboot
// still shape the same command but every action returns ErrPowerUnavailable
// instead of executing (tests must never execute real power actions).
var ErrPowerUnavailable = fmt.Errorf("power actions unavailable on this platform")

type StubPowerExecutor struct{}

func (StubPowerExecutor) Shutdown() error { return ErrPowerUnavailable }
func (StubPowerExecutor) Reboot() error   { return ErrPowerUnavailable }
func (StubPowerExecutor) Sleep() error    { return ErrPowerUnavailable }
func (StubPowerExecutor) Lock() error     { return ErrPowerUnavailable }

// UptimeSeconds has no GetTickCount64 off Windows; file-based fallback is 0.
func UptimeSeconds() int64 { return 0 }

func localTimestamp() string { return formatLocalTime() }

var _ = os.Getenv
var _ = exec.Command
var _ = time.Now
