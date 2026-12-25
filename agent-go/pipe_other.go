//go:build !windows

package main

import (
	"fmt"
	"time"
)

// ErrPipeUnavailable is the typed unavailable error returned off Windows:
// the named-pipe unlock relay cannot exist there. Callers surface it as a
// failed/no-module unlock, never as silent fake success.
var ErrPipeUnavailable = fmt.Errorf("named-pipe unlock relay unavailable on this platform")

type UnavailablePipeHost struct{}

func NewWindowsPipeHost() PipeHost { return UnavailablePipeHost{} }

func (UnavailablePipeHost) Installed() bool      { return false }
func (UnavailablePipeHost) PipeExists() bool     { return false }
func (UnavailablePipeHost) Connect() PipeChannel { return nil }
func (UnavailablePipeHost) WakeDisplay()         {}
func (UnavailablePipeHost) Err() error           { return ErrPipeUnavailable }

var _ = time.Now
