package main

import (
	"sync"
	"testing"
	"time"
)

// fakePower records actions; nothing is ever executed for real in tests.
type fakePower struct {
	mu    sync.Mutex
	calls []Action
}

func (f *fakePower) record(a Action) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, a)
	return nil
}
func (f *fakePower) Shutdown() error { return f.record(ActionShutdown) }
func (f *fakePower) Reboot() error   { return f.record(ActionReboot) }
func (f *fakePower) Sleep() error    { return f.record(ActionSleep) }
func (f *fakePower) Lock() error     { return f.record(ActionLock) }
func (f *fakePower) snapshot() []Action {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]Action(nil), f.calls...)
}

func waitForCalls(t *testing.T, f *fakePower, n int) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if len(f.snapshot()) >= n {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %d power calls, got %v", n, f.snapshot())
}

func TestSchedulerUndoSemantics(t *testing.T) {
	fake := &fakePower{}
	now := int64(5000000)
	sched := NewCommandScheduler(fake, func() int64 { return now }, 60*time.Millisecond)

	// Shutdown delayed: id + firesAt = now+60, pending visible, not fired yet.
	resp := sched.Submit(ActionShutdown)
	if resp.ID == nil || resp.FiresAtEpochMs == nil {
		t.Fatal("shutdown must return id/firesAt")
	}
	if *resp.FiresAtEpochMs != now+60 {
		t.Fatalf("firesAt = %d, want %d", *resp.FiresAtEpochMs, now+60)
	}
	p := sched.Pending()
	if p == nil || p.ID != *resp.ID || p.Action != ActionShutdown {
		t.Fatalf("pending = %+v", p)
	}
	if len(fake.snapshot()) != 0 {
		t.Fatal("must not fire immediately")
	}
	// Cancel works and prevents firing.
	if !sched.Cancel(*resp.ID) {
		t.Fatal("cancel pending must be true")
	}
	if sched.Pending() != nil {
		t.Fatal("pending must clear after cancel")
	}
	time.Sleep(120 * time.Millisecond)
	if len(fake.snapshot()) != 0 {
		t.Fatal("cancelled command must not fire")
	}
	// Cancel again / unknown id -> false.
	if sched.Cancel(*resp.ID) || sched.Cancel("nope") {
		t.Fatal("cancel unknown must be false")
	}

	// Delayed fire happens.
	resp2 := sched.Submit(ActionReboot)
	waitForCalls(t, fake, 1)
	if got := fake.snapshot()[0]; got != ActionReboot {
		t.Fatalf("fired action = %s", got)
	}
	if sched.Pending() != nil {
		t.Fatal("pending must clear after fire")
	}
	if sched.Cancel(*resp2.ID) {
		t.Fatal("cancel after fire must be false")
	}

	// Replacement: new shutdown replaces pending; old id cannot cancel/fire.
	now = 6000000
	r1 := sched.Submit(ActionShutdown)
	r2 := sched.Submit(ActionShutdown)
	if r1.ID == nil || r2.ID == nil || *r1.ID == *r2.ID {
		t.Fatal("replacement must mint a fresh id")
	}
	if sched.Cancel(*r1.ID) {
		t.Fatal("replaced id cancel must be false")
	}
	p2 := sched.Pending()
	if p2 == nil || p2.ID != *r2.ID {
		t.Fatal("pending must be the replacement")
	}
	waitForCalls(t, fake, 2)
	time.Sleep(80 * time.Millisecond)
	calls := fake.snapshot()
	countShutdown := 0
	for _, c := range calls {
		if c == ActionShutdown {
			countShutdown++
		}
	}
	if countShutdown != 1 {
		t.Fatalf("exactly one shutdown must fire (the replacement), got %d in %v", countShutdown, calls)
	}

	// Sleep/lock immediate with null id/firesAt, pending undisturbed.
	r3 := sched.Submit(ActionShutdown) // pending slot occupied
	rs := sched.Submit(ActionSleep)
	if rs.ID != nil || rs.FiresAtEpochMs != nil {
		t.Fatal("sleep must return null id/firesAt")
	}
	rl := sched.Submit(ActionLock)
	if rl.ID != nil || rl.FiresAtEpochMs != nil {
		t.Fatal("lock must return null id/firesAt")
	}
	waitForCalls(t, fake, 4) // reboot, shutdown, sleep, lock (order of last two races)
	if sched.Pending() == nil || sched.Pending().ID != *r3.ID {
		t.Fatal("sleep/lock must not disturb pending")
	}
	if !sched.Cancel(*r3.ID) {
		t.Fatal("pending shutdown still cancellable after sleep/lock")
	}
	seen := map[Action]bool{}
	for _, c := range fake.snapshot() {
		seen[c] = true
	}
	for _, want := range []Action{ActionShutdown, ActionReboot, ActionSleep, ActionLock} {
		if !seen[want] {
			t.Fatalf("fake executor never received %s (calls=%v)", want, fake.snapshot())
		}
	}
}
