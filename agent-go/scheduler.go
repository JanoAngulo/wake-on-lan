package main

import (
	"crypto/rand"
	"fmt"
	"sync"
	"time"
)

// PowerExecutor runs the actual Windows power actions. Tests inject a fake;
// power actions must never execute for real in tests or smoke runs.
type PowerExecutor interface {
	Shutdown() error
	Reboot() error
	Sleep() error
	Lock() error
}

func executeAction(ex PowerExecutor, a Action) error {
	switch a {
	case ActionShutdown:
		return ex.Shutdown()
	case ActionReboot:
		return ex.Reboot()
	case ActionSleep:
		return ex.Sleep()
	case ActionLock:
		return ex.Lock()
	}
	return fmt.Errorf("unknown action %q", a)
}

func newUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// CommandScheduler mirrors CommandScheduler.kt: single pending slot,
// shutdown/reboot delayed (default 3000ms) and replaceable, sleep/lock
// immediate async. Cancel by exact id only.
type CommandScheduler struct {
	executor PowerExecutor
	clock    func() int64 // epoch ms
	delay    time.Duration
	onError  func(error)

	mu      sync.Mutex
	pending *PendingCommand
	timer   *time.Timer
}

func NewCommandScheduler(executor PowerExecutor, clock func() int64, delay time.Duration) *CommandScheduler {
	if clock == nil {
		clock = func() int64 { return time.Now().UnixMilli() }
	}
	return &CommandScheduler{executor: executor, clock: clock, delay: delay}
}

// Submit returns the command response fields (id/firesAt nil for sleep/lock).
func (s *CommandScheduler) Submit(action Action) CommandResponse {
	if action == ActionSleep || action == ActionLock {
		go func() {
			if err := executeAction(s.executor, action); err != nil && s.onError != nil {
				s.onError(err)
			}
		}()
		return CommandResponse{ID: nil, FiresAtEpochMs: nil}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
	id := newUUID()
	firesAt := s.clock() + s.delay.Milliseconds()
	s.pending = &PendingCommand{ID: id, Action: action, FiresAtEpochMs: firesAt}
	// Capture the id so fire() can re-check it is still the pending command.
	s.timer = time.AfterFunc(s.delay, func() { s.fire(id) })
	return CommandResponse{ID: &id, FiresAtEpochMs: &firesAt}
}

func (s *CommandScheduler) fire(id string) {
	s.mu.Lock()
	if s.pending == nil || s.pending.ID != id {
		s.mu.Unlock()
		return
	}
	action := s.pending.Action
	s.pending = nil
	s.timer = nil
	s.mu.Unlock()
	if err := executeAction(s.executor, action); err != nil && s.onError != nil {
		s.onError(err)
	}
}

func (s *CommandScheduler) Cancel(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pending == nil || s.pending.ID != id {
		return false
	}
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
	s.pending = nil
	return true
}

func (s *CommandScheduler) Pending() *PendingCommand {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pending == nil {
		return nil
	}
	p := *s.pending
	return &p
}
